package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// IsMattPocockProject reports whether dir contains any Matt Pocock skills signal.
// Strictly read-only.
func IsMattPocockProject(dir string) bool {
	if isFile(filepath.Join(dir, "docs", "agents", "issue-tracker.md")) {
		return true
	}
	if isDir(filepath.Join(dir, ".scratch")) {
		return true
	}
	if hasMattSkillsLock(filepath.Join(dir, "skills-lock.json")) {
		return true
	}
	return false
}

// DiscoverProjects scans direct child directories of parentDir for Matt Pocock projects.
// Strictly read-only.
func DiscoverProjects(parentDir string) ([]string, error) {
	absParent, err := filepath.Abs(parentDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(absParent)
	if err != nil {
		return nil, err
	}
	var found []string
	if IsMattPocockProject(absParent) {
		found = append(found, absParent)
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		candidate := filepath.Join(absParent, entry.Name())
		if IsMattPocockProject(candidate) {
			found = append(found, candidate)
		}
	}
	sort.Strings(found)
	return found, nil
}

// LoadProject loads a Project snapshot strictly read-only from rootDir.
func LoadProject(rootDir string) Project {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		absRoot = filepath.Clean(rootDir)
	}
	p := Project{
		Name:         filepath.Base(absRoot),
		Root:         absRoot,
		Tracker:      TrackerUnconfigured,
		TriageLabels: ParseTriageLabels(""),
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		p.Missing = true
		return p
	}

	scratchDir := filepath.Join(absRoot, ".scratch")
	hasScratch := isDir(scratchDir)

	if data, err := os.ReadFile(filepath.Join(absRoot, "docs", "agents", "issue-tracker.md")); err == nil {
		p.Tracker = ParseTrackerKind(string(data), hasScratch)
	} else if hasScratch {
		p.Tracker = TrackerLocalMarkdown
	}

	if data, err := os.ReadFile(filepath.Join(absRoot, "docs", "agents", "triage-labels.md")); err == nil {
		p.TriageLabels = ParseTriageLabels(string(data))
	}

	if hasScratch {
		p.Efforts = loadEfforts(absRoot, scratchDir, p.TriageLabels)
	}

	p.Glossaries, p.ADRs = loadDomainDocs(absRoot)

	for _, eff := range p.Efforts {
		p.Stats.Total += eff.Stats.Total
		p.Stats.Frontier += eff.Stats.Frontier
		p.Stats.Blocked += eff.Stats.Blocked
		p.Stats.InProgress += eff.Stats.InProgress
		p.Stats.Resolved += eff.Stats.Resolved
	}

	p.Signature = DirSignature(absRoot)

	if gitDir := resolveGitDir(absRoot); gitDir != "" {
		p.IsGit = true
		p.GitBranch = readHeadBranchFast(gitDir)
		p.WorktreeCount = countWorktreesFast(gitDir)
	}
	return p
}

// DirSignature computes a lightweight, read-only signature over only the Matt Pocock
// metadata/scratch/docs files so periodic polling never walks source trees. Extra files
// (such as the open linked document) are stat'ed in addition to the fixed set.
func DirSignature(rootDir string, extraFiles ...string) string {
	h := sha256.New()
	record := func(path string) {
		info, err := os.Stat(path)
		if err != nil {
			return
		}
		rel, _ := filepath.Rel(rootDir, path)
		fmt.Fprintf(h, "%s|%d|%d\n", rel, info.Size(), info.ModTime().UnixNano())
	}

	record(filepath.Join(rootDir, "GLOSSARY.md"))
	record(filepath.Join(rootDir, "GLOSSARY-MAP.md"))
	record(filepath.Join(rootDir, "docs", "agents", "issue-tracker.md"))
	record(filepath.Join(rootDir, "docs", "agents", "triage-labels.md"))
	record(filepath.Join(rootDir, "docs", "agents", "domain.md"))
	for _, extra := range extraFiles {
		if extra != "" {
			record(extra)
		}
	}

	recordDirMD := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				continue
			}
			record(filepath.Join(dir, e.Name()))
		}
	}

	recordDirMD(filepath.Join(rootDir, "docs", "adr"))

	// Multi-context glossaries & ADRs referenced from GLOSSARY-MAP.md.
	mapPath := filepath.Join(rootDir, "GLOSSARY-MAP.md")
	if data, err := os.ReadFile(mapPath); err == nil {
		for _, link := range parseGlossaryMapLinksCached(rootDir, mapPath, string(data)) {
			record(link.path)
			recordDirMD(filepath.Join(filepath.Dir(link.path), "docs", "adr"))
		}
	}

	// .scratch/<effort>/{map.md, spec.md, issues/*.md}
	if entries, err := os.ReadDir(filepath.Join(rootDir, ".scratch")); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			effDir := filepath.Join(rootDir, ".scratch", e.Name())
			record(filepath.Join(effDir, "map.md"))
			record(filepath.Join(effDir, "spec.md"))
			recordDirMD(filepath.Join(effDir, "issues"))
		}
	}

	// Lightweight read-only Git metadata stat for branch/commit/worktree change detection.
	if gitDir := resolveGitDir(rootDir); gitDir != "" {
		record(filepath.Join(gitDir, "HEAD"))
		record(filepath.Join(gitDir, "index"))
		record(filepath.Join(gitDir, "packed-refs"))
		// Refs nest (refs/heads/feature/team/foo), so every level is walked. Only the
		// stat is recorded: the poll must not read each loose ref on every tick.
		_ = filepath.Walk(filepath.Join(gitDir, "refs"), func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			record(path)
			return nil
		})
		// An unstaged worktree edit leaves the index untouched, so ask Git's own stat
		// cache which tracked files differ from the index. The listing is bounded, and
		// each dirty file contributes its size and mtime: a second edit to a file that
		// was already dirty still moves the signature.
		for _, rel := range dirtyTrackedFiles(rootDir) {
			fmt.Fprintf(h, "dirty|%s", rel)
			if info, statErr := os.Stat(filepath.Join(rootDir, filepath.FromSlash(rel))); statErr == nil {
				fmt.Fprintf(h, "|%d|%d", info.Size(), info.ModTime().UnixNano())
			}
			fmt.Fprintln(h)
		}
		if wts, err := os.ReadDir(filepath.Join(gitDir, "worktrees")); err == nil {
			for _, e := range wts {
				if e.IsDir() {
					record(filepath.Join(gitDir, "worktrees", e.Name(), "HEAD"))
					record(filepath.Join(gitDir, "worktrees", e.Name(), "index"))
				}
			}
		}
	}

	return hex.EncodeToString(h.Sum(nil))
}

const (
	// gitDirtyTimeout bounds the read-only dirty check used by polling. It stays far
	// below the interactive Git timeout, so a slow repository never stalls the UI
	// thread for the full five seconds.
	gitDirtyTimeout = 500 * time.Millisecond
	// gitDirtyFallbackTTL keeps the last good listing usable while Git is too slow to
	// answer, so a transient stall does not read as a clean worktree.
	gitDirtyFallbackTTL = 30 * time.Second
)

type gitDirtyCacheEntry struct {
	paths []string
	at    time.Time
}

var (
	gitDirtyMu    sync.Mutex
	gitDirtyCache = map[string]gitDirtyCacheEntry{}
)

// dirtyTrackedFiles lists the tracked files whose worktree copy differs from the
// index. Each call is fresh unless Git exceeds gitDirtyTimeout; then the last
// listing within gitDirtyFallbackTTL stands in for it.
func dirtyTrackedFiles(rootDir string) []string {
	out, err := runGitReadOnlyTimeout(rootDir, gitDirtyTimeout, "diff-files", "--name-only", "-z")
	if err != nil {
		gitDirtyMu.Lock()
		entry, cached := gitDirtyCache[rootDir]
		gitDirtyMu.Unlock()
		if cached && time.Since(entry.at) < gitDirtyFallbackTTL {
			return entry.paths
		}
		return nil
	}
	var paths []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			paths = append(paths, name)
		}
	}
	gitDirtyMu.Lock()
	gitDirtyCache[rootDir] = gitDirtyCacheEntry{paths: paths, at: time.Now()}
	gitDirtyMu.Unlock()
	return paths
}

func readHeadBranchFast(gitDir string) string {
	data, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	if strings.HasPrefix(line, "ref:") {
		ref := strings.TrimSpace(strings.TrimPrefix(line, "ref:"))
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	if len(line) >= 7 {
		return line[:7]
	}
	return line
}

func countWorktreesFast(gitDir string) int {
	count := 1
	if entries, err := os.ReadDir(filepath.Join(gitDir, "worktrees")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				count++
			}
		}
	}
	return count
}

func loadEfforts(projectRoot, scratchDir string, triageMap map[string]string) []Effort {
	entries, err := os.ReadDir(scratchDir)
	if err != nil {
		return nil
	}
	var efforts []Effort
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		effDir := filepath.Join(scratchDir, entry.Name())
		issuesDir := filepath.Join(effDir, "issues")
		mapDoc := loadSingleDoc(projectRoot, filepath.Join(effDir, "map.md"), "")
		specDoc := loadSingleDoc(projectRoot, filepath.Join(effDir, "spec.md"), "")
		tickets := loadTickets(issuesDir, triageMap)

		if len(tickets) == 0 && mapDoc == nil && specDoc == nil {
			continue
		}
		eff := Effort{
			Slug:    entry.Name(),
			Dir:     effDir,
			MapDoc:  mapDoc,
			SpecDoc: specDoc,
			Tickets: tickets,
		}
		ResolveEffortGraph(&eff)
		efforts = append(efforts, eff)
	}
	sort.Slice(efforts, func(i, j int) bool {
		return efforts[i].Slug < efforts[j].Slug
	})
	return efforts
}

func loadTickets(issuesDir string, triageMap map[string]string) []Ticket {
	entries, err := os.ReadDir(issuesDir)
	if err != nil {
		return nil
	}
	var tickets []Ticket
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		fullPath := filepath.Join(issuesDir, entry.Name())
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		tickets = append(tickets, ParseTicket(fullPath, string(data), triageMap))
	}
	return tickets
}

type glossaryMapEntry struct {
	context string
	path    string
}

func loadDomainDocs(projectRoot string) (glossaries []DomainDoc, adrs []DomainDoc) {
	seenGlossary := make(map[string]struct{})
	seenADR := make(map[string]struct{})

	addGlossary := func(doc *DomainDoc) {
		if doc == nil {
			return
		}
		if _, ok := seenGlossary[doc.Path]; ok {
			return
		}
		seenGlossary[doc.Path] = struct{}{}
		glossaries = append(glossaries, *doc)
	}
	addADRDir := func(dir, ctx string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			full := filepath.Join(dir, name)
			if _, ok := seenADR[full]; ok {
				continue
			}
			if doc := loadSingleDoc(projectRoot, full, ctx); doc != nil {
				seenADR[full] = struct{}{}
				adrs = append(adrs, *doc)
			}
		}
	}

	// Root ADRs always load first.
	addADRDir(filepath.Join(projectRoot, "docs", "adr"), "")

	// Multi-context GLOSSARY-MAP.md or single-context GLOSSARY.md.
	mapPath := filepath.Join(projectRoot, "GLOSSARY-MAP.md")
	if mapDoc := loadSingleDoc(projectRoot, mapPath, ""); mapDoc != nil {
		addGlossary(mapDoc)
		for _, entry := range parseGlossaryMapLinksCached(projectRoot, mapPath, mapDoc.Content) {
			addGlossary(loadSingleDoc(projectRoot, entry.path, entry.context))
			addADRDir(filepath.Join(filepath.Dir(entry.path), "docs", "adr"), entry.context)
		}
	}
	if rootGlossary := loadSingleDoc(projectRoot, filepath.Join(projectRoot, "GLOSSARY.md"), ""); rootGlossary != nil {
		addGlossary(rootGlossary)
	}

	return glossaries, adrs
}

func parseGlossaryMapLinks(projectRoot, content string) []glossaryMapEntry {
	defs := make(map[string]string)
	for _, m := range reMDLinkRefDef.FindAllStringSubmatch(content, -1) {
		target := m[2]
		if target == "" {
			target = m[3]
		}
		key := normalizeRefLabel(m[1])
		if key == "" {
			continue
		}
		if _, ok := defs[key]; !ok {
			defs[key] = target
		}
	}

	type linkMatch struct {
		start  int
		label  string
		target string
	}
	var matches []linkMatch
	// A span already read as a definition or as another link form must not be
	// reread as a shortcut reference.
	var claimed [][2]int
	overlaps := func(start, end int) bool {
		for _, span := range claimed {
			if start < span[1] && span[0] < end {
				return true
			}
		}
		return false
	}

	for _, m := range reMDLinkRefDef.FindAllStringSubmatchIndex(content, -1) {
		claimed = append(claimed, [2]int{m[0], m[1]})
	}
	for _, m := range reMDLink.FindAllStringSubmatchIndex(content, -1) {
		matches = append(matches, linkMatch{
			start:  m[0],
			label:  content[m[2]:m[3]],
			target: content[m[4]:m[5]],
		})
		claimed = append(claimed, [2]int{m[0], m[1]})
	}
	for _, m := range reMDLinkRef.FindAllStringSubmatchIndex(content, -1) {
		claimed = append(claimed, [2]int{m[0], m[1]})
		label := content[m[2]:m[3]]
		key := normalizeRefLabel(content[m[4]:m[5]])
		if key == "" {
			key = normalizeRefLabel(label)
		}
		target, ok := defs[key]
		if !ok {
			continue
		}
		matches = append(matches, linkMatch{start: m[0], label: label, target: target})
	}
	// A shortcut reference is a bare [Label] that has a [Label]: definition.
	for _, m := range reMDLinkShort.FindAllStringSubmatchIndex(content, -1) {
		if overlaps(m[0], m[1]) {
			continue
		}
		label := content[m[2]:m[3]]
		target, ok := defs[normalizeRefLabel(label)]
		if !ok {
			continue
		}
		matches = append(matches, linkMatch{start: m[0], label: label, target: target})
		claimed = append(claimed, [2]int{m[0], m[1]})
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].start < matches[j].start })

	var out []glossaryMapEntry
	seen := make(map[string]struct{}, len(matches))
	for _, m := range matches {
		abs, ok := resolveGlossaryMapTarget(projectRoot, m.target)
		if !ok {
			continue
		}
		if _, dup := seen[abs]; dup {
			continue
		}
		seen[abs] = struct{}{}
		out = append(out, glossaryMapEntry{context: strings.TrimSpace(m.label), path: abs})
	}
	return out
}

// glossaryMapCacheEntry keeps the last parse of a GLOSSARY-MAP.md, keyed by the
// file's size and mtime, so the two-second poll never reparses an unchanged map.
type glossaryMapCacheEntry struct {
	size  int64
	mtime time.Time
	links []glossaryMapEntry
}

var (
	glossaryMapCacheMu sync.Mutex
	glossaryMapCache   = map[string]glossaryMapCacheEntry{}
)

// parseGlossaryMapLinksCached parses the map only when its size or mtime moved.
func parseGlossaryMapLinksCached(projectRoot, mapPath, content string) []glossaryMapEntry {
	info, err := os.Stat(mapPath)
	if err != nil {
		return parseGlossaryMapLinks(projectRoot, content)
	}
	glossaryMapCacheMu.Lock()
	entry, cached := glossaryMapCache[mapPath]
	glossaryMapCacheMu.Unlock()
	if cached && entry.size == info.Size() && entry.mtime.Equal(info.ModTime()) {
		return entry.links
	}
	links := parseGlossaryMapLinks(projectRoot, content)
	glossaryMapCacheMu.Lock()
	glossaryMapCache[mapPath] = glossaryMapCacheEntry{size: info.Size(), mtime: info.ModTime(), links: links}
	glossaryMapCacheMu.Unlock()
	return links
}

// resolveGlossaryMapTarget turns a Markdown link target into an absolute Markdown
// path inside projectRoot. External links and non-Markdown targets are rejected.
func resolveGlossaryMapTarget(projectRoot, target string) (string, bool) {
	target = strings.TrimSpace(target)
	if target == "" ||
		strings.HasPrefix(target, "http://") ||
		strings.HasPrefix(target, "https://") ||
		strings.HasPrefix(target, "mailto:") {
		return "", false
	}
	if idx := strings.IndexByte(target, '#'); idx >= 0 {
		target = target[:idx]
	}
	if target == "" || !strings.HasSuffix(strings.ToLower(target), ".md") {
		return "", false
	}
	abs := filepath.Clean(filepath.Join(projectRoot, filepath.FromSlash(target)))
	if !isWithinRoot(projectRoot, abs) {
		return "", false
	}
	return abs, true
}

// normalizeRefLabel folds a Markdown reference label the way CommonMark does.
func normalizeRefLabel(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

func loadSingleDoc(projectRoot, fullPath, ctx string) *DomainDoc {
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil
	}
	content := string(data)
	rel, err := filepath.Rel(projectRoot, fullPath)
	if err != nil {
		rel = filepath.Base(fullPath)
	}
	rel = filepath.ToSlash(rel)
	return &DomainDoc{
		ID:      rel,
		Title:   ExtractDocTitle(fullPath, content),
		Context: ctx,
		Path:    fullPath,
		RelPath: rel,
		Content: content,
	}
}

// ReadLocalDoc reads an arbitrary Markdown file strictly inside projectRoot (read-only).
func ReadLocalDoc(projectRoot, baseFile, linkTarget string) (*DomainDoc, bool) {
	target := strings.TrimSpace(linkTarget)
	if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
		return nil, false
	}
	if idx := strings.IndexByte(target, '#'); idx >= 0 {
		target = target[:idx]
	}
	if target == "" || !strings.HasSuffix(strings.ToLower(target), ".md") {
		return nil, false
	}
	baseDir := projectRoot
	if baseFile != "" {
		baseDir = filepath.Dir(baseFile)
	}
	abs := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(target)))
	if !isWithinRoot(projectRoot, abs) {
		return nil, false
	}
	doc := loadSingleDoc(projectRoot, abs, "")
	return doc, doc != nil
}

func isWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasMattSkillsLock(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var lock struct {
		Skills map[string]struct {
			Source string `json:"source"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return false
	}
	for _, s := range lock.Skills {
		if strings.Contains(strings.ToLower(s.Source), "mattpocock/skills") {
			return true
		}
	}
	return false
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ProjectContainsPath checks if candidate equals any path in paths.
func ProjectContainsPath(paths []string, candidate string) bool {
	clean, err := filepath.Abs(candidate)
	if err != nil {
		clean = filepath.Clean(candidate)
	}
	return slices.Contains(paths, clean)
}

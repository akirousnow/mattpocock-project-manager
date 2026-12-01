package model

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	gitCmdTimeout = 5 * time.Second
	maxDiffBytes  = 160 * 1024
	maxFileBytes  = 64 * 1024
)

type GitFileStatus struct {
	Code    string
	Path    string
	OldPath string // non-empty for renames and copies
	Staged  bool
	Kind    string // modified | added | deleted | renamed | untracked | conflict
}

type GitWorktree struct {
	Path           string
	Name           string
	Head           string
	ShortHead      string
	Branch         string
	Detached       bool
	Bare           bool
	Locked         bool
	Prunable       bool
	IsMain         bool
	DirtyCount     int
	StagedCount    int
	UntrackedCount int
	Changes        []GitFileStatus
}

type GitBranch struct {
	Name         string
	FullHash     string
	ShortHash    string
	RelativeDate string
	Upstream     string
	Subject      string
	Current      bool
	WorktreePath string
}

type GitCommit struct {
	Hash         string
	ShortHash    string
	Author       string
	RelativeDate string
	DateISO      string
	Refs         []string
	Subject      string
	Parents      []string
}

type GitCommitFileStat struct {
	Path    string
	OldPath string // non-empty for renames
	Added   string
	Deleted string
}

// GitDiffMeta reports what a read-only diff could deliver. Unavailable means the
// content is not stored locally (for example a partial clone) and was not fetched.
type GitDiffMeta struct {
	Truncated   bool
	Unavailable bool
}

type GitCommitDetail struct {
	Hash      string
	ShortHash string
	Author    string
	DateISO   string
	Subject   string
	Body      string
	Refs      []string
	Parents   []string
	Files     []GitCommitFileStat
}

type GitRepo struct {
	IsGit      bool
	Root       string
	HeadBranch string
	Worktrees  []GitWorktree
	Branches   []GitBranch
}

// LoadGitRepo inspects a local repository's worktrees, working-tree status, and branches.
// Strictly read-only (always passes --no-optional-locks).
func LoadGitRepo(rootDir string) GitRepo {
	topOut, err := runGitReadOnly(rootDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return GitRepo{}
	}
	repoRoot := strings.TrimSpace(topOut)
	if repoRoot == "" {
		return GitRepo{}
	}

	repo := GitRepo{
		IsGit: true,
		Root:  filepath.Clean(repoRoot),
	}

	if wtOut, err := runGitReadOnly(repo.Root, "worktree", "list", "--porcelain"); err == nil {
		repo.Worktrees = parseWorktreesPorcelain(wtOut)
	}
	if len(repo.Worktrees) == 0 {
		headOut, _ := runGitReadOnly(repo.Root, "rev-parse", "--abbrev-ref", "HEAD")
		branch := strings.TrimSpace(headOut)
		wt := GitWorktree{
			Path:   repo.Root,
			Name:   filepath.Base(repo.Root),
			IsMain: true,
		}
		if branch != "" && branch != "HEAD" {
			wt.Branch = branch
		} else {
			wt.Detached = true
		}
		repo.Worktrees = []GitWorktree{wt}
	}

	wtByBranch := make(map[string]string, len(repo.Worktrees))
	for i := range repo.Worktrees {
		wt := &repo.Worktrees[i]
		if wt.Branch != "" {
			wtByBranch[wt.Branch] = wt.Path
		}
		if !wt.Bare && isDir(wt.Path) {
			if stOut, err := runGitReadOnly(wt.Path, "status", "--porcelain=v1", "-z", "-uall"); err == nil {
				wt.Changes = parseStatusPorcelain(stOut)
				wt.DirtyCount = len(wt.Changes)
				for _, ch := range wt.Changes {
					if ch.Staged {
						wt.StagedCount++
					}
					if ch.Kind == "untracked" {
						wt.UntrackedCount++
					}
				}
			}
		}
		if wt.Path == repo.Root || (repo.HeadBranch == "" && wt.IsMain) {
			if wt.Branch != "" {
				repo.HeadBranch = wt.Branch
			} else if wt.ShortHead != "" {
				repo.HeadBranch = wt.ShortHead
			}
		}
	}

	// Fallback for unborn HEAD (no commits yet).
	if repo.HeadBranch == "" {
		if sym, err := runGitReadOnly(repo.Root, "symbolic-ref", "--short", "HEAD"); err == nil {
			repo.HeadBranch = strings.TrimSpace(sym)
		}
	}

	if brOut, err := runGitReadOnly(
		repo.Root,
		"for-each-ref",
		"--sort=-committerdate",
		"--format=%(HEAD)\x1f%(refname:short)\x1f%(objectname:short)\x1f%(committerdate:relative)\x1f%(upstream:short)\x1f%(contents:subject)\x1f%(objectname)\x1e",
		"refs/heads",
	); err == nil {
		repo.Branches = parseBranches(brOut, wtByBranch)
	}

	return repo
}

// LoadGitLog loads recent commits from worktreeDir for the given ref (empty = HEAD, "--all" = all refs).
func LoadGitLog(worktreeDir, ref string, limit int) []GitCommit {
	if limit <= 0 {
		limit = 80
	}
	args := []string{
		"log",
		fmt.Sprintf("-n%d", limit),
		"--format=%H%x1f%h%x1f%an%x1f%ar%x1f%aI%x1f%D%x1f%s%x1f%P%x1e",
	}
	switch ref {
	case "":
		// default HEAD
	case "--all":
		args = append(args, "--all")
	default:
		args = append(args, ref)
	}
	out, err := runGitReadOnly(worktreeDir, args...)
	if err != nil {
		return nil
	}
	return parseGitLog(out)
}

// LoadGitCommitDetail loads commit metadata and NUL-delimited file numstats (without
// loading the full patch upfront; individual file diffs load on demand via LoadGitCommitFileDiff).
func LoadGitCommitDetail(worktreeDir, hash string) (GitCommitDetail, error) {
	if strings.TrimSpace(hash) == "" {
		return GitCommitDetail{}, errors.New("empty commit hash")
	}

	metaOut, err := runGitReadOnly(
		worktreeDir,
		"show",
		"--no-color",
		"--numstat",
		"-z",
		"-m",
		"--first-parent",
		"--format=%H%x1f%h%x1f%an%x1f%aI%x1f%D%x1f%P%x1f%s%x1f%b%x1e",
		hash,
	)
	if err != nil {
		return GitCommitDetail{}, err
	}

	return parseCommitMetaAndStats(metaOut), nil
}

// LoadGitCommitFileDiff loads the size-bounded unified diff for a single file in a commit.
func LoadGitCommitFileDiff(worktreeDir, hash string, file GitCommitFileStat) (string, GitDiffMeta) {
	if strings.TrimSpace(hash) == "" || file.Path == "" {
		return "", GitDiffMeta{}
	}
	args := []string{
		"show",
		"--no-color",
		"--format=",
		"--patch",
		"-m",
		"--first-parent",
		hash,
		"--",
		file.Path,
	}
	if file.OldPath != "" && file.OldPath != file.Path {
		args = append(args, file.OldPath)
	}
	patchOut, err := runGitReadOnly(worktreeDir, args...)
	if err != nil {
		return "", GitDiffMeta{Unavailable: true}
	}
	text, trunc := truncateText(patchOut, maxDiffBytes)
	return text, GitDiffMeta{Truncated: trunc}
}

// LoadGitFileDiff returns a size-bounded diff (or read-only content preview for untracked files).
func LoadGitFileDiff(worktreeDir string, file GitFileStatus) (content string, lang string, meta GitDiffMeta) {
	if file.Path == "" {
		return "", "diff", GitDiffMeta{}
	}
	if file.Kind == "untracked" {
		full := filepath.Join(worktreeDir, filepath.FromSlash(file.Path))
		if !isWithinRoot(worktreeDir, full) {
			return "", "", GitDiffMeta{}
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return "", "", GitDiffMeta{}
		}
		if bytes.IndexByte(data[:min(len(data), 4096)], 0) >= 0 {
			return "(binary file)", "", GitDiffMeta{}
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(file.Path)), ".")
		text, trunc := truncateText(string(data), maxFileBytes)
		return text, ext, GitDiffMeta{Truncated: trunc}
	}

	// A rename pairs the index entry with its original path, so show the rename
	// header plus any later edit to the new path.
	if file.OldPath != "" && file.OldPath != file.Path {
		staged, _ := runGitReadOnly(worktreeDir, "diff", "--no-color", "--cached", "-M", "--", file.Path, file.OldPath)
		unstaged, _ := runGitReadOnly(worktreeDir, "diff", "--no-color", "--", file.Path)
		if out := strings.TrimSpace(staged + "\n" + unstaged); out != "" {
			text, trunc := truncateText(out, maxDiffBytes)
			return text, "diff", GitDiffMeta{Truncated: trunc}
		}
	}

	// Prefer diff against HEAD so both staged and unstaged edits are visible.
	out, headErr := runGitReadOnly(worktreeDir, "diff", "--no-color", "HEAD", "--", file.Path)
	if headErr != nil || strings.TrimSpace(out) == "" {
		// Handle unborn HEAD or staged-only changes.
		staged, _ := runGitReadOnly(worktreeDir, "diff", "--no-color", "--cached", "--", file.Path)
		unstaged, _ := runGitReadOnly(worktreeDir, "diff", "--no-color", "--", file.Path)
		out = strings.TrimSpace(staged + "\n" + unstaged)
	}
	if headErr != nil && headBlobMissing(worktreeDir, file.Path) {
		// HEAD's copy is not stored locally and nothing fetched it, so any patch
		// the fallback produced is only part of the change. Report the content as
		// unavailable instead of presenting a partial diff as the whole edit.
		return out, "diff", GitDiffMeta{Unavailable: true}
	}
	text, trunc := truncateText(out, maxDiffBytes)
	return text, "diff", GitDiffMeta{Truncated: trunc}
}

// headBlobMissing reports whether HEAD has a commit but stores no readable copy of
// path, as in a partial clone that never fetched the blob. Git's own failure text
// is localized, so this asks the object store instead of matching the message. An
// unborn HEAD is not a missing object: its staged and unstaged diffs are complete.
func headBlobMissing(worktreeDir, path string) bool {
	if path == "" {
		return false
	}
	if _, err := runGitReadOnly(worktreeDir, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return false
	}
	_, err := runGitReadOnly(worktreeDir, "cat-file", "-e", "HEAD:"+path)
	return err != nil
}

// runGitReadOnly runs Git without optional locks or lazy fetches, so inspecting a
// managed Project never writes into it.
func runGitReadOnly(dir string, args ...string) (string, error) {
	return runGitReadOnlyTimeout(dir, gitCmdTimeout, args...)
}

// runGitReadOnlyTimeout is runGitReadOnly with an explicit deadline, so a caller on
// the polling path can bound a check far below the interactive timeout.
func runGitReadOnlyTimeout(dir string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	fullArgs := make([]string, 0, len(args)+4)
	// Path arguments name one literal file. Without this, a tracked file named
	// "*.md" would be read as a glob and match every Markdown file.
	fullArgs = append(fullArgs, "-C", dir, "--no-optional-locks", "--literal-pathspecs")
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	// A partial clone would otherwise fetch a missing blob on demand, writing objects
	// into the managed Project's Git directory. Refuse the fetch; report unavailability instead.
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func parseWorktreesPorcelain(raw string) []GitWorktree {
	var out []GitWorktree
	var cur *GitWorktree
	flush := func() {
		if cur == nil || cur.Path == "" {
			return
		}
		cur.Path = filepath.Clean(cur.Path)
		cur.Name = filepath.Base(cur.Path)
		if len(cur.Head) >= 7 {
			cur.ShortHead = cur.Head[:7]
		} else {
			cur.ShortHead = cur.Head
		}
		if len(out) == 0 {
			cur.IsMain = true
		}
		out = append(out, *cur)
		cur = nil
	}

	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &GitWorktree{Path: strings.TrimSpace(strings.TrimPrefix(line, "worktree "))}
		case cur == nil:
			continue
		case strings.HasPrefix(line, "HEAD "):
			cur.Head = strings.TrimSpace(strings.TrimPrefix(line, "HEAD "))
		case strings.HasPrefix(line, "branch "):
			ref := strings.TrimSpace(strings.TrimPrefix(line, "branch "))
			cur.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case line == "detached":
			cur.Detached = true
		case line == "bare":
			cur.Bare = true
		case line == "locked" || strings.HasPrefix(line, "locked "):
			cur.Locked = true
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			cur.Prunable = true
		}
	}
	flush()
	return out
}

// parseStatusPorcelain parses NUL-delimited "git status --porcelain=v1 -z"
// output. Records carry literal paths, so non-ASCII names and names containing
// " -> " survive unchanged. Rename and copy records are followed by a second
// NUL record holding the original path.
func parseStatusPorcelain(raw string) []GitFileStatus {
	records := strings.Split(raw, "\x00")
	var out []GitFileStatus
	for i := 0; i < len(records); i++ {
		rec := records[i]
		if len(rec) < 4 || rec[2] != ' ' {
			continue
		}
		xy := rec[:2]
		x, y := xy[0], xy[1]
		st := GitFileStatus{
			Code:   xy,
			Path:   rec[3:],
			Staged: x != ' ' && x != '?',
			Kind:   classifyStatusKind(x, y),
		}
		if x == 'R' || x == 'C' {
			if i+1 < len(records) {
				i++
				st.OldPath = records[i]
			}
		}
		out = append(out, st)
	}
	return out
}

func classifyStatusKind(x, y byte) string {
	switch {
	case x == '?' && y == '?':
		return "untracked"
	case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
		return "conflict"
	case x == 'R' || y == 'R':
		return "renamed"
	case x == 'A' || y == 'A':
		return "added"
	case x == 'D' || y == 'D':
		return "deleted"
	default:
		return "modified"
	}
}

func parseBranches(raw string, wtByBranch map[string]string) []GitBranch {
	var out []GitBranch
	for _, rec := range strings.Split(raw, "\x1e") {
		rec = strings.TrimLeft(rec, "\r\n")
		if rec == "" {
			continue
		}
		parts := strings.Split(rec, "\x1f")
		if len(parts) < 6 {
			continue
		}
		name := strings.TrimSpace(parts[1])
		if name == "" {
			continue
		}
		fullHash := ""
		if len(parts) > 6 {
			fullHash = strings.TrimSpace(parts[6])
		}
		out = append(out, GitBranch{
			Current:      strings.TrimSpace(parts[0]) == "*",
			Name:         name,
			FullHash:     fullHash,
			ShortHash:    strings.TrimSpace(parts[2]),
			RelativeDate: strings.TrimSpace(parts[3]),
			Upstream:     strings.TrimSpace(parts[4]),
			Subject:      strings.TrimSpace(parts[5]),
			WorktreePath: wtByBranch[name],
		})
	}
	return out
}

func parseGitLog(raw string) []GitCommit {
	var out []GitCommit
	for _, rec := range strings.Split(raw, "\x1e") {
		rec = strings.TrimLeft(rec, "\r\n")
		if rec == "" {
			continue
		}
		parts := strings.Split(rec, "\x1f")
		if len(parts) < 8 {
			continue
		}
		hash := strings.TrimSpace(parts[0])
		if hash == "" {
			continue
		}
		out = append(out, GitCommit{
			Hash:         hash,
			ShortHash:    strings.TrimSpace(parts[1]),
			Author:       strings.TrimSpace(parts[2]),
			RelativeDate: strings.TrimSpace(parts[3]),
			DateISO:      strings.TrimSpace(parts[4]),
			Refs:         parseRefs(parts[5]),
			Subject:      strings.TrimSpace(parts[6]),
			Parents:      strings.Fields(strings.TrimSpace(parts[7])),
		})
	}
	return out
}

func parseCommitMetaAndStats(raw string) GitCommitDetail {
	var detail GitCommitDetail
	metaPart, statPart, _ := strings.Cut(raw, "\x1e")
	parts := strings.Split(strings.TrimLeft(metaPart, "\r\n"), "\x1f")
	if len(parts) >= 8 {
		detail.Hash = strings.TrimSpace(parts[0])
		detail.ShortHash = strings.TrimSpace(parts[1])
		detail.Author = strings.TrimSpace(parts[2])
		detail.DateISO = strings.TrimSpace(parts[3])
		detail.Refs = parseRefs(parts[4])
		detail.Parents = strings.Fields(strings.TrimSpace(parts[5]))
		detail.Subject = strings.TrimSpace(parts[6])
		detail.Body = strings.TrimSpace(parts[7])
	}
	statPart = strings.TrimLeft(statPart, "\r\n\x00")
	tokens := strings.Split(statPart, "\x00")
	for i := 0; i < len(tokens); i++ {
		tok := strings.TrimLeft(tokens[i], "\r\n")
		if tok == "" {
			continue
		}
		cols := strings.SplitN(tok, "\t", 3)
		if len(cols) != 3 {
			continue
		}
		added := strings.TrimSpace(cols[0])
		deleted := strings.TrimSpace(cols[1])
		path := cols[2]
		if path == "" && i+2 < len(tokens) {
			// Rename entry under --numstat -z: added\tdeleted\t\0old\0new\0
			oldPath := tokens[i+1]
			newPath := tokens[i+2]
			i += 2
			detail.Files = append(detail.Files, GitCommitFileStat{
				Added:   added,
				Deleted: deleted,
				OldPath: oldPath,
				Path:    newPath,
			})
			continue
		}
		if path == "" {
			continue
		}
		detail.Files = append(detail.Files, GitCommitFileStat{
			Added:   added,
			Deleted: deleted,
			Path:    path,
		})
	}
	return detail
}

func parseRefs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	for _, r := range strings.Split(raw, ",") {
		r = strings.TrimSpace(r)
		if r != "" {
			out = append(out, r)
		}
	}
	return out
}

func truncateText(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	return s[:limit] + "\n... (truncated)\n", true
}

// resolveGitDir locates the .git directory (handling linked worktrees where .git is a file).
func resolveGitDir(rootDir string) string {
	dotGit := filepath.Join(rootDir, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return dotGit
	}
	data, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, "gitdir:") {
		return ""
	}
	target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if !filepath.IsAbs(target) {
		target = filepath.Join(rootDir, target)
	}
	return filepath.Clean(target)
}

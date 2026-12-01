package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"mattpocock-pm/internal/config"
	"mattpocock-pm/internal/model"
)

type ViewTab int

const (
	TabTickets ViewTab = iota
	TabMap
	TabSpec
	TabGlossary
	TabADRs
	TabGit
)

type GitSubView int

const (
	GitViewLogs GitSubView = iota
	GitViewStatus
	GitViewBranches
)

type cachedFileDiff struct {
	content     string
	lang        string
	truncated   bool
	unavailable bool
}

type cachedCommitDetail struct {
	detail      model.GitCommitDetail
	unavailable bool
}

// gitDetailStatus reports why the selected commit's detail is or is not shown.
type gitDetailStatus int

const (
	gitDetailNone gitDetailStatus = iota
	gitDetailReady
	gitDetailUnavailable
)

type FilterKind int

const (
	FilterAll FilterKind = iota
	FilterFrontier
	FilterBlocked
	FilterInProgress
	FilterResolved
)

type Services struct {
	PickFolder    func(title string, onPicked func(dir string))
	OpenExternal  func(url string)
	OnThemeChange func(mode config.ThemeMode)
	Invalidate    func()
}

// navSnapshot captures a detail-pane location so Back can restore it.
type navSnapshot struct {
	tab        ViewTab
	linkedDoc  *model.DomainDoc
	glossaryID string
	adrID      string
	ticketNum  int
	ticketPath string
	filter     FilterKind
	search     string
}

// sameLocation reports whether two snapshots show the reader the same place, so
// Back never lands on the location it just left.
func (s navSnapshot) sameLocation(other navSnapshot) bool {
	return s.tab == other.tab &&
		docPath(s.linkedDoc) == docPath(other.linkedDoc) &&
		s.glossaryID == other.glossaryID &&
		s.adrID == other.adrID &&
		s.ticketNum == other.ticketNum &&
		s.ticketPath == other.ticketPath &&
		s.filter == other.filter &&
		s.search == other.search
}

func docPath(doc *model.DomainDoc) string {
	if doc == nil {
		return ""
	}
	return doc.Path
}

type Options struct {
	ConfigPath  string
	InitialPath string
	Services    Services
}

type App struct {
	cfgPath        string
	cfg            config.Config
	services       Services
	ephemeralPaths map[string]bool

	Projects            []model.Project
	SelectedProjectPath string
	SelectedEffortSlug  string

	ActiveTab          ViewTab
	Filter             FilterKind
	SearchQuery        string
	SelectedTicketNum  int
	SelectedTicketPath string
	SelectedGlossaryID string
	SelectedADRID      string
	LinkedDoc          *model.DomainDoc
	navStack           []navSnapshot
	RawMode            bool

	CommentOpen       bool
	CommentDraft      string
	CommentError      string
	CommentTargetPath string
	LastComment       *model.CommentAppend
	LastCommentRoot   string

	ListScroll   ui.ScrollState
	DetailScroll ui.ScrollState
	PendingToast string

	// Read-only Git & Worktree state (lazy-loaded per active Project).
	GitRepo              model.GitRepo
	gitLoadedRoot        string
	gitLoadedSig         string
	refreshSigRoot       string
	refreshSig           string
	SelectedWorktreePath string
	GitSubView           GitSubView
	GitLogRef            string // "" = worktree HEAD, "--all" = all refs, or branch name
	GitSearchQuery       string
	GitCommits           []model.GitCommit
	SelectedCommitHash   string
	SelectedBranchName   string
	SelectedChangePath   string
	expandedCommitFiles  map[string]bool
	commitDetailCache    map[string]cachedCommitDetail
	commitFileDiffCache  map[string]cachedFileDiff
	fileDiffCache        map[string]cachedFileDiff
}

func New(opts Options) *App {
	cfg, _ := config.Load(opts.ConfigPath)
	a := &App{
		cfgPath:             opts.ConfigPath,
		cfg:                 cfg,
		services:            opts.Services,
		ephemeralPaths:      make(map[string]bool),
		expandedCommitFiles: make(map[string]bool),
		commitDetailCache:   make(map[string]cachedCommitDetail),
		commitFileDiffCache: make(map[string]cachedFileDiff),
		fileDiffCache:       make(map[string]cachedFileDiff),
	}

	paths := slices.Clone(cfg.Projects)
	var cliAbs string
	if opts.InitialPath != "" {
		if abs, err := filepath.Abs(opts.InitialPath); err == nil {
			cliAbs = filepath.Clean(abs)
		} else {
			cliAbs = filepath.Clean(opts.InitialPath)
		}
		if !slices.Contains(paths, cliAbs) {
			paths = append([]string{cliAbs}, paths...)
			a.ephemeralPaths[cliAbs] = true
		}
	}

	for _, dir := range paths {
		a.Projects = append(a.Projects, model.LoadProject(dir))
	}

	switch {
	case cliAbs != "":
		a.SelectProject(cliAbs)
	case cfg.SelectedProject != "" && a.projectIndex(cfg.SelectedProject) >= 0:
		a.SelectProject(cfg.SelectedProject)
	case len(a.Projects) > 0:
		a.SelectProject(a.Projects[0].Root)
	}

	if a.services.OnThemeChange != nil {
		a.services.OnThemeChange(a.cfg.Theme)
	}
	return a
}

func (a *App) ThemeMode() config.ThemeMode {
	return a.cfg.Theme
}

func (a *App) ToggleTheme(currentlyDark bool) {
	if currentlyDark {
		a.cfg.Theme = config.ThemeLight
	} else {
		a.cfg.Theme = config.ThemeDark
	}
	_ = config.Save(a.cfgPath, a.cfg)
	if a.services.OnThemeChange != nil {
		a.services.OnThemeChange(a.cfg.Theme)
	}
}

func (a *App) ActiveProject() *model.Project {
	idx := a.projectIndex(a.SelectedProjectPath)
	if idx < 0 {
		return nil
	}
	return &a.Projects[idx]
}

func (a *App) ActiveEffort() *model.Effort {
	p := a.ActiveProject()
	if p == nil || len(p.Efforts) == 0 {
		return nil
	}
	for i := range p.Efforts {
		if p.Efforts[i].Slug == a.SelectedEffortSlug {
			return &p.Efforts[i]
		}
	}
	return &p.Efforts[0]
}

// ActiveTicket returns the selected Ticket only while the filtered list still shows
// it, so the detail pane can never disagree with what the reader sees listed.
func (a *App) ActiveTicket() *model.Ticket {
	eff := a.ActiveEffort()
	if eff == nil || len(eff.Tickets) == 0 {
		return nil
	}
	tk := a.chosenTicket(eff)
	if tk == nil || !a.ticketVisible(*tk) {
		return nil
	}
	return tk
}

// chosenTicket resolves the reader's selection whether or not the current filter or
// search still lists it.
func (a *App) chosenTicket(eff *model.Effort) *model.Ticket {
	if eff == nil {
		return nil
	}
	if a.SelectedTicketPath != "" {
		if tk, _ := eff.TicketByPath(a.SelectedTicketPath); tk != nil {
			return tk
		}
	}
	if a.SelectedTicketNum > 0 {
		if tk, _ := eff.TicketByNumber(a.SelectedTicketNum); tk != nil {
			return tk
		}
	}
	return nil
}

func (a *App) ticketVisible(tk model.Ticket) bool {
	for _, visible := range a.FilteredTickets() {
		if visible.Path == tk.Path {
			return true
		}
	}
	return false
}

// syncTicketSelection aligns the selection with the filtered and searched list. The
// SearchBar writes SearchQuery directly, so this reconciles on every render. An
// empty list keeps the reader's choice: ActiveTicket hides it until it reappears.
func (a *App) syncTicketSelection() {
	filtered := a.FilteredTickets()
	if len(filtered) == 0 {
		return
	}
	for _, tk := range filtered {
		if tk.Path == a.SelectedTicketPath {
			return
		}
	}
	a.SelectedTicketNum = filtered[0].Number
	a.SelectedTicketPath = filtered[0].Path
	a.DetailScroll = ui.ScrollState{}
}

func (a *App) ActiveGlossary() *model.DomainDoc {
	p := a.ActiveProject()
	if p == nil || len(p.Glossaries) == 0 {
		return nil
	}
	for i := range p.Glossaries {
		if p.Glossaries[i].ID == a.SelectedGlossaryID {
			return &p.Glossaries[i]
		}
	}
	return &p.Glossaries[0]
}

func (a *App) ActiveADR() *model.DomainDoc {
	p := a.ActiveProject()
	if p == nil || len(p.ADRs) == 0 {
		return nil
	}
	for i := range p.ADRs {
		if p.ADRs[i].ID == a.SelectedADRID {
			return &p.ADRs[i]
		}
	}
	return &p.ADRs[0]
}

func (a *App) FilteredTickets() []model.Ticket {
	eff := a.ActiveEffort()
	if eff == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(a.SearchQuery))
	out := make([]model.Ticket, 0, len(eff.Tickets))
	for _, tk := range eff.Tickets {
		if !matchesFilter(tk, a.Filter) {
			continue
		}
		if q != "" && !matchesQuery(tk, q) {
			continue
		}
		out = append(out, tk)
	}
	return out
}

func matchesFilter(tk model.Ticket, f FilterKind) bool {
	switch f {
	case FilterFrontier:
		return tk.Derived == model.StateFrontier
	case FilterBlocked:
		return tk.Derived == model.StateBlocked
	case FilterInProgress:
		return tk.Derived == model.StateInProgress
	case FilterResolved:
		return tk.Derived == model.StateResolved
	default:
		return true
	}
}

func matchesQuery(tk model.Ticket, q string) bool {
	if strings.Contains(strings.ToLower(tk.Title), q) ||
		strings.Contains(strings.ToLower(tk.NumLabel), q) ||
		strings.Contains(strings.ToLower(tk.Slug), q) ||
		strings.Contains(strings.ToLower(tk.RawStatus), q) ||
		strings.Contains(strings.ToLower(tk.Type), q) ||
		strings.Contains(strings.ToLower(tk.Summary), q) {
		return true
	}
	return false
}

func (a *App) SelectProject(root string) {
	idx := a.projectIndex(root)
	if idx < 0 {
		return
	}
	p := &a.Projects[idx]
	a.SelectedProjectPath = p.Root
	a.LinkedDoc = nil
	a.navStack = nil
	a.DetailScroll = ui.ScrollState{}
	a.ListScroll = ui.ScrollState{}

	if !a.ephemeralPaths[p.Root] {
		a.cfg.SelectedProject = p.Root
		_ = config.Save(a.cfgPath, a.cfg)
	}

	if len(p.Efforts) > 0 {
		a.selectEffortLocked(&p.Efforts[0])
	} else {
		a.SelectedEffortSlug = ""
		a.SelectedTicketNum = 0
		a.SelectedTicketPath = ""
	}
	if len(p.Glossaries) > 0 {
		a.SelectedGlossaryID = p.Glossaries[0].ID
	} else {
		a.SelectedGlossaryID = ""
	}
	if len(p.ADRs) > 0 {
		a.SelectedADRID = p.ADRs[0].ID
	} else {
		a.SelectedADRID = ""
	}
	a.resetGitState()
	if a.ActiveTab == TabGit {
		a.EnsureGitLoaded()
	}
}

func (a *App) SelectEffort(slug string) {
	p := a.ActiveProject()
	if p == nil {
		return
	}
	for i := range p.Efforts {
		if p.Efforts[i].Slug == slug {
			a.selectEffortLocked(&p.Efforts[i])
			return
		}
	}
}

func (a *App) selectEffortLocked(eff *model.Effort) {
	a.SelectedEffortSlug = eff.Slug
	a.LinkedDoc = nil
	a.navStack = nil
	a.DetailScroll = ui.ScrollState{}
	a.ListScroll = ui.ScrollState{}
	a.pickDefaultTicket(eff)
}

func (a *App) pickDefaultTicket(eff *model.Effort) {
	a.SelectedTicketNum = 0
	a.SelectedTicketPath = ""
	if eff == nil || len(eff.Tickets) == 0 {
		return
	}
	// Prefer first Frontier ticket so actionable work is immediately visible.
	for i := range eff.Tickets {
		if eff.Tickets[i].Derived == model.StateFrontier {
			a.SelectedTicketNum = eff.Tickets[i].Number
			a.SelectedTicketPath = eff.Tickets[i].Path
			return
		}
	}
	a.SelectedTicketNum = eff.Tickets[0].Number
	a.SelectedTicketPath = eff.Tickets[0].Path
}

func (a *App) SelectTicket(tk model.Ticket) {
	a.ActiveTab = TabTickets
	a.LinkedDoc = nil
	a.SelectedTicketNum = tk.Number
	a.SelectedTicketPath = tk.Path
	a.DetailScroll = ui.ScrollState{}
}

// CanComment reports whether the active Project's tracker accepts local Markdown
// comments. Remote trackers stay read-only.
func (a *App) CanComment() bool {
	p := a.ActiveProject()
	return p != nil && p.Tracker == model.TrackerLocalMarkdown
}

func (a *App) OpenComment(tk *model.Ticket) {
	if tk == nil {
		return
	}
	if a.CommentTargetPath != tk.Path {
		a.CommentDraft = ""
	}
	a.CommentTargetPath = tk.Path
	a.CommentError = ""
	a.CommentOpen = true
}

func (a *App) CloseComment() {
	a.CommentOpen = false
	a.CommentError = ""
}

func (a *App) SubmitComment() {
	p := a.ActiveProject()
	tk := a.ActiveTicket()
	if p == nil || tk == nil || tk.Path != a.CommentTargetPath {
		a.CloseComment()
		return
	}
	append, err := model.AppendTicketComment(p.Root, tk.Path, a.CommentDraft, tk.Content)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrCommentConflict):
			a.CommentError = "文件已在外部修改，请刷新后重试。"
		case errors.Is(err, model.ErrEmptyComment):
			a.CommentError = "评论不能为空。"
		case errors.Is(err, model.ErrCommentPath):
			a.CommentError = "无法写入该文件（路径不安全）。"
		case errors.Is(err, os.ErrPermission):
			a.CommentError = "文件是只读的，无法写入。"
		default:
			a.CommentError = "写入失败：" + err.Error()
		}
		return
	}
	a.LastComment = &append
	a.LastCommentRoot = p.Root
	a.CommentDraft = ""
	a.CommentError = ""
	a.CommentOpen = false
	a.ReloadAll()
	a.PendingToast = "评论已添加"
}

func (a *App) UndoLastComment() {
	if a.LastComment == nil {
		return
	}
	root := a.LastCommentRoot
	if root == "" {
		root = a.SelectedProjectPath
	}
	if err := model.UndoCommentAppend(root, *a.LastComment); err != nil {
		switch {
		case errors.Is(err, model.ErrCommentConflict):
			a.PendingToast = "文件已变化，无法撤销"
		case errors.Is(err, model.ErrCommentPath):
			a.PendingToast = "无法撤销：路径不安全"
		default:
			a.PendingToast = "撤销失败：" + err.Error()
		}
		return
	}
	a.LastComment = nil
	a.LastCommentRoot = ""
	a.ReloadAll()
	a.PendingToast = "评论已撤销"
}

func (a *App) JumpToTicketNumber(num int) bool {
	eff := a.ActiveEffort()
	if eff == nil {
		return false
	}
	tk, _ := eff.TicketByNumber(num)
	if tk == nil {
		return false
	}
	if !matchesFilter(*tk, a.Filter) {
		a.Filter = FilterAll
	}
	if a.SearchQuery != "" && !matchesQuery(*tk, strings.ToLower(strings.TrimSpace(a.SearchQuery))) {
		a.SearchQuery = ""
	}
	a.SelectTicket(*tk)
	return true
}

// SetTab is a user-initiated view change, so it starts a fresh Back history.
func (a *App) SetTab(tab ViewTab) {
	if a.ActiveTab == tab && a.LinkedDoc == nil {
		return
	}
	a.ActiveTab = tab
	a.LinkedDoc = nil
	a.navStack = nil
	a.DetailScroll = ui.ScrollState{}
	if tab == TabGit {
		a.EnsureGitLoaded()
	}
}

// routeTab switches the detail pane while following an in-app link. It keeps the
// Back stack, which the link handler fills with the location being left.
func (a *App) routeTab(tab ViewTab) {
	a.ActiveTab = tab
	a.LinkedDoc = nil
	a.DetailScroll = ui.ScrollState{}
	if tab == TabGit {
		a.EnsureGitLoaded()
	}
}

func (a *App) SetFilter(f FilterKind) {
	if a.Filter == f {
		return
	}
	a.Filter = f
	a.ListScroll = ui.ScrollState{}
	a.syncTicketSelection()
}

func (a *App) AddProjectDir(dir string) bool {
	if dir == "" {
		return false
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	abs = filepath.Clean(abs)
	delete(a.ephemeralPaths, abs)
	a.cfg.AddProject(abs)
	_ = config.Save(a.cfgPath, a.cfg)

	if idx := a.projectIndex(abs); idx >= 0 {
		a.Projects[idx] = model.LoadProject(abs)
	} else {
		a.Projects = append(a.Projects, model.LoadProject(abs))
	}
	a.SelectProject(abs)
	return true
}

func (a *App) ScanParentDir(parentDir string) int {
	if parentDir == "" {
		return 0
	}
	found, err := model.DiscoverProjects(parentDir)
	if err != nil {
		return 0
	}
	added := 0
	for _, dir := range found {
		delete(a.ephemeralPaths, dir)
		if a.cfg.AddProject(dir) {
			added++
		}
		if idx := a.projectIndex(dir); idx >= 0 {
			a.Projects[idx] = model.LoadProject(dir)
		} else {
			a.Projects = append(a.Projects, model.LoadProject(dir))
		}
	}
	if added > 0 {
		_ = config.Save(a.cfgPath, a.cfg)
	}
	if a.SelectedProjectPath == "" && len(a.Projects) > 0 {
		a.SelectProject(a.Projects[0].Root)
	}
	return len(found)
}

func (a *App) RemoveProject(root string) {
	idx := a.projectIndex(root)
	if idx < 0 {
		return
	}
	delete(a.ephemeralPaths, root)
	a.cfg.RemoveProject(root)
	_ = config.Save(a.cfgPath, a.cfg)
	a.Projects = slices.Delete(a.Projects, idx, idx+1)
	if a.SelectedProjectPath == root {
		if len(a.Projects) > 0 {
			next := min(idx, len(a.Projects)-1)
			a.SelectProject(a.Projects[next].Root)
		} else {
			a.SelectedProjectPath = ""
			a.SelectedEffortSlug = ""
			a.SelectedTicketNum = 0
			a.SelectedTicketPath = ""
			a.SelectedGlossaryID = ""
			a.SelectedADRID = ""
			a.LinkedDoc = nil
		}
	}
}

func (a *App) ReloadAll() {
	for i := range a.Projects {
		a.Projects[i] = model.LoadProject(a.Projects[i].Root)
	}
	a.reconcileSelection()
	a.invalidateGitCache()
	if a.ActiveTab == TabGit {
		a.EnsureGitLoaded()
	}
	if idx := a.projectIndex(a.SelectedProjectPath); idx >= 0 {
		a.refreshSigRoot = a.Projects[idx].Root
		a.refreshSig = a.refreshSignature(a.Projects[idx].Root)
	}
}

// RefreshActiveIfChanged performs a lightweight read-only mtime signature check on
// the active Project and reloads only when disk metadata changed.
func (a *App) RefreshActiveIfChanged() bool {
	idx := a.projectIndex(a.SelectedProjectPath)
	if idx < 0 {
		return false
	}
	root := a.Projects[idx].Root
	sig := a.refreshSignature(root)
	if sig == a.refreshSig && a.refreshSigRoot == root {
		return false
	}
	a.refreshSig = sig
	a.refreshSigRoot = root
	a.Projects[idx] = model.LoadProject(root)
	a.reconcileSelection()
	a.invalidateGitCache()
	if a.ActiveTab == TabGit {
		a.EnsureGitLoaded()
	}
	return true
}

// refreshSignature stats the fixed metadata set plus any file the reader currently
// has open, so an external edit to an open linked document is noticed by polling.
func (a *App) refreshSignature(root string) string {
	var extra []string
	if a.LinkedDoc != nil && a.LinkedDoc.Path != "" {
		extra = append(extra, a.LinkedDoc.Path)
	}
	return model.DirSignature(root, extra...)
}

func (a *App) reconcileSelection() {
	p := a.ActiveProject()
	if p == nil {
		return
	}
	if a.LinkedDoc != nil {
		if updated, ok := model.ReadLocalDoc(p.Root, "", a.LinkedDoc.RelPath); ok {
			a.LinkedDoc = updated
		} else {
			a.LinkedDoc = nil
		}
	}
	// Keep documents recorded in the Back history current as well.
	for i := range a.navStack {
		prev := a.navStack[i].linkedDoc
		if prev == nil {
			continue
		}
		if updated, ok := model.ReadLocalDoc(p.Root, "", prev.RelPath); ok {
			a.navStack[i].linkedDoc = updated
		} else {
			a.navStack[i].linkedDoc = nil
		}
	}
	eff := a.ActiveEffort()
	if eff == nil {
		a.SelectedEffortSlug = ""
		a.SelectedTicketNum = 0
		a.SelectedTicketPath = ""
		return
	}
	a.SelectedEffortSlug = eff.Slug
	// Only a selection that no longer exists falls back to the default; a filter or
	// search that hides it keeps the reader's place.
	if a.chosenTicket(eff) == nil {
		a.pickDefaultTicket(eff)
	}
}

func (a *App) HandleMarkdownLink(currentFile, url string) {
	u := strings.TrimSpace(url)
	if u == "" {
		return
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "mailto:") {
		if a.services.OpenExternal != nil {
			a.services.OpenExternal(u)
		}
		return
	}
	p := a.ActiveProject()
	if p == nil {
		return
	}
	doc, ok := model.ReadLocalDoc(p.Root, currentFile, u)
	if !ok {
		return
	}

	// Remember where the reader was so Back can return there, including when the
	// link opens a known Glossary, ADR, Spec, Map, or Ticket.
	snap := a.currentNavSnapshot()

	// Route to structured views if the target is a known Ticket or Domain Doc.
	if eff := a.ActiveEffort(); eff != nil {
		if tk, _ := eff.TicketByPath(doc.Path); tk != nil {
			a.JumpToTicketNumber(tk.Number)
			a.pushNav(snap)
			return
		}
		if eff.MapDoc != nil && eff.MapDoc.Path == doc.Path {
			a.routeTab(TabMap)
			a.pushNav(snap)
			return
		}
		if eff.SpecDoc != nil && eff.SpecDoc.Path == doc.Path {
			a.routeTab(TabSpec)
			a.pushNav(snap)
			return
		}
	}
	for _, g := range p.Glossaries {
		if g.Path == doc.Path {
			a.SelectedGlossaryID = g.ID
			a.routeTab(TabGlossary)
			a.pushNav(snap)
			return
		}
	}
	for _, adr := range p.ADRs {
		if adr.Path == doc.Path {
			a.SelectedADRID = adr.ID
			a.routeTab(TabADRs)
			a.pushNav(snap)
			return
		}
	}

	a.LinkedDoc = doc
	a.DetailScroll = ui.ScrollState{}
	a.pushNav(snap)
}

func (a *App) currentNavSnapshot() navSnapshot {
	return navSnapshot{
		tab:        a.ActiveTab,
		linkedDoc:  a.LinkedDoc,
		glossaryID: a.SelectedGlossaryID,
		adrID:      a.SelectedADRID,
		ticketNum:  a.SelectedTicketNum,
		ticketPath: a.SelectedTicketPath,
		filter:     a.Filter,
		search:     a.SearchQuery,
	}
}

// pushNav records where the reader was before a link navigation. Repeated links to
// the same location are ignored so Back always moves.
func (a *App) pushNav(snap navSnapshot) {
	if snap.sameLocation(a.currentNavSnapshot()) {
		return
	}
	a.navStack = append(a.navStack, snap)
}

// CanGoBack reports whether the detail pane has a previous location to return to.
func (a *App) CanGoBack() bool {
	return len(a.navStack) > 0
}

// GoBack restores the previous document or structured view.
func (a *App) GoBack() bool {
	if len(a.navStack) == 0 {
		return false
	}
	snap := a.navStack[len(a.navStack)-1]
	a.navStack = a.navStack[:len(a.navStack)-1]
	a.ActiveTab = snap.tab
	a.LinkedDoc = snap.linkedDoc
	a.SelectedGlossaryID = snap.glossaryID
	a.SelectedADRID = snap.adrID
	a.SelectedTicketNum = snap.ticketNum
	a.SelectedTicketPath = snap.ticketPath
	a.Filter = snap.filter
	a.SearchQuery = snap.search
	a.DetailScroll = ui.ScrollState{}
	if a.ActiveTab == TabGit {
		a.EnsureGitLoaded()
	}
	return true
}

func (a *App) TriggerAddProject() {
	if a.services.PickFolder == nil {
		return
	}
	a.services.PickFolder("选择 Matt Pocock 项目目录", func(dir string) {
		if dir == "" {
			return
		}
		a.AddProjectDir(dir)
		if a.services.Invalidate != nil {
			a.services.Invalidate()
		}
	})
}

func (a *App) TriggerScanParent() {
	if a.services.PickFolder == nil {
		return
	}
	a.services.PickFolder("选择要扫描的父目录", func(dir string) {
		if dir == "" {
			return
		}
		count := a.ScanParentDir(dir)
		if count == 0 {
			a.PendingToast = "未发现 Matt Pocock 项目"
		}
		if a.services.Invalidate != nil {
			a.services.Invalidate()
		}
	})
}

func (a *App) projectIndex(root string) int {
	for i := range a.Projects {
		if a.Projects[i].Root == root {
			return i
		}
	}
	return -1
}

func (a *App) resetGitState() {
	a.GitRepo = model.GitRepo{}
	a.gitLoadedRoot = ""
	a.gitLoadedSig = ""
	a.SelectedWorktreePath = ""
	a.GitLogRef = ""
	a.GitSearchQuery = ""
	a.GitCommits = nil
	a.SelectedCommitHash = ""
	a.SelectedBranchName = ""
	a.SelectedChangePath = ""
	clear(a.expandedCommitFiles)
	clear(a.commitDetailCache)
	clear(a.commitFileDiffCache)
	clear(a.fileDiffCache)
}

func (a *App) invalidateGitCache() {
	a.gitLoadedSig = ""
	clear(a.commitDetailCache)
	clear(a.commitFileDiffCache)
	clear(a.fileDiffCache)
}

func (a *App) EnsureGitLoaded() {
	p := a.ActiveProject()
	if p == nil || p.Missing {
		a.resetGitState()
		return
	}
	if a.gitLoadedRoot == p.Root && a.gitLoadedSig == p.Signature {
		return
	}

	prevWT := a.SelectedWorktreePath
	prevCommit := a.SelectedCommitHash
	prevChange := a.SelectedChangePath

	a.GitRepo = model.LoadGitRepo(p.Root)
	a.gitLoadedRoot = p.Root
	a.gitLoadedSig = p.Signature
	clear(a.commitDetailCache)
	clear(a.commitFileDiffCache)
	clear(a.fileDiffCache)

	if !a.GitRepo.IsGit || len(a.GitRepo.Worktrees) == 0 {
		a.SelectedWorktreePath = ""
		a.GitCommits = nil
		a.SelectedCommitHash = ""
		a.SelectedChangePath = ""
		return
	}

	selectedWT := a.GitRepo.Worktrees[0].Path
	for _, wt := range a.GitRepo.Worktrees {
		if wt.Path == prevWT {
			selectedWT = wt.Path
			break
		}
	}
	a.SelectedWorktreePath = selectedWT
	a.reloadGitLog(prevCommit)
	if a.GitSubView == GitViewBranches {
		// The Branches list keeps a selected branch highlighted, so its tip stays
		// the detail. In the Logs subview the reader's chosen commit wins.
		a.restoreBranchSelection()
	}
	a.reconcileGitChange(prevChange)
}

func (a *App) ActiveWorktree() *model.GitWorktree {
	if !a.GitRepo.IsGit || len(a.GitRepo.Worktrees) == 0 {
		return nil
	}
	for i := range a.GitRepo.Worktrees {
		if a.GitRepo.Worktrees[i].Path == a.SelectedWorktreePath {
			return &a.GitRepo.Worktrees[i]
		}
	}
	return &a.GitRepo.Worktrees[0]
}

func (a *App) SelectWorktree(path string) {
	if a.SelectedWorktreePath == path && a.GitLogRef == "" {
		return
	}
	a.SelectedWorktreePath = path
	a.GitLogRef = ""
	a.SelectedBranchName = ""
	a.DetailScroll = ui.ScrollState{}
	a.ListScroll = ui.ScrollState{}
	a.reloadGitLog("")
	a.reconcileGitChange("")
}

func (a *App) SetGitSubView(v GitSubView) {
	if a.GitSubView == v {
		return
	}
	a.GitSubView = v
	a.ListScroll = ui.ScrollState{}
	a.DetailScroll = ui.ScrollState{}
	if v == GitViewStatus {
		a.reconcileGitChange(a.SelectedChangePath)
	}
}

func (a *App) SetGitLogRef(ref string) {
	if a.GitLogRef == ref {
		return
	}
	a.GitLogRef = ref
	a.DetailScroll = ui.ScrollState{}
	a.ListScroll = ui.ScrollState{}
	a.reloadGitLog("")
}

func (a *App) SelectBranch(br model.GitBranch) {
	a.SelectedBranchName = br.Name
	a.SelectedCommitHash = branchHash(br)
	a.DetailScroll = ui.ScrollState{}
}

func branchHash(br model.GitBranch) string {
	if br.FullHash != "" {
		return br.FullHash
	}
	return br.ShortHash
}

// restoreBranchSelection keeps a selected branch's commit detail across a refresh
// instead of falling back to the HEAD log's first commit.
func (a *App) restoreBranchSelection() {
	if a.SelectedBranchName == "" {
		return
	}
	for _, br := range a.GitRepo.Branches {
		if br.Name == a.SelectedBranchName {
			if hash := branchHash(br); hash != "" {
				a.SelectedCommitHash = hash
			}
			return
		}
	}
	// The branch no longer exists; drop the stale selection.
	a.SelectedBranchName = ""
}

func (a *App) OpenBranchLogs(branchName string) {
	a.SelectedBranchName = branchName
	a.GitSubView = GitViewLogs
	a.GitLogRef = branchName
	a.DetailScroll = ui.ScrollState{}
	a.ListScroll = ui.ScrollState{}
	a.reloadGitLog("")
}

func (a *App) SelectCommit(hash string) {
	if hash == "" {
		return
	}
	a.SelectedCommitHash = hash
	a.DetailScroll = ui.ScrollState{}
}

func (a *App) SelectChange(path string) {
	a.SelectedChangePath = path
	a.DetailScroll = ui.ScrollState{}
}

func (a *App) ActiveChange() *model.GitFileStatus {
	wt := a.ActiveWorktree()
	if wt == nil || len(wt.Changes) == 0 {
		return nil
	}
	for i := range wt.Changes {
		if wt.Changes[i].Path == a.SelectedChangePath {
			return &wt.Changes[i]
		}
	}
	return &wt.Changes[0]
}

func (a *App) ActiveCommitDetail() (model.GitCommitDetail, bool) {
	detail, status := a.ActiveCommitDetailState()
	return detail, status == gitDetailReady
}

// ActiveCommitDetailState distinguishes a missing selection from a commit whose
// content is not stored locally, so the detail pane can say which one it is.
func (a *App) ActiveCommitDetailState() (model.GitCommitDetail, gitDetailStatus) {
	wt := a.ActiveWorktree()
	if wt == nil || a.SelectedCommitHash == "" {
		return model.GitCommitDetail{}, gitDetailNone
	}
	key := wt.Path + "|" + a.SelectedCommitHash
	if cached, ok := a.commitDetailCache[key]; ok {
		if cached.unavailable {
			return model.GitCommitDetail{}, gitDetailUnavailable
		}
		return cached.detail, gitDetailReady
	}
	detail, err := model.LoadGitCommitDetail(wt.Path, a.SelectedCommitHash)
	if err != nil {
		a.commitDetailCache[key] = cachedCommitDetail{unavailable: true}
		return model.GitCommitDetail{}, gitDetailUnavailable
	}
	a.commitDetailCache[key] = cachedCommitDetail{detail: detail}
	return detail, gitDetailReady
}

func (a *App) ActiveFileDiff(ch model.GitFileStatus) cachedFileDiff {
	wt := a.ActiveWorktree()
	if wt == nil {
		return cachedFileDiff{}
	}
	key := wt.Path + "|" + ch.Code + "|" + ch.Path
	if cached, ok := a.fileDiffCache[key]; ok {
		return cached
	}
	text, lang, meta := model.LoadGitFileDiff(wt.Path, ch)
	res := cachedFileDiff{content: text, lang: lang, truncated: meta.Truncated, unavailable: meta.Unavailable}
	a.fileDiffCache[key] = res
	return res
}

func (a *App) IsCommitFileExpanded(hash, path string) bool {
	return a.expandedCommitFiles[hash+"|"+path]
}

func (a *App) ToggleCommitFile(hash, path string) {
	key := hash + "|" + path
	if a.expandedCommitFiles[key] {
		delete(a.expandedCommitFiles, key)
		return
	}
	a.expandedCommitFiles[key] = true
}

func (a *App) AllCommitFilesExpanded(detail model.GitCommitDetail) bool {
	if len(detail.Files) == 0 {
		return false
	}
	for _, f := range detail.Files {
		if !a.expandedCommitFiles[detail.Hash+"|"+f.Path] {
			return false
		}
	}
	return true
}

func (a *App) ToggleAllCommitFiles(detail model.GitCommitDetail) {
	expand := !a.AllCommitFilesExpanded(detail)
	for _, f := range detail.Files {
		key := detail.Hash + "|" + f.Path
		if expand {
			a.expandedCommitFiles[key] = true
		} else {
			delete(a.expandedCommitFiles, key)
		}
	}
}

func (a *App) CommitFileDiff(hash string, file model.GitCommitFileStat) cachedFileDiff {
	wt := a.ActiveWorktree()
	if wt == nil || hash == "" || file.Path == "" {
		return cachedFileDiff{}
	}
	key := wt.Path + "|" + hash + "|" + file.Path
	if cached, ok := a.commitFileDiffCache[key]; ok {
		return cached
	}
	text, meta := model.LoadGitCommitFileDiff(wt.Path, hash, file)
	res := cachedFileDiff{content: text, lang: "diff", truncated: meta.Truncated, unavailable: meta.Unavailable}
	a.commitFileDiffCache[key] = res
	return res
}

func (a *App) FilteredGitCommits() []model.GitCommit {
	q := strings.ToLower(strings.TrimSpace(a.GitSearchQuery))
	if q == "" {
		return a.GitCommits
	}
	out := make([]model.GitCommit, 0, len(a.GitCommits))
	for _, cm := range a.GitCommits {
		if strings.Contains(strings.ToLower(cm.ShortHash), q) ||
			strings.Contains(strings.ToLower(cm.Hash), q) ||
			strings.Contains(strings.ToLower(cm.Subject), q) ||
			strings.Contains(strings.ToLower(cm.Author), q) ||
			strings.Contains(strings.ToLower(strings.Join(cm.Refs, " ")), q) {
			out = append(out, cm)
		}
	}
	return out
}

func (a *App) FilteredGitBranches() []model.GitBranch {
	q := strings.ToLower(strings.TrimSpace(a.GitSearchQuery))
	if q == "" {
		return a.GitRepo.Branches
	}
	out := make([]model.GitBranch, 0, len(a.GitRepo.Branches))
	for _, br := range a.GitRepo.Branches {
		if strings.Contains(strings.ToLower(br.Name), q) ||
			strings.Contains(strings.ToLower(br.Subject), q) ||
			strings.Contains(strings.ToLower(br.ShortHash), q) {
			out = append(out, br)
		}
	}
	return out
}

func (a *App) reloadGitLog(preferHash string) {
	wt := a.ActiveWorktree()
	if wt == nil {
		a.GitCommits = nil
		a.SelectedCommitHash = ""
		return
	}
	a.GitCommits = model.LoadGitLog(wt.Path, a.GitLogRef, 80)
	if len(a.GitCommits) == 0 {
		a.SelectedCommitHash = ""
		return
	}
	if preferHash != "" {
		for _, cm := range a.GitCommits {
			if cm.Hash == preferHash || cm.ShortHash == preferHash {
				a.SelectedCommitHash = cm.Hash
				return
			}
		}
	}
	a.SelectedCommitHash = a.GitCommits[0].Hash
}

func (a *App) reconcileGitChange(preferPath string) {
	wt := a.ActiveWorktree()
	if wt == nil || len(wt.Changes) == 0 {
		a.SelectedChangePath = ""
		return
	}
	for _, ch := range wt.Changes {
		if ch.Path == preferPath {
			a.SelectedChangePath = ch.Path
			return
		}
	}
	a.SelectedChangePath = wt.Changes[0].Path
}

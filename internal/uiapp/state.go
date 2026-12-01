package uiapp

import (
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
	RawMode            bool

	ListScroll   ui.ScrollState
	DetailScroll ui.ScrollState
	PendingToast string
}

func New(opts Options) *App {
	cfg, _ := config.Load(opts.ConfigPath)
	a := &App{
		cfgPath:        opts.ConfigPath,
		cfg:            cfg,
		services:       opts.Services,
		ephemeralPaths: make(map[string]bool),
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

func (a *App) ActiveTicket() *model.Ticket {
	eff := a.ActiveEffort()
	if eff == nil || len(eff.Tickets) == 0 {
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

func (a *App) SetTab(tab ViewTab) {
	if a.ActiveTab == tab && a.LinkedDoc == nil {
		return
	}
	a.ActiveTab = tab
	a.LinkedDoc = nil
	a.DetailScroll = ui.ScrollState{}
}

func (a *App) SetFilter(f FilterKind) {
	if a.Filter == f {
		return
	}
	a.Filter = f
	a.ListScroll = ui.ScrollState{}
	filtered := a.FilteredTickets()
	if len(filtered) > 0 {
		found := false
		for _, tk := range filtered {
			if tk.Path == a.SelectedTicketPath {
				found = true
				break
			}
		}
		if !found {
			a.SelectedTicketNum = filtered[0].Number
			a.SelectedTicketPath = filtered[0].Path
			a.DetailScroll = ui.ScrollState{}
		}
	}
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
}

// RefreshActiveIfChanged performs a lightweight read-only mtime signature check on
// the active Project and reloads only when disk metadata changed.
func (a *App) RefreshActiveIfChanged() bool {
	idx := a.projectIndex(a.SelectedProjectPath)
	if idx < 0 {
		return false
	}
	root := a.Projects[idx].Root
	sig := model.DirSignature(root)
	if sig == a.Projects[idx].Signature {
		return false
	}
	a.Projects[idx] = model.LoadProject(root)
	a.reconcileSelection()
	return true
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
	eff := a.ActiveEffort()
	if eff == nil {
		a.SelectedEffortSlug = ""
		a.SelectedTicketNum = 0
		a.SelectedTicketPath = ""
		return
	}
	a.SelectedEffortSlug = eff.Slug
	if a.ActiveTicket() == nil {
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

	// Route to structured views if the target is a known Ticket or Domain Doc.
	if eff := a.ActiveEffort(); eff != nil {
		if tk, _ := eff.TicketByPath(doc.Path); tk != nil {
			a.JumpToTicketNumber(tk.Number)
			return
		}
		if eff.MapDoc != nil && eff.MapDoc.Path == doc.Path {
			a.SetTab(TabMap)
			return
		}
		if eff.SpecDoc != nil && eff.SpecDoc.Path == doc.Path {
			a.SetTab(TabSpec)
			return
		}
	}
	for _, g := range p.Glossaries {
		if g.Path == doc.Path {
			a.SelectedGlossaryID = g.ID
			a.SetTab(TabGlossary)
			return
		}
	}
	for _, adr := range p.ADRs {
		if adr.Path == doc.Path {
			a.SelectedADRID = adr.ID
			a.SetTab(TabADRs)
			return
		}
	}

	a.LinkedDoc = doc
	a.DetailScroll = ui.ScrollState{}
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

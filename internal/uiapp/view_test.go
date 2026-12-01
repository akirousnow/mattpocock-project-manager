package uiapp

import (
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"mattpocock-pm/internal/config"
	"mattpocock-pm/internal/model"
)

func TestHeadlessUIWorkflow(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "sample-project")
	writeFile(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	writeFile(t, filepath.Join(proj, "GLOSSARY.md"), "# Sample\n\n**Widget**: A sample widget.\n")
	writeFile(t, filepath.Join(proj, "docs", "adr", "0001-choice.md"), "# First Choice\n\nWe picked Go.\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "map.md"), "# Map\n\nSee [Research](./issues/01-research.md).\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "spec.md"), "# Spec\n\nBuild alpha.\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "issues", "01-research.md"), "# Research\n\nType: research\nStatus: resolved\n\n## Answer\nDone. [Report](../research/notes.md)\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "issues", "02-build.md"), "# 02: Build Core\n\n**Blocked by:** [01 Research](01-research.md)\n**Status:** ready-for-agent\n\n- [x] Init\n- [ ] Ship\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "issues", "03-polish.md"), "# 03: Polish UI\n\n**Blocked by:** [02 Build Core](02-build.md)\n**Status:** ready-for-agent\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "research", "notes.md"), "# Deep Research Notes\n\nFindings.\n")

	cfgPath := filepath.Join(dir, "config.json")
	var themeSet config.ThemeMode
	var openedURL string
	app := New(Options{
		ConfigPath:  cfgPath,
		InitialPath: proj,
		Services: Services{
			OnThemeChange: func(m config.ThemeMode) { themeSet = m },
			OpenExternal:  func(u string) { openedURL = u },
		},
	})

	// Initial selection should prefer the first Frontier ticket (#02).
	if tk := app.ActiveTicket(); tk == nil || tk.Number != 2 || tk.Derived != model.StateFrontier {
		t.Fatalf("expected active frontier ticket #02, got %+v", tk)
	}

	// Render full Native GPU frame headlessly via ui.NewTester.
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if !tt.HasText("sample-project") || !tt.HasText("Build Core") {
		t.Fatalf("expected rendered frame to show project and active ticket, texts=%v", tt.Texts())
	}

	// Click "Blocked" filter chip -> selects #03.
	if err := tt.Click("Blocked"); err != nil {
		t.Fatalf("click Blocked chip: %v", err)
	}
	tt.Frame()
	if tk := app.ActiveTicket(); tk == nil || tk.Number != 3 {
		t.Fatalf("expected blocked ticket #03, got %+v", tk)
	}

	// Click blocker jump chip to #02 -> automatically resets filter to All and selects #02.
	if err := tt.Click("#02 Build Core"); err != nil {
		t.Fatalf("click blocker chip #02: %v", err)
	}
	tt.Frame()
	if app.Filter != FilterAll || app.ActiveTicket().Number != 2 {
		t.Fatalf("unexpected state after jump: filter=%v active=%v", app.Filter, app.ActiveTicket().Number)
	}

	// Toggle Raw mode via button click and render.
	if err := tt.Click("查看原文"); err != nil {
		t.Fatalf("click raw toggle: %v", err)
	}
	tt.Frame()
	if !app.RawMode {
		t.Fatal("expected RawMode enabled after clicking 查看原文")
	}
	app.RawMode = false

	// Navigate relative links: map -> ticket #01 -> research/notes.md -> external URL.
	app.SetTab(TabMap)
	tt.Frame()
	app.HandleMarkdownLink(app.ActiveEffort().MapDoc.Path, "./issues/01-research.md")
	if app.ActiveTab != TabTickets || app.ActiveTicket().Number != 1 {
		t.Fatalf("expected link to jump to ticket #01, got tab=%v ticket=%+v", app.ActiveTab, app.ActiveTicket())
	}
	app.HandleMarkdownLink(app.ActiveTicket().Path, "../research/notes.md")
	if app.LinkedDoc == nil || app.LinkedDoc.Title != "Deep Research Notes" {
		t.Fatalf("expected LinkedDoc to open research/notes.md, got %+v", app.LinkedDoc)
	}
	tt.Frame()

	app.HandleMarkdownLink(app.LinkedDoc.Path, "https://example.com")
	if openedURL != "https://example.com" {
		t.Fatalf("expected external link callback, got %q", openedURL)
	}

	// Visit all Domain Doc tabs headlessly (both Light and Dark).
	for _, tab := range []ViewTab{TabSpec, TabGlossary, TabADRs} {
		app.SetTab(tab)
		tt.Frame()
	}
	tt.SetDark(true)
	tt.Frame()

	// Theme toggle persists to config.json.
	app.ToggleTheme(false)
	if themeSet != config.ThemeDark {
		t.Fatalf("expected ThemeDark, got %q", themeSet)
	}

	// Verify F5 shortcut triggers reload without panicking.
	tt.Key(0, ui.KeyF5)
	tt.Frame()

	// Verify mtime-signature refresh detects live disk change.
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "issues", "02-build.md"), "# 02: Build Core\n\n**Blocked by:** [01 Research](01-research.md)\n**Status:** resolved\n\n- [x] Init\n- [x] Ship\n")
	if !app.RefreshActiveIfChanged() {
		t.Fatal("expected RefreshActiveIfChanged to detect modified ticket")
	}
	eff := app.ActiveEffort()
	if eff.Stats.Resolved != 2 || eff.Stats.Frontier != 1 || eff.Stats.Blocked != 0 {
		t.Fatalf("expected #03 unblocked into Frontier after #02 resolved, got %+v", eff.Stats)
	}
}

func TestHeadlessRenderMyGoAppDemoReadOnly(t *testing.T) {
	demoPath := "/home/yee/work/self/mygo-app"
	if _, err := os.Stat(demoPath); err != nil {
		t.Skip("demo repo /home/yee/work/self/mygo-app not present")
	}

	app := New(Options{InitialPath: demoPath})
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("mygo-app") || !tt.HasText("typora-mygo") {
		t.Fatalf("expected mygo-app and typora-mygo visible in demo frame")
	}

	// Exercise every tab + filter against the real mygo-app repository.
	for _, f := range []FilterKind{FilterAll, FilterFrontier, FilterBlocked, FilterInProgress, FilterResolved} {
		app.SetFilter(f)
		tt.Frame()
	}
	for _, tab := range []ViewTab{TabMap, TabSpec, TabGlossary, TabADRs, TabGit, TabTickets} {
		app.SetTab(tab)
		tt.Frame()
	}

	if dumpDir := os.Getenv("MATT_PM_SNAPSHOT_DIR"); dumpDir != "" {
		app.SetFilter(FilterAll)
		app.SetTab(TabTickets)
		app.JumpToTicketNumber(30)
		tt.SetDark(false)
		tt.Frame()
		dumpPNG(t, filepath.Join(dumpDir, "demo-light-tickets.png"), tt.Image())

		app.SetTab(TabGit)
		app.SetGitSubView(GitViewLogs)
		tt.SetDark(false)
		tt.Frame()
		dumpPNG(t, filepath.Join(dumpDir, "demo-light-git-logs.png"), tt.Image())

		app.SetGitSubView(GitViewBranches)
		tt.SetDark(true)
		tt.Frame()
		dumpPNG(t, filepath.Join(dumpDir, "demo-dark-git-branches.png"), tt.Image())
	}
}

func TestHeadlessGitWorktreesUI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}

	base := t.TempDir()
	mainRepo := filepath.Join(base, "proj-git")
	wtDir := filepath.Join(base, "proj-git-wt")

	runGitTest(t, base, "init", mainRepo)
	runGitTest(t, mainRepo, "config", "user.name", "Tester")
	runGitTest(t, mainRepo, "config", "user.email", "tester@example.com")
	writeFile(t, filepath.Join(mainRepo, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	writeFile(t, filepath.Join(mainRepo, "app.go"), "package main\n")
	runGitTest(t, mainRepo, "add", ".")
	runGitTest(t, mainRepo, "commit", "-m", "feat: bootstrap")
	writeFile(t, filepath.Join(mainRepo, "app.go"), "package main\n\nfunc main() {}\n")
	runGitTest(t, mainRepo, "add", "app.go")
	runGitTest(t, mainRepo, "commit", "-m", "feat: add main")

	runGitTest(t, mainRepo, "worktree", "add", "-b", "feat/worktree-demo", wtDir)
	writeFile(t, filepath.Join(wtDir, "app.go"), "package main\n\nfunc main() { println(\"hi\") }\n")

	app := New(Options{InitialPath: mainRepo})
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()

	// Switch to Git tab via top segmented bar.
	app.SetTab(TabGit)
	tt.Frame()
	if !app.GitRepo.IsGit || len(app.GitRepo.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees loaded, got %+v", app.GitRepo)
	}
	if !tt.HasText("Worktrees") || !tt.HasText("feat/worktree-demo") || !tt.HasText("feat: add main") {
		t.Fatalf("expected git worktree and commit texts visible")
	}

	// Click linked worktree, then switch to Status to view dirty diff.
	if err := tt.Click("feat/worktree-demo"); err != nil {
		t.Fatalf("click linked worktree: %v", err)
	}
	tt.Frame()
	if app.SelectedWorktreePath != wtDir {
		t.Fatalf("expected selected worktree %q, got %q", wtDir, app.SelectedWorktreePath)
	}

	if err := tt.Click("Status"); err != nil {
		t.Fatalf("click Status chip: %v", err)
	}
	tt.Frame()
	if ch := app.ActiveChange(); ch == nil || ch.Path != "app.go" {
		t.Fatalf("expected dirty app.go selected, got %+v", ch)
	}

	// Switch to Branches and open branch logs.
	if err := tt.Click("Branches"); err != nil {
		t.Fatalf("click Branches chip: %v", err)
	}
	tt.Frame()
	app.OpenBranchLogs("feat/worktree-demo")
	tt.Frame()
	if app.GitSubView != GitViewLogs || app.GitLogRef != "feat/worktree-demo" {
		t.Fatalf("unexpected branch log state: view=%v ref=%q", app.GitSubView, app.GitLogRef)
	}
}

func runGitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
}

func dumpPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

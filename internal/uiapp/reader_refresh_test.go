package uiapp

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func readerFixture(t *testing.T) (string, *App) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	writeFile(t, filepath.Join(root, ".scratch", "alpha", "spec.md"), "# Source specification\n\n[Read A](notes/a.md)\n")
	writeFile(t, filepath.Join(root, ".scratch", "alpha", "notes", "a.md"), "# Document A\n\n[Read B](b.md)\n")
	writeFile(t, filepath.Join(root, ".scratch", "alpha", "notes", "b.md"), "# Document B\n\nOld text.\n")
	writeFile(t, filepath.Join(root, ".scratch", "alpha", "issues", "01-first.md"), "# First open ticket\n\nStatus: ready-for-agent\n")
	writeFile(t, filepath.Join(root, ".scratch", "alpha", "issues", "02-second.md"), "# Second resolved ticket\n\nStatus: resolved\n")
	return root, New(Options{InitialPath: root})
}

func TestRefreshUpdatesOpenLinkedDocument(t *testing.T) {
	root, app := readerFixture(t)
	app.SetTab(TabSpec)
	app.HandleMarkdownLink(filepath.Join(root, ".scratch", "alpha", "spec.md"), "notes/b.md")
	if app.LinkedDoc == nil {
		t.Fatal("document B did not open")
	}
	writeFile(t, app.LinkedDoc.Path, "# Document B\n\nNew text written outside the application.\n")
	refreshed := app.RefreshActiveIfChanged()
	if !refreshed || !strings.Contains(app.LinkedDoc.Content, "New text") {
		t.Fatalf("open Markdown stays stale after disk edit: refreshed=%v cached=%q", refreshed, app.LinkedDoc.Content)
	}
}

func TestGitStatusRefreshAfterUnstagedEdit(t *testing.T) {
	root := t.TempDir()
	runGitTest(t, root, "init")
	runGitTest(t, root, "config", "user.name", "Review")
	runGitTest(t, root, "config", "user.email", "review@example.invalid")
	writeFile(t, filepath.Join(root, "app.go"), "package main\n")
	runGitTest(t, root, "add", "app.go")
	runGitTest(t, root, "commit", "-m", "base")

	app := New(Options{InitialPath: root})
	app.SetTab(TabGit)
	app.SetGitSubView(GitViewStatus)
	if app.ActiveWorktree().DirtyCount != 0 {
		t.Fatal("fixture not clean")
	}

	writeFile(t, filepath.Join(root, "app.go"), "package main\n\nfunc main() {}\n")
	if refreshed := app.RefreshActiveIfChanged(); !refreshed || app.ActiveWorktree().DirtyCount != 1 {
		t.Fatalf("poll/focus refresh preserves stale clean Status: refreshed=%v dirtyCount=%d", refreshed, app.ActiveWorktree().DirtyCount)
	}
}

func TestBranchSelectionSurvivesRefresh(t *testing.T) {
	root := t.TempDir()
	runGitTest(t, root, "init", "-b", "main")
	runGitTest(t, root, "config", "user.name", "Review")
	runGitTest(t, root, "config", "user.email", "review@example.invalid")
	writeFile(t, filepath.Join(root, "app.go"), "package main\n")
	runGitTest(t, root, "add", "app.go")
	runGitTest(t, root, "commit", "-m", "base")
	runGitTest(t, root, "checkout", "-b", "side")
	runGitTest(t, root, "commit", "--allow-empty", "-m", "side branch commit")
	side := reviewGitHead(t, root)
	runGitTest(t, root, "checkout", "main")

	app := New(Options{InitialPath: root})
	app.SetTab(TabGit)
	app.SetGitSubView(GitViewBranches)
	found := false
	for _, br := range app.GitRepo.Branches {
		if br.Name == "side" {
			app.SelectBranch(br)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("side branch missing")
	}
	before, ok := app.ActiveCommitDetail()
	if !ok || before.Hash != side {
		t.Fatalf("fixture did not select side: %+v", before)
	}

	app.ReloadAll()
	after, ok := app.ActiveCommitDetail()
	if !ok || after.Hash != side {
		t.Fatalf("branch stays selected but detail changes on refresh: selectedBranch=%q selectedCommit=%q wanted=%q detail=%q", app.SelectedBranchName, app.SelectedCommitHash, side, after.Subject)
	}
}

func reviewGitHead(t *testing.T, root string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func TestEmptyFilterClearsTicketDetail(t *testing.T) {
	_, app := readerFixture(t)
	app.SetFilter(FilterBlocked)
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if len(app.FilteredTickets()) != 0 || !tt.HasText("无匹配 Ticket") {
		t.Fatal("fixture has unexpected blocked tickets")
	}
	if app.ActiveTicket() != nil {
		t.Fatalf("empty filtered list still renders hidden ticket detail: selected=%q", app.ActiveTicket().Title)
	}
}

func TestSearchUpdatesTicketDetail(t *testing.T) {
	_, app := readerFixture(t)
	app.SearchQuery = "Second resolved"
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	visible := app.FilteredTickets()
	if len(visible) != 1 || visible[0].Number != 2 {
		t.Fatal("search fixture did not produce only ticket 2")
	}
	if app.ActiveTicket() == nil || app.ActiveTicket().Number != 2 {
		t.Fatalf("search shows only ticket 2 but detail shows %+v", app.ActiveTicket())
	}
}

func TestBackAcrossTwoDocumentLinks(t *testing.T) {
	root, app := readerFixture(t)
	app.SetTab(TabSpec)
	app.HandleMarkdownLink(filepath.Join(root, ".scratch", "alpha", "spec.md"), "notes/a.md")
	if app.LinkedDoc == nil {
		t.Fatal("document A did not open")
	}
	app.HandleMarkdownLink(app.LinkedDoc.Path, "b.md")
	if app.LinkedDoc == nil || app.LinkedDoc.Title != "Document B" {
		t.Fatal("document B did not open")
	}
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.LinkedDoc == nil || app.LinkedDoc.Title != "Document A" {
		t.Fatalf("Back from B should restore A; actual linkedDoc=%+v tab=%d", app.LinkedDoc, app.ActiveTab)
	}
}

func TestStructuredDocLinkKeepsBackNavigation(t *testing.T) {
	root, _ := readerFixture(t)
	writeFile(t, filepath.Join(root, "GLOSSARY.md"), "# Project glossary\n")
	app := New(Options{InitialPath: root})
	app.SetTab(TabSpec)
	app.HandleMarkdownLink(filepath.Join(root, ".scratch", "alpha", "spec.md"), "../../GLOSSARY.md")
	if app.ActiveTab != TabGlossary {
		t.Fatal("fixture did not navigate to Glossary")
	}
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("relative link to known Domain Doc loses Back navigation: %v", err)
	}
	tt.Frame()
	if app.ActiveTab != TabSpec {
		t.Fatalf("Back did not restore Spec: tab=%d", app.ActiveTab)
	}
}

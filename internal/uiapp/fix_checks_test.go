package uiapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"mattpocock-pm/internal/model"
)

func fixProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs/agents/issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	writeFile(t, filepath.Join(root, ".scratch/alpha/spec.md"), "# Spec\n\n[Read A](notes/a.md)\n")
	writeFile(t, filepath.Join(root, ".scratch/alpha/notes/a.md"), "# A\n\n[Glossary](../../../GLOSSARY.md)\n")
	writeFile(t, filepath.Join(root, "GLOSSARY.md"), "# Glossary\n")
	writeFile(t, filepath.Join(root, ".scratch/alpha/issues/01-first.md"), "# First\n\nStatus: ready-for-agent\n")
	writeFile(t, filepath.Join(root, ".scratch/alpha/issues/02-second.md"), "# Second\n\nStatus: resolved\n")
	return root
}

func TestFixBackStackPreserved(t *testing.T) {
	root := fixProject(t)
	app := New(Options{InitialPath: root})
	app.SetTab(TabSpec)
	spec := filepath.Join(root, ".scratch/alpha/spec.md")
	app.HandleMarkdownLink(spec, "notes/a.md")
	if app.LinkedDoc == nil {
		t.Fatal("document A did not open")
	}
	app.HandleMarkdownLink(app.LinkedDoc.Path, "../../../GLOSSARY.md")
	if app.ActiveTab != TabGlossary {
		t.Fatalf("did not reach glossary: tab=%d", app.ActiveTab)
	}
	if !app.GoBack() || app.LinkedDoc == nil {
		t.Fatal("first Back did not restore document A")
	}
	if !app.GoBack() || app.ActiveTab != TabSpec {
		t.Fatal("second Back did not restore Spec")
	}
}

func TestFixGlossaryToGlossaryBack(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs/agents/issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	writeFile(t, filepath.Join(root, "GLOSSARY-MAP.md"), "# Map\n\n- [Alpha](./src/alpha/GLOSSARY.md)\n- [Beta](./src/beta/GLOSSARY.md)\n")
	writeFile(t, filepath.Join(root, "src/alpha/GLOSSARY.md"), "# Alpha\n")
	writeFile(t, filepath.Join(root, "src/beta/GLOSSARY.md"), "# Beta\n")
	app := New(Options{InitialPath: root})
	app.SetTab(TabGlossary)
	var alpha *model.DomainDoc
	for i := range app.ActiveProject().Glossaries {
		if app.ActiveProject().Glossaries[i].RelPath == "src/alpha/GLOSSARY.md" {
			alpha = &app.ActiveProject().Glossaries[i]
		}
	}
	if alpha == nil {
		t.Fatalf("alpha glossary missing: %+v", app.ActiveProject().Glossaries)
	}
	app.SelectedGlossaryID = alpha.ID
	app.HandleMarkdownLink(alpha.Path, "../beta/GLOSSARY.md")
	if app.ActiveGlossary() == nil || app.ActiveGlossary().RelPath != "src/beta/GLOSSARY.md" {
		t.Fatalf("did not reach beta glossary: %+v", app.ActiveGlossary())
	}
	if !app.CanGoBack() {
		t.Fatal("same-tab glossary link has no Back history")
	}
}

func TestFixSelectionSurvivesEmptySearch(t *testing.T) {
	root := fixProject(t)
	app := New(Options{InitialPath: root})
	eff := app.ActiveEffort()
	var second *model.Ticket
	for i := range eff.Tickets {
		if eff.Tickets[i].Number == 2 {
			second = &eff.Tickets[i]
		}
	}
	if second == nil {
		t.Fatal("ticket 2 missing")
	}
	app.SelectedTicketNum = second.Number
	app.SelectedTicketPath = second.Path
	app.SearchQuery = "no such ticket"
	app.syncTicketSelection()
	app.SearchQuery = ""
	app.syncTicketSelection()
	if app.SelectedTicketPath != second.Path {
		t.Fatalf("reader selection lost after empty search: selected=%q want=%q", app.SelectedTicketPath, second.Path)
	}
}

func TestFixTicketBackButton(t *testing.T) {
	root := fixProject(t)
	app := New(Options{InitialPath: root})
	app.SetTab(TabSpec)
	app.HandleMarkdownLink(filepath.Join(root, ".scratch/alpha/spec.md"), "issues/01-first.md")
	if app.ActiveTab != TabTickets || !app.CanGoBack() {
		t.Fatalf("ticket link did not record history: tab=%d canBack=%v", app.ActiveTab, app.CanGoBack())
	}
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if !tt.HasText("返回") {
		t.Fatal("Ticket detail has no Back button")
	}
}

func TestFixTicketBackReturnsToSourceDocument(t *testing.T) {
	root := fixProject(t)
	app := New(Options{InitialPath: root})
	app.SetTab(TabSpec)
	app.HandleMarkdownLink(filepath.Join(root, ".scratch/alpha/spec.md"), "issues/01-first.md")
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click Back in Ticket detail: %v", err)
	}
	tt.Frame()
	if app.ActiveTab != TabSpec {
		t.Fatalf("Back from a Ticket did not restore Spec: tab=%d", app.ActiveTab)
	}
}

func TestFixIncompleteStatusPatchShowsMessage(t *testing.T) {
	clone := fixPartialCloneWithLocalEdit(t)
	app := New(Options{InitialPath: clone})
	app.SetTab(TabGit)
	app.SetGitSubView(GitViewStatus)
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	change := app.ActiveChange()
	if change == nil || change.Path != "document.md" {
		t.Fatalf("fixture lost the dirty file: %+v", change)
	}
	if !tt.HasText("内容未保存在本地") {
		t.Fatal("incomplete Status patch rendered without the unavailable message")
	}
	if tt.HasText("Edited again.") {
		t.Fatal("incomplete Status patch rendered as the complete change")
	}
}

// fixPartialCloneWithLocalEdit builds a partial clone whose worktree and index
// copies of document.md exist locally while HEAD's blob never arrived.
func fixPartialCloneWithLocalEdit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	base := t.TempDir()
	origin := filepath.Join(base, "origin")
	runGitTest(t, base, "init", origin)
	runGitTest(t, origin, "config", "user.name", "Review")
	runGitTest(t, origin, "config", "user.email", "review@example.invalid")
	runGitTest(t, origin, "config", "uploadpack.allowFilter", "true")
	writeFile(t, filepath.Join(origin, "document.md"), "# Head version\n")
	runGitTest(t, origin, "add", "document.md")
	runGitTest(t, origin, "commit", "-m", "initial")
	clone := filepath.Join(base, "partial")
	runGitTest(t, base, "clone", "--filter=blob:none", "--no-checkout", "file://"+origin, clone)
	writeFile(t, filepath.Join(clone, "document.md"), "# Head version\n\nStaged locally.\n")
	runGitTest(t, clone, "add", "document.md")
	writeFile(t, filepath.Join(clone, "document.md"), "# Head version\n\nStaged locally.\n\nEdited again.\n")
	return clone
}

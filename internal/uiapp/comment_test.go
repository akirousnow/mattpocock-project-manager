package uiapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"mattpocock-pm/internal/model"
)

func TestCommentComposerAppendsToTicket(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "sample-project")
	writeFile(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	ticketPath := filepath.Join(proj, ".scratch", "alpha", "issues", "01-build.md")
	original := "# 01: Build\n\nStatus: ready-for-agent\n\n- [ ] Ship\n"
	writeFile(t, ticketPath, original)

	app := New(Options{ConfigPath: filepath.Join(dir, "config.json"), InitialPath: proj})
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()

	if err := tt.Click("写评论"); err != nil {
		t.Fatalf("open comment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("添加评论") {
		t.Fatalf("comment modal not shown; texts=%v", tt.Texts())
	}

	tt.Type("Looks good.")
	if err := tt.Click("提交"); err != nil {
		t.Fatalf("submit comment: %v", err)
	}
	tt.Frame()

	got, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "## Comments\n\nLooks good.\n") {
		t.Fatalf("comment not appended:\n%s", got)
	}
	if app.CommentOpen {
		t.Fatal("modal stayed open after a successful append")
	}
	if app.LastComment == nil {
		t.Fatal("expected an undo record")
	}
	if !tt.HasText("Looks good.") {
		t.Fatalf("appended comment not rendered; texts=%v", tt.Texts())
	}
}

func TestCommentComposerKeepsResolvedTicketResolved(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "sample-project")
	writeFile(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	ticketPath := filepath.Join(proj, ".scratch", "alpha", "issues", "01-done.md")
	original := "# 01: Done\n\nStatus: resolved\n\n- [x] Ship\n"
	writeFile(t, ticketPath, original)

	app := New(Options{ConfigPath: filepath.Join(dir, "config.json"), InitialPath: proj})
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()

	if err := tt.Click("写评论"); err != nil {
		t.Fatalf("open comment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("该 Ticket 已关闭；评论不会改变它的状态。") {
		t.Fatalf("resolved note missing; texts=%v", tt.Texts())
	}

	tt.Type("- [ ] Follow-up")
	if err := tt.Click("提交"); err != nil {
		t.Fatalf("submit comment: %v", err)
	}
	tt.Frame()

	got, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "## Comments") {
		t.Fatalf("comment not appended:\n%s", got)
	}
	tk := model.ParseTicket(ticketPath, string(got), model.ParseTriageLabels(""))
	if tk.CanonicalStatus != "resolved" || tk.ChecklistDone != 1 || tk.ChecklistTotal != 1 {
		t.Fatalf("comment changed the resolved Ticket: status=%q checklist=%d/%d", tk.CanonicalStatus, tk.ChecklistDone, tk.ChecklistTotal)
	}
	eff := app.ActiveEffort()
	if eff == nil || eff.Stats.Resolved != 1 || eff.Stats.Frontier != 0 {
		t.Fatalf("comment changed the Effort stats: %+v", eff)
	}
}

func TestCommentComposerShowsConflict(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "sample-project")
	writeFile(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	ticketPath := filepath.Join(proj, ".scratch", "alpha", "issues", "01-build.md")
	original := "# 01: Build\n\nStatus: ready-for-agent\n"
	writeFile(t, ticketPath, original)

	app := New(Options{ConfigPath: filepath.Join(dir, "config.json"), InitialPath: proj})
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()

	if err := tt.Click("写评论"); err != nil {
		t.Fatalf("open comment: %v", err)
	}
	tt.Frame()

	edited := original + "\nExternal edit.\n"
	if err := os.WriteFile(ticketPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	tt.Type("Mine.")
	if err := tt.Click("提交"); err != nil {
		t.Fatalf("submit comment: %v", err)
	}
	tt.Frame()

	if !app.CommentOpen {
		t.Fatal("modal closed on conflict")
	}
	if !strings.Contains(app.CommentError, "外部修改") {
		t.Fatalf("conflict error = %q", app.CommentError)
	}
	if !tt.HasText("文件已在外部修改，请刷新后重试。") {
		t.Fatalf("conflict message not rendered; texts=%v", tt.Texts())
	}
	got, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != edited {
		t.Fatalf("conflict changed the file:\n%q", got)
	}
}

func TestCommentUndoRestoresTicket(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "sample-project")
	writeFile(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: Local Markdown\n")
	ticketPath := filepath.Join(proj, ".scratch", "alpha", "issues", "01-build.md")
	original := "# 01: Build\n\nStatus: ready-for-agent\n"
	writeFile(t, ticketPath, original)

	app := New(Options{ConfigPath: filepath.Join(dir, "config.json"), InitialPath: proj})
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()

	if err := tt.Click("写评论"); err != nil {
		t.Fatalf("open comment: %v", err)
	}
	tt.Frame()
	tt.Type("Looks good.")
	if err := tt.Click("提交"); err != nil {
		t.Fatalf("submit comment: %v", err)
	}
	tt.Frame()
	if app.LastComment == nil {
		t.Fatal("expected an undo record")
	}

	if err := tt.Click("撤销评论"); err != nil {
		t.Fatalf("undo comment: %v", err)
	}
	tt.Frame()
	got, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("undo did not restore the Ticket:\n%q", got)
	}
	if app.LastComment != nil {
		t.Fatal("undo record survived the undo")
	}
}

func TestCommentActionHiddenForRemoteTracker(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "remote-project")
	writeFile(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: GitHub\n\nIssues live on GitHub.\n")
	writeFile(t, filepath.Join(proj, ".scratch", "alpha", "issues", "01-build.md"), "# 01: Build\n\nStatus: ready-for-agent\n")

	app := New(Options{ConfigPath: filepath.Join(dir, "config.json"), InitialPath: proj})
	if app.CanComment() {
		t.Fatal("remote tracker should be read-only")
	}
	if app.ActiveTicket() == nil {
		t.Fatal("expected the Ticket detail to be shown")
	}
	tt := ui.NewTester(app.View, 1240, 800)
	tt.Frame()
	if err := tt.Click("写评论"); err == nil {
		t.Fatal("remote tracker exposed the comment action")
	}
}

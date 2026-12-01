package uiapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func reviewPartialClone(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	base := t.TempDir()
	origin := filepath.Join(base, "origin")
	runGitTest(t, base, "init", origin)
	runGitTest(t, origin, "config", "user.name", "Review")
	runGitTest(t, origin, "config", "user.email", "review@example.invalid")
	runGitTest(t, origin, "config", "uploadpack.allowFilter", "true")
	writeFile(t, filepath.Join(origin, "document.md"), "# A document in a partial clone\n")
	runGitTest(t, origin, "add", "document.md")
	runGitTest(t, origin, "commit", "-m", "initial")
	clone := filepath.Join(base, "partial")
	runGitTest(t, base, "clone", "--filter=blob:none", "--no-checkout", "file://"+origin, clone)
	return clone
}

func TestReviewUnavailableGitPreviewMessage(t *testing.T) {
	const unavailable = "内容未保存在本地"

	t.Run("status file diff", func(t *testing.T) {
		clone := reviewPartialClone(t)
		app := New(Options{InitialPath: clone})
		app.SetTab(TabGit)
		app.SetGitSubView(GitViewStatus)
		tt := ui.NewTester(app.View, 1240, 800)
		tt.Frame()
		if app.ActiveChange() == nil {
			t.Fatal("partial clone fixture has no working-tree change to preview")
		}
		if !tt.HasText(unavailable) {
			t.Fatalf("missing local content rendered without an unavailable message")
		}
		if tt.HasText("无文本差异") {
			t.Fatal("missing local content rendered as no textual difference")
		}
	})

	t.Run("commit file diff", func(t *testing.T) {
		clone := reviewPartialClone(t)
		app := New(Options{InitialPath: clone})
		app.SetTab(TabGit)
		app.SetGitSubView(GitViewLogs)
		tt := ui.NewTester(app.View, 1240, 800)
		tt.Frame()
		if app.SelectedCommitHash == "" {
			t.Fatal("partial clone fixture did not select a commit")
		}
		if !tt.HasText(unavailable) {
			t.Fatalf("missing local commit content rendered without an unavailable message")
		}
		if tt.HasText("选择提交查看详情") {
			t.Fatal("selected commit rendered as if nothing were selected")
		}
	})

	t.Run("complete repository", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git binary not found")
		}
		root := filepath.Join(t.TempDir(), "complete")
		runGitTest(t, filepath.Dir(root), "init", root)
		runGitTest(t, root, "config", "user.name", "Review")
		runGitTest(t, root, "config", "user.email", "review@example.invalid")
		writeFile(t, filepath.Join(root, "document.md"), "# Local document\n")
		runGitTest(t, root, "add", "document.md")
		runGitTest(t, root, "commit", "-m", "initial")
		writeFile(t, filepath.Join(root, "document.md"), "# Local document\n\nEdited outside the app.\n")

		app := New(Options{InitialPath: root})
		app.SetTab(TabGit)
		app.SetGitSubView(GitViewStatus)
		tt := ui.NewTester(app.View, 1240, 800)
		tt.Frame()
		change := app.ActiveChange()
		if change == nil {
			t.Fatal("complete repository fixture has no working-tree change")
		}
		diff := app.ActiveFileDiff(*change)
		if diff.unavailable || !strings.Contains(diff.content, "Edited outside the app.") {
			t.Fatalf("complete repository lost its file diff: unavailable=%v content=%q", diff.unavailable, diff.content)
		}
		if tt.HasText(unavailable) {
			t.Fatal("complete repository reported unavailable content")
		}
	})
}

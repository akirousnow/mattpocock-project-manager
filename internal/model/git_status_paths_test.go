package model

import (
	"path/filepath"
	"strings"
	"testing"
)

func reviewInitGit(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustRunGit(t, root, "init")
	mustRunGit(t, root, "config", "user.name", "Review")
	mustRunGit(t, root, "config", "user.email", "review@example.invalid")
	return root
}

func TestReviewGitStatusPreservesLiteralFilePaths(t *testing.T) {
	for _, name := range []string{"设计.md", "before -> after.md"} {
		t.Run(name, func(t *testing.T) {
			root := reviewInitGit(t)
			mustRunGit(t, root, "config", "core.quotePath", "true")
			mustWrite(t, filepath.Join(root, name), "# Actual file contents\n")
			repo := LoadGitRepo(root)
			if len(repo.Worktrees) != 1 || len(repo.Worktrees[0].Changes) != 1 {
				t.Fatalf("unexpected status: %+v", repo)
			}
			change := repo.Worktrees[0].Changes[0]
			preview, _, _ := LoadGitFileDiff(root, change)
			if change.Path != name || !strings.Contains(preview, "Actual file contents") {
				t.Fatalf("file name corrupted: wanted=%q actual=%q preview=%q", name, change.Path, preview)
			}
		})
	}
}

func TestGitStatusRenameShowsNewPathAndDiff(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "pure rename", content: "# Original\n"},
		{name: "rename with edit", content: "# Original\n\nChanged while renaming.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := reviewInitGit(t)
			mustWrite(t, filepath.Join(root, "old name.md"), "# Original\n")
			mustRunGit(t, root, "add", "old name.md")
			mustRunGit(t, root, "commit", "-m", "add old name")
			mustRunGit(t, root, "mv", "old name.md", "new name.md")
			mustWrite(t, filepath.Join(root, "new name.md"), tc.content)

			repo := LoadGitRepo(root)
			if len(repo.Worktrees) != 1 || len(repo.Worktrees[0].Changes) != 1 {
				t.Fatalf("unexpected status: %+v", repo.Worktrees)
			}
			change := repo.Worktrees[0].Changes[0]
			if change.Path != "new name.md" || change.OldPath != "old name.md" || change.Kind != "renamed" {
				t.Fatalf("rename record lost paths: %+v", change)
			}
			diffText, lang, _ := LoadGitFileDiff(root, change)
			if lang != "diff" || !strings.Contains(diffText, "rename to new name.md") {
				t.Fatalf("rename diff not loaded: lang=%q diff=%q", lang, diffText)
			}
			if tc.content != "# Original\n" && !strings.Contains(diffText, "+Changed while renaming.") {
				t.Fatalf("rename diff hides content change: %q", diffText)
			}
		})
	}
}

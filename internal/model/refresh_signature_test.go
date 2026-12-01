package model

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func signatureGitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustRunGit(t, root, "init")
	mustRunGit(t, root, "config", "user.name", "Review")
	mustRunGit(t, root, "config", "user.email", "review@example.invalid")
	return root
}

func TestUnstagedEditChangesSignature(t *testing.T) {
	root := signatureGitRepo(t)
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n")
	mustRunGit(t, root, "add", "app.go")
	mustRunGit(t, root, "commit", "-m", "initial")
	before := DirSignature(root)
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n\nfunc main() {}\n")
	after := DirSignature(root)
	if before == after {
		t.Fatalf("unstaged edit is invisible to refresh signature; actual dirty files=%d", LoadGitRepo(root).Worktrees[0].DirtyCount)
	}
}

func TestNestedBranchUpdateChangesSignature(t *testing.T) {
	root := signatureGitRepo(t)
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n")
	mustRunGit(t, root, "add", "app.go")
	mustRunGit(t, root, "commit", "-m", "first")
	mustRunGit(t, root, "branch", "feature/team/foo")
	first, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	mustRunGit(t, root, "commit", "--allow-empty", "-m", "second")
	before := DirSignature(root)
	second, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	mustRunGit(t, root, "update-ref", "refs/heads/feature/team/foo", strings.TrimSpace(string(second)), strings.TrimSpace(string(first)))
	if before == DirSignature(root) {
		t.Fatal("updating existing feature/team/foo ref is invisible to refresh signature")
	}
}

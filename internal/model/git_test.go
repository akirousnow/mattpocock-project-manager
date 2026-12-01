package model

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitRepoWorktreesLogsAndDiffs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found")
	}

	base := t.TempDir()
	mainRepo := filepath.Join(base, "repo")
	wtDir := filepath.Join(base, "repo-wt")

	mustRunGit(t, base, "init", mainRepo)
	mustRunGit(t, mainRepo, "config", "user.name", "Tester")
	mustRunGit(t, mainRepo, "config", "user.email", "tester@example.com")

	mustWrite(t, filepath.Join(mainRepo, "README.md"), "# Hello\n")
	mustRunGit(t, mainRepo, "add", "README.md")
	mustRunGit(t, mainRepo, "commit", "-m", "feat: initial commit")

	mustWrite(t, filepath.Join(mainRepo, "README.md"), "# Hello\n\nSecond line.\n")
	mustRunGit(t, mainRepo, "add", "README.md")
	mustRunGit(t, mainRepo, "commit", "-m", "docs: add second line\n\nDetailed commit body.")

	// Create a linked worktree on a new branch with dirty + untracked files.
	mustRunGit(t, mainRepo, "worktree", "add", "-b", "feat/ticket-01", wtDir)
	mustWrite(t, filepath.Join(wtDir, "README.md"), "# Hello\n\nModified in worktree.\n")
	mustWrite(t, filepath.Join(wtDir, "notes.txt"), "untracked note\n")

	// Verify fast summary on LoadProject.
	proj := LoadProject(mainRepo)
	if !proj.IsGit || proj.WorktreeCount != 2 {
		t.Fatalf("expected IsGit=true WorktreeCount=2, got isGit=%v wt=%d branch=%q", proj.IsGit, proj.WorktreeCount, proj.GitBranch)
	}

	// Verify full LoadGitRepo.
	repo := LoadGitRepo(mainRepo)
	if !repo.IsGit || len(repo.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees, got %+v", repo.Worktrees)
	}
	if !repo.Worktrees[0].IsMain || repo.Worktrees[0].DirtyCount != 0 {
		t.Fatalf("expected clean main worktree, got %+v", repo.Worktrees[0])
	}
	linked := repo.Worktrees[1]
	if linked.Branch != "feat/ticket-01" || linked.DirtyCount != 2 || linked.UntrackedCount != 1 {
		t.Fatalf("unexpected linked worktree: %+v", linked)
	}
	if len(repo.Branches) < 2 {
		t.Fatalf("expected >=2 branches, got %+v", repo.Branches)
	}

	// Verify LoadGitLog & LoadGitCommitDetail.
	commits := LoadGitLog(mainRepo, "", 20)
	if len(commits) != 2 {
		t.Fatalf("expected 2 commits, got %d", len(commits))
	}
	if commits[0].Subject != "docs: add second line" {
		t.Fatalf("unexpected latest commit: %+v", commits[0])
	}

	detail, err := LoadGitCommitDetail(mainRepo, commits[0].Hash)
	if err != nil {
		t.Fatalf("LoadGitCommitDetail: %v", err)
	}
	if !strings.Contains(detail.Body, "Detailed commit body.") || len(detail.Files) != 1 || detail.Files[0].Path != "README.md" {
		t.Fatalf("unexpected commit detail: %+v", detail)
	}
	fileDiff, _ := LoadGitCommitFileDiff(mainRepo, commits[0].Hash, detail.Files[0])
	if !strings.Contains(fileDiff, "+Second line.") {
		t.Fatalf("expected per-file unified diff content, got %q", fileDiff)
	}

	// Verify LoadGitFileDiff on modified and untracked files in linked worktree.
	var modFile, untrackedFile GitFileStatus
	for _, ch := range linked.Changes {
		if ch.Kind == "untracked" {
			untrackedFile = ch
		} else {
			modFile = ch
		}
	}
	diffText, lang, _ := LoadGitFileDiff(linked.Path, modFile)
	if lang != "diff" || !strings.Contains(diffText, "Modified in worktree.") {
		t.Fatalf("unexpected modified file diff: lang=%q text=%q", lang, diffText)
	}
	preview, previewLang, _ := LoadGitFileDiff(linked.Path, untrackedFile)
	if previewLang != "txt" || !strings.Contains(preview, "untracked note") {
		t.Fatalf("unexpected untracked preview: lang=%q text=%q", previewLang, preview)
	}
}

func TestLoadRealMyGoAppGitReadOnly(t *testing.T) {
	demoPath := "/home/yee/work/self/mygo-app"
	if _, err := os.Stat(demoPath); err != nil {
		t.Skip("demo repo /home/yee/work/self/mygo-app not present")
	}

	repo := LoadGitRepo(demoPath)
	if !repo.IsGit || len(repo.Worktrees) < 1 || len(repo.Branches) < 1 {
		t.Fatalf("unexpected mygo-app git repo: %+v", repo)
	}
	commits := LoadGitLog(repo.Worktrees[0].Path, "", 20)
	if len(commits) == 0 {
		t.Fatal("expected non-empty commit log in mygo-app")
	}
	detail, err := LoadGitCommitDetail(repo.Worktrees[0].Path, commits[0].Hash)
	if err != nil || detail.Hash == "" {
		t.Fatalf("LoadGitCommitDetail on mygo-app failed: %v", err)
	}
}

func mustRunGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

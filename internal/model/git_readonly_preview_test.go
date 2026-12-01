package model

import (
	"os"
	"os/exec"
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

func TestReviewPartialClonePreviewDoesNotWriteGitObjects(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	origin := reviewInitGit(t)
	mustRunGit(t, origin, "config", "uploadpack.allowFilter", "true")
	mustWrite(t, filepath.Join(origin, "document.md"), "# A document in a partial clone\n")
	mustRunGit(t, origin, "add", "document.md")
	mustRunGit(t, origin, "commit", "-m", "initial")
	hashOut, err := exec.Command("git", "-C", origin, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	clone := filepath.Join(base, "partial")
	mustRunGit(t, base, "clone", "--filter=blob:none", "--no-checkout", "file://"+origin, clone)
	before, err := os.ReadDir(filepath.Join(clone, ".git/objects/pack"))
	if err != nil {
		t.Fatal(err)
	}
	patch, _ := LoadGitCommitFileDiff(clone, strings.TrimSpace(string(hashOut)), GitCommitFileStat{Path: "document.md"})
	after, err := os.ReadDir(filepath.Join(clone, ".git/objects/pack"))
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("read-only preview downloaded and wrote objects: pack directory files before=%d after=%d patch=%q", len(before), len(after), patch)
	}
}

func reviewGitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func reviewPartialClone(t *testing.T, origin string) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "partial")
	mustRunGit(t, filepath.Dir(clone), "clone", "--filter=blob:none", "--no-checkout", "file://"+origin, clone)
	return clone
}

func TestReviewGitPreviewReportsUnavailableContent(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	origin := reviewInitGit(t)
	mustRunGit(t, origin, "config", "uploadpack.allowFilter", "true")
	mustWrite(t, filepath.Join(origin, "document.md"), "# Local document\n")
	mustRunGit(t, origin, "add", "document.md")
	mustRunGit(t, origin, "commit", "-m", "initial")
	hash := reviewGitOut(t, origin, "rev-parse", "HEAD")

	t.Run("partial clone", func(t *testing.T) {
		clone := reviewPartialClone(t, origin)

		patch, meta := LoadGitCommitFileDiff(clone, hash, GitCommitFileStat{Path: "document.md"})
		if !meta.Unavailable || patch != "" {
			t.Fatalf("missing blob should report unavailable commit diff: unavailable=%v patch=%q", meta.Unavailable, patch)
		}

		deleted := GitFileStatus{Code: "D ", Path: "document.md", Kind: "deleted", Staged: true}
		preview, _, fileMeta := LoadGitFileDiff(clone, deleted)
		if !fileMeta.Unavailable || preview != "" {
			t.Fatalf("missing blob should report unavailable file diff: unavailable=%v preview=%q", fileMeta.Unavailable, preview)
		}
	})

	t.Run("complete repository", func(t *testing.T) {
		patch, meta := LoadGitCommitFileDiff(origin, hash, GitCommitFileStat{Path: "document.md"})
		if meta.Unavailable || !strings.Contains(patch, "+# Local document") {
			t.Fatalf("complete repository lost its commit diff: unavailable=%v patch=%q", meta.Unavailable, patch)
		}

		mustWrite(t, filepath.Join(origin, "document.md"), "# Local document\n\nEdited outside the app.\n")
		preview, lang, fileMeta := LoadGitFileDiff(origin, GitFileStatus{Code: " M", Path: "document.md", Kind: "modified"})
		if fileMeta.Unavailable || lang != "diff" || !strings.Contains(preview, "Edited outside the app.") {
			t.Fatalf("complete repository lost its file diff: unavailable=%v lang=%q preview=%q", fileMeta.Unavailable, lang, preview)
		}
	})
}

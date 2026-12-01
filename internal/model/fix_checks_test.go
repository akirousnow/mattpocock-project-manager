package model

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFixImplementationTriageLabel(t *testing.T) {
	labels := ParseTriageLabels("| Label in mattpocock/skills | Label in our tracker | Meaning |\n| --- | --- | --- |\n| ready-for-human | claimed | Requires human |\n")
	got := ParseTicket("01-build.md", "# Build\n\nStatus: claimed\n", labels)
	if got.CanonicalStatus != "ready-for-human" {
		t.Fatalf("implementation ticket lost custom triage mapping: canonical=%q", got.CanonicalStatus)
	}
}

func TestFixSecondEditChangesSignature(t *testing.T) {
	root := reviewInitGit(t)
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n")
	mustRunGit(t, root, "add", "app.go")
	mustRunGit(t, root, "commit", "-m", "initial")
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n\n// first\n")
	before := DirSignature(root)
	time.Sleep(10 * time.Millisecond)
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n\n// second edit with more text\n")
	after := DirSignature(root)
	if before == after {
		t.Fatal("second edit to an already-dirty file is invisible to the refresh signature")
	}
}

func TestFixLiteralPathspec(t *testing.T) {
	root := reviewInitGit(t)
	mustWrite(t, filepath.Join(root, "*.md"), "literal star\n")
	mustWrite(t, filepath.Join(root, "README.md"), "readme\n")
	mustRunGit(t, root, "add", ".")
	mustRunGit(t, root, "commit", "-m", "initial")
	mustWrite(t, filepath.Join(root, "*.md"), "literal star changed\n")
	mustWrite(t, filepath.Join(root, "README.md"), "readme changed\n")
	repo := LoadGitRepo(root)
	var target GitFileStatus
	for _, ch := range repo.Worktrees[0].Changes {
		if ch.Path == "*.md" {
			target = ch
		}
	}
	if target.Path == "" {
		t.Fatalf("literal file missing from status: %+v", repo.Worktrees[0].Changes)
	}
	diff, _, _ := LoadGitFileDiff(root, target)
	if strings.Contains(diff, "README.md") {
		t.Fatalf("literal path matched another file: %s", diff)
	}
	if !strings.Contains(diff, "literal star changed") {
		t.Fatalf("literal file diff missing: %s", diff)
	}
}

func TestFixShortcutReference(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "GLOSSARY-MAP.md"), "# Map\n\n- [Ordering]\n\n[Ordering]: ./src/ordering/GLOSSARY.md\n")
	mustWrite(t, filepath.Join(root, "src/ordering/GLOSSARY.md"), "# Ordering\n")
	p := LoadProject(root)
	if len(p.Glossaries) != 2 {
		t.Fatalf("shortcut reference context not loaded: %d glossaries", len(p.Glossaries))
	}
}

func TestFixIncompleteStatusPatchReportsUnavailable(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	origin := reviewInitGit(t)
	mustRunGit(t, origin, "config", "uploadpack.allowFilter", "true")
	mustWrite(t, filepath.Join(origin, "document.md"), "# Head version\n")
	mustRunGit(t, origin, "add", "document.md")
	mustRunGit(t, origin, "commit", "-m", "initial")

	clone := filepath.Join(t.TempDir(), "partial")
	mustRunGit(t, filepath.Dir(clone), "clone", "--filter=blob:none", "--no-checkout", "file://"+origin, clone)

	// The worktree and index copies are stored locally; HEAD's blob never arrived.
	mustWrite(t, filepath.Join(clone, "document.md"), "# Head version\n\nStaged locally.\n")
	mustRunGit(t, clone, "add", "document.md")
	mustWrite(t, filepath.Join(clone, "document.md"), "# Head version\n\nStaged locally.\n\nEdited again.\n")

	change := GitFileStatus{Code: "MM", Path: "document.md", Kind: "modified"}
	patch, _, meta := LoadGitFileDiff(clone, change)
	if !meta.Unavailable {
		t.Fatalf("partial fallback patch reported as complete: unavailable=%v patch=%q", meta.Unavailable, patch)
	}
	if !strings.Contains(patch, "Edited again.") {
		t.Fatalf("fixture did not produce the fallback patch: %q", patch)
	}
}

func TestFixBlockerNumbersShareOneConversion(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want []int
	}{
		{"bare numbers", "01, #02", []int{1, 2}},
		{"markdown links", "[01 Research](01-research.md)、[02 Build](02-build.md)", []int{1, 2}},
		{"titled references", "01: Add OAuth 2.0, 03: Login", []int{1, 3}},
		{"repeated reference", "02, #02, [02 Build](02-build.md)", []int{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseBlockerNumbers(tc.line); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseBlockerNumbers(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}

func TestFixPollingDirtyCheckIsBounded(t *testing.T) {
	root := reviewInitGit(t)
	mustWrite(t, filepath.Join(root, "app.go"), "package main\n")
	mustRunGit(t, root, "add", "app.go")
	mustRunGit(t, root, "commit", "-m", "initial")

	// A repository whose Git stalls must not stall the poll for the interactive
	// five-second timeout.
	fakeBin := t.TempDir()
	script := "#!/bin/sh\nwhile :; do :; done\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	sig := DirSignature(root)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("polling waited %v for a stalled Git dirty check", elapsed)
	}
	if sig == "" {
		t.Fatal("stalled Git produced no signature")
	}
}

package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCommentFixture(t *testing.T, root, rel, content string) string {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAppendTicketCommentCreatesCommentsSection(t *testing.T) {
	root := t.TempDir()
	original := "# 01: Build\n\nStatus: ready-for-agent\n\n- [ ] Ship\n"
	path := writeCommentFixture(t, root, filepath.Join(".scratch", "alpha", "issues", "01-build.md"), original)

	append, err := AppendTicketComment(root, path, "Looks good.", original)
	if err != nil {
		t.Fatalf("append: %v", err)
	}

	want := original + "\n## Comments\n\nLooks good.\n"
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("file:\n%q\nwant:\n%q", got, want)
	}
	if append.Before != original || append.After != want {
		t.Fatalf("append result: %+v", append)
	}

	tk := ParseTicket(path, string(got), ParseTriageLabels(""))
	if tk.CanonicalStatus != "ready-for-agent" || tk.ChecklistDone != 0 || tk.ChecklistTotal != 1 {
		t.Fatalf("comment changed ticket metadata: status=%q checklist=%d/%d", tk.CanonicalStatus, tk.ChecklistDone, tk.ChecklistTotal)
	}
}

func TestAppendTicketCommentKeepsExistingCommentsAndCRLF(t *testing.T) {
	root := t.TempDir()
	original := "# 01: Build\r\n\r\nStatus: ready-for-agent\r\n\r\n## Comments\r\n\r\nFirst note.\r\n"
	path := writeCommentFixture(t, root, filepath.Join(".scratch", "alpha", "issues", "01-build.md"), original)

	append, err := AppendTicketComment(root, path, "Second note.\nLine two.", original)
	if err != nil {
		t.Fatalf("append: %v", err)
	}

	want := original + "\r\nSecond note.\r\nLine two.\r\n"
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("file:\n%q\nwant:\n%q", got, want)
	}
	if append.After != want {
		t.Fatalf("append result: %+v", append)
	}
	if strings.Count(string(got), "## Comments") != 1 {
		t.Fatalf("append duplicated the comments heading:\n%s", got)
	}
}

func TestAppendTicketCommentRefusesExternalEdit(t *testing.T) {
	root := t.TempDir()
	original := "# 01: Build\n\nStatus: ready-for-agent\n"
	path := writeCommentFixture(t, root, filepath.Join(".scratch", "alpha", "issues", "01-build.md"), original)
	edited := original + "\nExternal edit.\n"
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := AppendTicketComment(root, path, "Mine.", original)
	if !errors.Is(err, ErrCommentConflict) {
		t.Fatalf("err = %v, want ErrCommentConflict", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != edited {
		t.Fatalf("conflict changed the file:\n%q", got)
	}
}

func TestUndoCommentAppendRestoresExactBytes(t *testing.T) {
	root := t.TempDir()
	original := "# 01: Build\n\nStatus: ready-for-agent\n"
	path := writeCommentFixture(t, root, filepath.Join(".scratch", "alpha", "issues", "01-build.md"), original)

	append, err := AppendTicketComment(root, path, "Looks good.", original)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if err := UndoCommentAppend(root, append); err != nil {
		t.Fatalf("undo: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("undo did not restore the original:\n%q", got)
	}
}

func TestUndoCommentAppendRefusesExternalEdit(t *testing.T) {
	root := t.TempDir()
	original := "# 01: Build\n\nStatus: ready-for-agent\n"
	path := writeCommentFixture(t, root, filepath.Join(".scratch", "alpha", "issues", "01-build.md"), original)

	append, err := AppendTicketComment(root, path, "Looks good.", original)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	edited := append.After + "\nExternal edit.\n"
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	err = UndoCommentAppend(root, append)
	if !errors.Is(err, ErrCommentConflict) {
		t.Fatalf("err = %v, want ErrCommentConflict", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != edited {
		t.Fatalf("undo conflict changed the file:\n%q", got)
	}
}

func TestAppendTicketCommentRejectsPathOutsideProject(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	path := writeCommentFixture(t, outside, "ticket.md", "# Ticket\n")

	_, err := AppendTicketComment(root, path, "Nope.", "# Ticket\n")
	if !errors.Is(err, ErrCommentPath) {
		t.Fatalf("err = %v, want ErrCommentPath", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# Ticket\n" {
		t.Fatalf("outside path was written:\n%q", got)
	}
}

func TestAppendTicketCommentRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := writeCommentFixture(t, root, "real.md", "# Ticket\n")
	link := filepath.Join(root, "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	_, err := AppendTicketComment(root, link, "Nope.", "# Ticket\n")
	if !errors.Is(err, ErrCommentPath) {
		t.Fatalf("err = %v, want ErrCommentPath", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# Ticket\n" {
		t.Fatalf("symlink target was written:\n%q", got)
	}
}

func TestAppendTicketCommentPreservesMode(t *testing.T) {
	root := t.TempDir()
	original := "# Ticket\n"
	path := writeCommentFixture(t, root, "ticket.md", original)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := AppendTicketComment(root, path, "Note.", original); err != nil {
		t.Fatalf("append: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
}

func TestAppendTicketCommentRefusesReadOnlyFile(t *testing.T) {
	root := t.TempDir()
	original := "# Ticket\n"
	path := writeCommentFixture(t, root, "ticket.md", original)
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	_, err := AppendTicketComment(root, path, "Note.", original)
	if err == nil {
		t.Fatal("expected a read-only Ticket to be refused")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("read-only Ticket was written:\n%q", got)
	}
}

func TestAppendTicketCommentDoesNotChangeDerivedState(t *testing.T) {
	for _, status := range []string{"resolved", "wontfix"} {
		t.Run(status, func(t *testing.T) {
			root := t.TempDir()
			original := "# 01: Done\n\nStatus: " + status + "\n\n- [x] Ship\n"
			path := writeCommentFixture(t, root, filepath.Join(".scratch", "alpha", "issues", "01-done.md"), original)

			before := ParseTicket(path, original, ParseTriageLabels(""))
			beforeEffort := Effort{Tickets: []Ticket{before}}
			ResolveEffortGraph(&beforeEffort)

			append, err := AppendTicketComment(root, path, "- [ ] Follow-up\n\nMore detail.", original)
			if err != nil {
				t.Fatalf("append: %v", err)
			}

			after := ParseTicket(path, append.After, ParseTriageLabels(""))
			afterEffort := Effort{Tickets: []Ticket{after}}
			ResolveEffortGraph(&afterEffort)

			if after.CanonicalStatus != status || after.Derived != before.Derived {
				t.Fatalf("comment changed state: status=%q derived=%s want=%s", after.CanonicalStatus, after.Derived, before.Derived)
			}
			if after.ChecklistDone != 1 || after.ChecklistTotal != 1 {
				t.Fatalf("comment checkbox changed acceptance progress: %d/%d", after.ChecklistDone, after.ChecklistTotal)
			}
			if afterEffort.Stats.Resolved != 1 || afterEffort.Stats.Frontier != 0 {
				t.Fatalf("comment changed effort stats: %+v", afterEffort.Stats)
			}
		})
	}
}

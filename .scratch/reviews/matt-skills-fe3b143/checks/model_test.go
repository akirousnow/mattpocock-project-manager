package model

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReviewBlockerTitleDoesNotCreateExtraEdges(t *testing.T) {
	labels := ParseTriageLabels("")
	first := ParseTicket("01-oauth.md", "# 01: Add OAuth 2.0\n\nStatus: resolved\n", labels)
	third := ParseTicket("03-login.md", "# 03: Login\n\n**What to build:** Sign in\n\n**Blocked by:** 01: Add OAuth 2.0\n\n**Status:** ready-for-agent\n", labels)
	e := Effort{Tickets: []Ticket{first, third}}
	ResolveEffortGraph(&e)
	got, _ := e.TicketByNumber(3)
	if !reflect.DeepEqual(got.BlockerNums, []int{1}) || got.Derived != StateFrontier {
		t.Fatalf("one resolved prerequisite should unblock ticket 3: blockers=%v derived=%s dangling=%v", got.BlockerNums, got.Derived, got.HasDanglingBlocker)
	}
}

func TestReviewUnderscoreBoldMetadata(t *testing.T) {
	got := ParseTicket("01-done.md", "# Done\n\n__Status:__ resolved\n", ParseTriageLabels(""))
	if got.CanonicalStatus != "resolved" {
		t.Fatalf("valid Markdown bold Status was not parsed: raw=%q canonical=%q", got.RawStatus, got.CanonicalStatus)
	}
}

func TestReviewWayfinderStatusSurvivesCustomTriageLabels(t *testing.T) {
	labels := ParseTriageLabels("| Label in mattpocock/skills | Label in our tracker | Meaning |\n| --- | --- | --- |\n| wontfix | resolved | Will not be actioned |\n")
	one := ParseTicket("01-research.md", "# Research\n\nType: research\nStatus: resolved\n", labels)
	two := ParseTicket("02-build.md", "# Build\n\nBlocked by: 01\n", labels)
	e := Effort{Tickets: []Ticket{one, two}}
	ResolveEffortGraph(&e)
	if e.Tickets[0].CanonicalStatus != "resolved" || e.Tickets[1].Derived != StateFrontier {
		t.Fatalf("triage label overwrote wayfinder lifecycle: firstCanonical=%q firstDerived=%q secondDerived=%q", e.Tickets[0].CanonicalStatus, e.Tickets[0].Derived, e.Tickets[1].Derived)
	}
}

func TestReviewReferenceStyleGlossaryMap(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "GLOSSARY-MAP.md"), "# Glossary Map\n\n## Contexts\n\n- [Ordering][ordering]: receives customer orders\n\n[ordering]: ./src/ordering/GLOSSARY.md\n")
	mustWrite(t, filepath.Join(root, "src/ordering/GLOSSARY.md"), "# Ordering\n\n## Language\n\n**Order**: A customer order.\n")
	mustWrite(t, filepath.Join(root, "src/ordering/docs/adr/0001-order.md"), "# Order choice\n")
	p := LoadProject(root)
	if len(p.Glossaries) != 2 || len(p.ADRs) != 1 {
		t.Fatalf("reference link hides context glossary and ADR: glossaries=%d ADRs=%d", len(p.Glossaries), len(p.ADRs))
	}
}

func TestReviewCommentsAreNotAcceptanceCriteria(t *testing.T) {
	got := ParseTicket("01-build.md", "# Build\n\nStatus: ready-for-agent\n\n- [x] Acceptance criterion\n\n## Comments\n\n- [ ] Reply to review\n", ParseTriageLabels(""))
	if got.ChecklistDone != 1 || got.ChecklistTotal != 1 {
		t.Fatalf("comment todo changed acceptance progress: %d/%d", got.ChecklistDone, got.ChecklistTotal)
	}
}

func reviewHarnessInitGit(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustRunGit(t, root, "init")
	mustRunGit(t, root, "config", "user.name", "Review")
	mustRunGit(t, root, "config", "user.email", "review@example.invalid")
	return root
}

func TestReviewUnstagedEditChangesSignature(t *testing.T) {
	root := reviewHarnessInitGit(t)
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

func TestReviewNestedBranchUpdateChangesSignature(t *testing.T) {
	root := reviewHarnessInitGit(t)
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

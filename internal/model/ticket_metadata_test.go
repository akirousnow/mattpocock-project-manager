package model

import (
	"reflect"
	"testing"
)

func TestBlockerReferenceWithTitleCreatesOneEdge(t *testing.T) {
	labels := ParseTriageLabels("")
	first := ParseTicket("01-oauth.md", "# 01: Add OAuth 2.0\n\nStatus: resolved\n", labels)
	third := ParseTicket("03-login.md", "# 03: Login\n\n**What to build:** Sign in\n\n**Blocked by:** 01: Add OAuth 2.0\n\n**Status:** ready-for-agent\n", labels)
	e := Effort{Tickets: []Ticket{first, third}}
	ResolveEffortGraph(&e)
	got, _ := e.TicketByNumber(3)
	if !reflect.DeepEqual(got.BlockerNums, []int{1}) || got.Derived != StateFrontier {
		t.Fatalf("one resolved prerequisite should unblock ticket 3: blockers=%v derived=%s dangling=%v", got.BlockerNums, got.Derived, got.HasDanglingBlocker)
	}
	if e.Stats.Frontier != 1 || e.Stats.Blocked != 0 {
		t.Fatalf("filter counts should show one frontier ticket: %+v", e.Stats)
	}
}

func TestUnderscoreBoldMetadata(t *testing.T) {
	got := ParseTicket("01-done.md", "# Done\n\n__Status:__ resolved\n", ParseTriageLabels(""))
	if got.CanonicalStatus != "resolved" {
		t.Fatalf("valid Markdown bold Status was not parsed: raw=%q canonical=%q", got.RawStatus, got.CanonicalStatus)
	}
	e := Effort{Tickets: []Ticket{got}}
	ResolveEffortGraph(&e)
	if e.Tickets[0].Derived != StateResolved || e.Stats.Resolved != 1 {
		t.Fatalf("underscore bold ticket should be Resolved: derived=%s stats=%+v", e.Tickets[0].Derived, e.Stats)
	}
}

func TestWayfinderStatusSurvivesCustomTriageLabels(t *testing.T) {
	labels := ParseTriageLabels("| Label in mattpocock/skills | Label in our tracker | Meaning |\n| --- | --- | --- |\n| wontfix | resolved | Will not be actioned |\n")
	one := ParseTicket("01-research.md", "# Research\n\nType: research\nStatus: resolved\n", labels)
	two := ParseTicket("02-build.md", "# Build\n\nBlocked by: 01\n", labels)
	e := Effort{Tickets: []Ticket{one, two}}
	ResolveEffortGraph(&e)
	if e.Tickets[0].CanonicalStatus != "resolved" || e.Tickets[1].Derived != StateFrontier {
		t.Fatalf("triage label overwrote wayfinder lifecycle: firstCanonical=%q firstDerived=%q secondDerived=%q", e.Tickets[0].CanonicalStatus, e.Tickets[0].Derived, e.Tickets[1].Derived)
	}
}

func TestWayfinderClaimedStatusSurvivesCustomTriageLabels(t *testing.T) {
	labels := ParseTriageLabels("| Label in mattpocock/skills | Label in our tracker | Meaning |\n| --- | --- | --- |\n| ready-for-human | claimed | Needs a human |\n")
	one := ParseTicket("01-research.md", "# Research\n\nType: research\nStatus: claimed\n", labels)
	e := Effort{Tickets: []Ticket{one}}
	ResolveEffortGraph(&e)
	if e.Tickets[0].CanonicalStatus != "claimed" || e.Tickets[0].Derived != StateInProgress {
		t.Fatalf("custom triage label overwrote wayfinder claimed lifecycle: canonical=%q derived=%s", e.Tickets[0].CanonicalStatus, e.Tickets[0].Derived)
	}
}

func TestCommentsAreNotAcceptanceCriteria(t *testing.T) {
	got := ParseTicket("01-build.md", "# Build\n\nStatus: ready-for-agent\n\n- [x] Acceptance criterion\n\n## Comments\n\n- [ ] Reply to review\n", ParseTriageLabels(""))
	if got.ChecklistDone != 1 || got.ChecklistTotal != 1 {
		t.Fatalf("comment todo changed acceptance progress: %d/%d", got.ChecklistDone, got.ChecklistTotal)
	}
}

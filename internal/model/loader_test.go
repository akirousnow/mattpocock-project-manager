package model

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseTicketFormatsAndGraph(t *testing.T) {
	triage := ParseTriageLabels(`
| Label in mattpocock/skills | Label in our tracker | Meaning |
| -------------------------- | -------------------- | ------- |
| ` + "`ready-for-agent`" + ` | ` + "`bot:ready`" + ` | Ready |
| ` + "`wontfix`" + ` | ` + "`closed:wontfix`" + ` | Skip |
`)

	t1 := ParseTicket("/repo/.scratch/e/issues/01-research.md", `# Research API

Type: research
Status: resolved

## Question
Check API.
`, triage)
	if t1.Number != 1 || t1.Kind != TicketDecision || t1.Type != "research" || t1.CanonicalStatus != "resolved" {
		t.Fatalf("unexpected t1: %+v", t1)
	}

	t2 := ParseTicket("/repo/.scratch/e/issues/02-build-ui.md", `# 02: Build UI

**What to build:** Show tickets.

**Blocked by:** [01 Research](01-research.md)

**Status:** bot:ready

- [x] Step 1
- [ ] Step 2
`+"```markdown\n- [ ] Not a checklist item inside code fence\n```"+`
`, triage)
	if t2.Title != "Build UI" {
		t.Fatalf("expected stripped title 'Build UI', got %q", t2.Title)
	}
	if t2.CanonicalStatus != "ready-for-agent" {
		t.Fatalf("expected custom triage label mapped to ready-for-agent, got %q", t2.CanonicalStatus)
	}
	if !reflect.DeepEqual(t2.BlockerNums, []int{1}) {
		t.Fatalf("expected blocker [1], got %v", t2.BlockerNums)
	}
	if t2.ChecklistDone != 1 || t2.ChecklistTotal != 2 {
		t.Fatalf("expected checklist 1/2, got %d/%d", t2.ChecklistDone, t2.ChecklistTotal)
	}

	t3 := ParseTicket("/repo/.scratch/e/issues/03-export.md", `# 03: Export

**Blocked by:** [01 Research](01-research.md)、[02 Build UI](02-build-ui.md)、[99 Missing](99-missing.md)

**Status:** ready-for-agent
`, triage)
	if !reflect.DeepEqual(t3.BlockerNums, []int{1, 2, 99}) {
		t.Fatalf("expected blockers [1 2 99], got %v", t3.BlockerNums)
	}

	t4 := ParseTicket("/repo/.scratch/e/issues/04-wip.md", `# 04: WIP

Blocked by: 01
Status: claimed
`, triage)

	eff := Effort{Slug: "e", Tickets: []Ticket{t3, t1, t4, t2}}
	ResolveEffortGraph(&eff)

	if eff.Stats.Total != 4 || eff.Stats.Resolved != 1 || eff.Stats.Frontier != 1 || eff.Stats.Blocked != 1 || eff.Stats.InProgress != 1 {
		t.Fatalf("unexpected stats: %+v", eff.Stats)
	}
	// Sorted by number: 1, 2, 3, 4.
	if eff.Tickets[0].Derived != StateResolved ||
		eff.Tickets[1].Derived != StateFrontier ||
		eff.Tickets[2].Derived != StateBlocked ||
		eff.Tickets[3].Derived != StateInProgress {
		t.Fatalf("unexpected derived states: %v %v %v %v",
			eff.Tickets[0].Derived, eff.Tickets[1].Derived, eff.Tickets[2].Derived, eff.Tickets[3].Derived)
	}
	if !eff.Tickets[2].HasDanglingBlocker {
		t.Fatal("expected ticket 03 to flag HasDanglingBlocker for #99")
	}
	if len(eff.Tickets[0].Blocks) != 3 {
		t.Fatalf("expected ticket 01 to block 3 downstream tickets, got %+v", eff.Tickets[0].Blocks)
	}
}

func TestMultiContextDomainDocsAndDiscovery(t *testing.T) {
	parent := t.TempDir()
	proj := filepath.Join(parent, "multi-app")
	mustWrite(t, filepath.Join(proj, "docs", "agents", "issue-tracker.md"), "# Issue tracker: GitHub\nUses gh CLI.\n")
	mustWrite(t, filepath.Join(proj, "GLOSSARY-MAP.md"), "# Glossary Map\n\n- [Ordering](./src/ordering/GLOSSARY.md): orders\n")
	mustWrite(t, filepath.Join(proj, "src", "ordering", "GLOSSARY.md"), "# Ordering\n\n**Order**: An order.\n")
	mustWrite(t, filepath.Join(proj, "docs", "adr", "0001-root.md"), "# Root ADR\n")
	mustWrite(t, filepath.Join(proj, "src", "ordering", "docs", "adr", "0001-order.md"), "# Order ADR\n")

	// Non-matt folder should be ignored by DiscoverProjects.
	mustWrite(t, filepath.Join(parent, "plain-repo", "README.md"), "# Plain\n")

	found, err := DiscoverProjects(parent)
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}
	if !reflect.DeepEqual(found, []string{proj}) {
		t.Fatalf("expected [%s], got %v", proj, found)
	}

	loaded := LoadProject(proj)
	if loaded.Tracker != TrackerGitHub {
		t.Fatalf("expected TrackerGitHub, got %q", loaded.Tracker)
	}
	if len(loaded.Glossaries) != 2 {
		t.Fatalf("expected 2 glossaries (map + ordering), got %d", len(loaded.Glossaries))
	}
	if len(loaded.ADRs) != 2 {
		t.Fatalf("expected 2 ADRs (root + ordering), got %d", len(loaded.ADRs))
	}
}

func TestReferenceStyleGlossaryMapLoadsEveryContext(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "GLOSSARY-MAP.md"), `# Glossary Map

## Contexts

- [Ordering][ordering]: receives customer orders
- [Billing][billing]: issues invoices

[ordering]: ./src/ordering/GLOSSARY.md
[billing]: ./src/billing/GLOSSARY.md
`)
	mustWrite(t, filepath.Join(root, "src", "ordering", "GLOSSARY.md"), "# Ordering\n\n**Order**: A customer order.\n")
	mustWrite(t, filepath.Join(root, "src", "ordering", "docs", "adr", "0001-order.md"), "# Order choice\n")
	mustWrite(t, filepath.Join(root, "src", "billing", "GLOSSARY.md"), "# Billing\n\n**Invoice**: A bill.\n")

	p := LoadProject(root)

	// The map itself plus both context glossaries.
	if len(p.Glossaries) != 3 {
		t.Fatalf("expected 3 glossaries (map + ordering + billing), got %d: %+v", len(p.Glossaries), p.Glossaries)
	}
	contexts := map[string]string{}
	for _, doc := range p.Glossaries {
		contexts[doc.Context] = doc.RelPath
	}
	if contexts["Ordering"] != "src/ordering/GLOSSARY.md" {
		t.Fatalf("expected ordering glossary from reference link, got %q", contexts["Ordering"])
	}
	if contexts["Billing"] != "src/billing/GLOSSARY.md" {
		t.Fatalf("expected billing glossary from reference link, got %q", contexts["Billing"])
	}

	// Sibling ADRs of the linked context load too.
	if len(p.ADRs) != 1 || p.ADRs[0].Context != "Ordering" || p.ADRs[0].RelPath != "src/ordering/docs/adr/0001-order.md" {
		t.Fatalf("expected the ordering ADR only, got %+v", p.ADRs)
	}
}

func TestLoadRealMyGoAppReadOnly(t *testing.T) {
	demoPath := "/home/yee/work/self/mygo-app"
	if _, err := os.Stat(demoPath); err != nil {
		t.Skip("demo repo /home/yee/work/self/mygo-app not present")
	}

	p := LoadProject(demoPath)
	if p.Missing {
		t.Fatal("expected demo project to load")
	}
	if p.Tracker != TrackerLocalMarkdown {
		t.Fatalf("expected local-markdown tracker, got %q", p.Tracker)
	}
	if len(p.Efforts) != 1 || p.Efforts[0].Slug != "typora-mygo" {
		t.Fatalf("expected 1 effort typora-mygo, got %+v", p.Efforts)
	}
	eff := p.Efforts[0]
	if eff.MapDoc == nil || eff.SpecDoc == nil {
		t.Fatalf("expected map.md and spec.md loaded")
	}
	if len(p.Glossaries) < 1 || len(p.ADRs) < 5 {
		t.Fatalf("expected glossary and >=5 ADRs, got glossaries=%d adrs=%d", len(p.Glossaries), len(p.ADRs))
	}
	entries, err := os.ReadDir(filepath.Join(demoPath, ".scratch", "typora-mygo", "issues"))
	if err != nil {
		t.Fatal(err)
	}
	expectedTickets := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			expectedTickets++
		}
	}
	if eff.Stats.Total != expectedTickets {
		t.Fatalf("expected %d tickets in typora-mygo, got %d", expectedTickets, eff.Stats.Total)
	}
	if eff.Stats.Total == 0 {
		t.Fatal("expected the demo repo to load tickets")
	}
	// The demo repo is live: assert the breakdown covers every ticket rather
	// than pinning the current distribution.
	if eff.Stats.Frontier+eff.Stats.Blocked+eff.Stats.InProgress+eff.Stats.Resolved != eff.Stats.Total {
		t.Fatalf("expected breakdown to cover every ticket, got %+v", eff.Stats)
	}
	for _, tk := range eff.Tickets {
		if tk.HasDanglingBlocker {
			t.Fatalf("unexpected dangling blocker in ticket #%s: %+v", tk.NumLabel, tk.Blockers)
		}
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

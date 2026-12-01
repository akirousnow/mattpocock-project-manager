package model

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var (
	reFilePrefix   = regexp.MustCompile(`^(\d+)-(.*)$`)
	reTitlePrefix  = regexp.MustCompile(`^#?\s*0*(\d+)\s*[:：\-—]\s*(.+)$`)
	reMDLink       = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reMDLinkRefDef = regexp.MustCompile(`(?m)^ {0,3}\[([^\]]+)\]:[ \t]*(?:<([^>]+)>|(\S+))`)
	reMDLinkRef    = regexp.MustCompile(`\[([^\]]+)\]\[([^\]]*)\]`)
	reMDLinkShort  = regexp.MustCompile(`\[([^\[\]]+)\]`)
	reLeadingNum   = regexp.MustCompile(`^#?0*(\d+)\b`)
	reBareNum      = regexp.MustCompile(`#?0*(\d+)`)
	reChecklist    = regexp.MustCompile(`^\s*[-*+]\s+\[([ xX])\]\s+`)
	reComments     = regexp.MustCompile(`(?i)^#{1,6}\s*comments\b`)
)

func ParseTriageLabels(content string) map[string]string {
	m := map[string]string{
		"needs-triage":    "needs-triage",
		"needs-info":      "needs-info",
		"ready-for-agent": "ready-for-agent",
		"ready-for-human": "ready-for-human",
		"wontfix":         "wontfix",
	}
	for _, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if !strings.HasPrefix(trim, "|") {
			continue
		}
		cells := splitTableRow(trim)
		if len(cells) < 2 {
			continue
		}
		canonical := cleanTableCell(cells[0])
		tracker := cleanTableCell(cells[1])
		if canonical == "" || tracker == "" || strings.HasPrefix(canonical, "---") || strings.Contains(strings.ToLower(canonical), "label in") {
			continue
		}
		m[strings.ToLower(tracker)] = strings.ToLower(canonical)
	}
	return m
}

func splitTableRow(line string) []string {
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	return strings.Split(line, "|")
}

func cleanTableCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "`*_ ")
	return s
}

func ParseTrackerKind(content string, hasScratch bool) TrackerKind {
	lower := strings.ToLower(content)
	switch {
	case strings.Contains(lower, "local markdown") || strings.Contains(lower, ".scratch/"):
		return TrackerLocalMarkdown
	case strings.Contains(lower, "github"):
		return TrackerGitHub
	case strings.Contains(lower, "gitlab"):
		return TrackerGitLab
	case hasScratch:
		return TrackerLocalMarkdown
	default:
		return TrackerUnconfigured
	}
}

func ParseTicket(path, content string, triageMap map[string]string) Ticket {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))

	t := Ticket{
		FileName: base,
		Path:     path,
		Slug:     stem,
		Kind:     TicketImplementation,
		Content:  content,
	}

	if m := reFilePrefix.FindStringSubmatch(stem); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			t.Number = n
			t.NumLabel = m[1]
			t.Slug = m[2]
		}
	}

	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	inHeader := true
	inFence := false
	inComments := false

	for i, rawLine := range lines {
		trim := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		if t.Title == "" && strings.HasPrefix(trim, "# ") {
			t.Title = cleanTicketTitle(strings.TrimSpace(strings.TrimPrefix(trim, "# ")), t.Number)
			continue
		}

		if strings.HasPrefix(trim, "## ") {
			inHeader = false
		}
		// Conversation history lives under "## Comments"; its todos are not
		// acceptance criteria.
		if reComments.MatchString(trim) {
			inComments = true
			continue
		}

		if inHeader && i < 40 {
			if key, val, ok := parseMetaLine(trim); ok {
				switch key {
				case "status":
					t.RawStatus = strings.TrimRight(strings.TrimSpace(val), ".")
				case "type":
					t.Type = strings.ToLower(strings.TrimRight(strings.TrimSpace(val), "."))
					if t.Type != "" {
						t.Kind = TicketDecision
					}
				case "blocked by":
					t.BlockerNums = parseBlockerNumbers(val)
				case "what to build":
					t.Summary = strings.TrimSpace(val)
				}
			}
		}

		if inComments {
			continue
		}

		if m := reChecklist.FindStringSubmatch(rawLine); m != nil {
			t.ChecklistTotal++
			if m[1] == "x" || m[1] == "X" {
				t.ChecklistDone++
			}
		}
	}

	if t.Title == "" {
		t.Title = strings.ReplaceAll(t.Slug, "-", " ")
	}
	t.CanonicalStatus = canonicalizeStatus(t.RawStatus, triageMap, t.Kind == TicketDecision)
	return t
}

func cleanTicketTitle(title string, num int) string {
	if num <= 0 {
		return title
	}
	if m := reTitlePrefix.FindStringSubmatch(title); m != nil {
		if parsed, err := strconv.Atoi(m[1]); err == nil && parsed == num {
			return strings.TrimSpace(m[2])
		}
	}
	return title
}

func parseMetaLine(line string) (key, val string, ok bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", "", false
	}
	s = strings.TrimPrefix(s, ">")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "* ") {
		s = strings.TrimSpace(s[2:])
	}

	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return "", "", false
	}
	rawKey := strings.TrimSpace(s[:colon])
	rawVal := strings.TrimSpace(s[colon+1:])

	// Handle "**Status:** resolved" and "__Status:__ resolved" (bold closing
	// after the colon), plus "**Status**: resolved".
	rawKey = strings.Trim(rawKey, "*_` ")
	rawVal = trimBoldMarkers(rawVal)

	lowerKey := strings.ToLower(rawKey)
	switch lowerKey {
	case "status", "type", "blocked by", "what to build":
		return lowerKey, rawVal, true
	default:
		return "", "", false
	}
}

// trimBoldMarkers removes asterisk or underscore bold emphasis wrapped around
// a metadata value.
func trimBoldMarkers(val string) string {
	val = strings.TrimSpace(val)
	for _, marker := range []string{"**", "__"} {
		val = strings.TrimPrefix(val, marker)
		val = strings.TrimSuffix(val, marker)
	}
	return strings.TrimSpace(val)
}

func parseBlockerNumbers(val string) []int {
	v := strings.TrimSpace(val)
	v = strings.TrimRight(v, ".。")
	lower := strings.ToLower(v)
	if v == "" || strings.HasPrefix(lower, "none") || strings.HasPrefix(v, "无") || lower == "n/a" || v == "-" || v == "—" {
		return nil
	}

	var nums []int
	add := func(n int) {
		if n > 0 && !slices.Contains(nums, n) {
			nums = append(nums, n)
		}
	}
	// Every reference form names one Ticket by its leading number, so the
	// conversion and the deduplicated insertion live in one place.
	addLeading := func(text string) {
		m := reLeadingNum.FindStringSubmatch(strings.TrimSpace(text))
		if m == nil {
			return
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return
		}
		add(n)
	}

	// Each reference names one ticket: a bare number, a Markdown link, or a
	// number followed by the ticket title. Only the leading number counts, so
	// digits inside a title never become blocker edges.
	replacer := strings.NewReplacer("、", ",", "，", ",", ";", ",", "；", ",")
	for _, segment := range strings.Split(replacer.Replace(v), ",") {
		segment = reMDLink.ReplaceAllStringFunc(segment, func(match string) string {
			sub := reMDLink.FindStringSubmatch(match)
			if len(sub) == 3 {
				base := filepath.Base(strings.TrimSpace(sub[2]))
				if reLeadingNum.MatchString(base) {
					addLeading(base)
				} else {
					addLeading(sub[1])
				}
			}
			return " "
		})

		fields := strings.Fields(segment)
		if len(fields) == 0 {
			continue
		}
		if onlyNumbers(fields) {
			for _, token := range fields {
				addLeading(token)
			}
			continue
		}
		addLeading(strings.Join(fields, " "))
	}
	return nums
}

// onlyNumbers reports whether every field is a bare ticket number such as
// "01" or "#2", so a whitespace separated list keeps its edges.
func onlyNumbers(fields []string) bool {
	for _, f := range fields {
		if !reBareNum.MatchString(f) || reBareNum.FindString(f) != f {
			return false
		}
	}
	return true
}

// wayfinderLifecycle holds the two states a Wayfinder decision Ticket records in
// its Status line. They are lifecycle, not triage, so a custom triage label
// mapping never rewrites them.
var wayfinderLifecycle = map[string]bool{
	"claimed":  true,
	"resolved": true,
}

// canonicalizeStatus resolves a Ticket's Status line. Wayfinder decision Tickets
// record lifecycle states in Status, so their lifecycle wins. Implementation
// Tickets keep their own triage vocabulary: the custom mapping applies first and
// an unmapped label such as "resolved" stays as written.
func canonicalizeStatus(raw string, triageMap map[string]string, wayfinder bool) string {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" {
		return ""
	}
	if wayfinder && wayfinderLifecycle[norm] {
		return norm
	}
	if mapped, ok := triageMap[norm]; ok {
		return mapped
	}
	return norm
}

func ResolveEffortGraph(e *Effort) {
	sort.Slice(e.Tickets, func(i, j int) bool {
		ni, nj := e.Tickets[i].Number, e.Tickets[j].Number
		if (ni == 0) != (nj == 0) {
			return ni != 0
		}
		if ni != nj {
			return ni < nj
		}
		return e.Tickets[i].FileName < e.Tickets[j].FileName
	})

	byNum := make(map[int]int, len(e.Tickets))
	for i := range e.Tickets {
		if e.Tickets[i].Number > 0 {
			byNum[e.Tickets[i].Number] = i
		}
		e.Tickets[i].Blockers = nil
		e.Tickets[i].Blocks = nil
		e.Tickets[i].HasDanglingBlocker = false
	}

	for i := range e.Tickets {
		t := &e.Tickets[i]
		for _, depNum := range t.BlockerNums {
			if idx, ok := byNum[depNum]; ok {
				dep := &e.Tickets[idx]
				resolved := dep.CanonicalStatus == "resolved"
				t.Blockers = append(t.Blockers, BlockerRef{
					Number:   dep.Number,
					NumLabel: dep.NumLabel,
					Title:    dep.Title,
					Resolved: resolved,
				})
				dep.Blocks = append(dep.Blocks, BlockerRef{
					Number:   t.Number,
					NumLabel: t.NumLabel,
					Title:    t.Title,
					Resolved: t.CanonicalStatus == "resolved",
				})
			} else {
				t.HasDanglingBlocker = true
				t.Blockers = append(t.Blockers, BlockerRef{
					Number:   depNum,
					NumLabel: fmt.Sprintf("%02d", depNum),
					Title:    "missing ticket",
					Dangling: true,
				})
			}
		}
	}

	var stats EffortStats
	stats.Total = len(e.Tickets)
	for i := range e.Tickets {
		t := &e.Tickets[i]
		switch {
		case t.CanonicalStatus == "resolved" || t.CanonicalStatus == "wontfix":
			t.Derived = StateResolved
			stats.Resolved++
		case t.CanonicalStatus == "claimed":
			t.Derived = StateInProgress
			stats.InProgress++
		default:
			blocked := false
			for _, b := range t.Blockers {
				if !b.Resolved {
					blocked = true
					break
				}
			}
			if blocked {
				t.Derived = StateBlocked
				stats.Blocked++
			} else {
				t.Derived = StateFrontier
				stats.Frontier++
			}
		}
	}
	e.Stats = stats
}

func ExtractDocTitle(path, content string) string {
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trim, "# "))
		}
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

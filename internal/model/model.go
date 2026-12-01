package model

type TrackerKind string

const (
	TrackerLocalMarkdown TrackerKind = "local-markdown"
	TrackerGitHub        TrackerKind = "github"
	TrackerGitLab        TrackerKind = "gitlab"
	TrackerUnconfigured  TrackerKind = "unconfigured"
)

type DerivedState string

const (
	StateFrontier   DerivedState = "frontier"
	StateBlocked    DerivedState = "blocked"
	StateInProgress DerivedState = "in-progress"
	StateResolved   DerivedState = "resolved"
)

type TicketKind string

const (
	TicketImplementation TicketKind = "implementation"
	TicketDecision       TicketKind = "decision"
)

type BlockerRef struct {
	Number   int
	NumLabel string
	Title    string
	Resolved bool
	Dangling bool
}

type Ticket struct {
	Number             int
	NumLabel           string
	Slug               string
	FileName           string
	Path               string
	Title              string
	Summary            string
	Kind               TicketKind
	Type               string // wayfinder type: research / prototype / grilling / task
	RawStatus          string
	CanonicalStatus    string
	Derived            DerivedState
	BlockerNums        []int
	Blockers           []BlockerRef
	Blocks             []BlockerRef
	HasDanglingBlocker bool
	ChecklistDone      int
	ChecklistTotal     int
	Content            string
}

type EffortStats struct {
	Total      int
	Frontier   int
	Blocked    int
	InProgress int
	Resolved   int
}

type DomainDoc struct {
	ID      string // stable key, e.g. relative path
	Title   string
	Context string // empty for root/effort doc, context name for multi-context
	Path    string
	RelPath string
	Content string
}

type Effort struct {
	Slug    string
	Dir     string
	MapDoc  *DomainDoc
	SpecDoc *DomainDoc
	Tickets []Ticket
	Stats   EffortStats
}

type Project struct {
	Name          string
	Root          string
	Missing       bool
	Tracker       TrackerKind
	TriageLabels  map[string]string // lowercased tracker label -> canonical role
	Efforts       []Effort
	Glossaries    []DomainDoc
	ADRs          []DomainDoc
	Stats         EffortStats
	Signature     string
	IsGit         bool
	GitBranch     string
	WorktreeCount int
}

func (e *Effort) TicketByNumber(num int) (*Ticket, int) {
	for i := range e.Tickets {
		if e.Tickets[i].Number == num && num > 0 {
			return &e.Tickets[i], i
		}
	}
	return nil, -1
}

func (e *Effort) TicketByPath(absPath string) (*Ticket, int) {
	for i := range e.Tickets {
		if e.Tickets[i].Path == absPath {
			return &e.Tickets[i], i
		}
	}
	return nil, -1
}

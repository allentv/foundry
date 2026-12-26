// Package board derives the factory kanban from GitHub and git state alone
// (spec: specs/factory-board).
//
// The package is split into a pure projection core — model types, the
// child-column precedence, the task-identity parser, and aggregation, all
// testable from literal TargetState values with zero I/O — and collectors
// that reach gh/git only through the execx seam behind a fail-closed
// read-only verb allowlist. No engine state is read anywhere here.
package board

import "strconv"

// Column is a board column name. The string values are display contract:
// they appear verbatim in the board HTML and the /api/board JSON.
type Column string

// The six board columns.
const (
	ColumnParked     Column = "Parked"
	ColumnInbox      Column = "Inbox"
	ColumnReady      Column = "Ready"
	ColumnInProgress Column = "In progress"
	ColumnInReview   Column = "In review"
	ColumnDone       Column = "Done"
)

// ColumnOrder returns the board's display order for the columns (and the
// order of the JSON "columns" array): Parked, Inbox, Ready, In progress,
// In review, Done. A fresh slice is returned each call.
func ColumnOrder() []Column {
	return []Column{
		ColumnParked,
		ColumnInbox,
		ColumnReady,
		ColumnInProgress,
		ColumnInReview,
		ColumnDone,
	}
}

// columnRank encodes the blocking order used for the weakest-child rule:
// Parked < Inbox < Ready < In progress < In review < Done.
var columnRank = map[Column]int{
	ColumnParked:     0,
	ColumnInbox:      1,
	ColumnReady:      2,
	ColumnInProgress: 3,
	ColumnInReview:   4,
	ColumnDone:       5,
}

// Factory label vocabulary. internal/dispatch hardcodes the same strings;
// they move together, and the pinning tests here are the tripwire.
const (
	LabelFactory         = "factory"
	LabelReady           = "factory:ready"
	LabelNeedsHuman      = "factory:needs-human"
	LabelReview          = "factory:review"
	LabelNeedsInfo       = "factory:needs-info"
	LabelNeedsMaintainer = "factory:needs-maintainer"
	LabelApproved        = "factory-approved"
	LabelRequestChanges  = "factory-request-changes"
)

// BranchPrefix is the claim-branch prefix internal/dispatch creates per
// issue: branch name = BranchPrefix + issue number.
const BranchPrefix = "foundry/issue-"

// IssueBranch returns the claim-branch name for an issue number.
func IssueBranch(number int) string {
	return BranchPrefix + strconv.Itoa(number)
}

// Issue and pull-request states as gh reports them via --json.
const (
	StateOpen   = "OPEN"
	StateClosed = "CLOSED"
	StateMerged = "MERGED"
)

// Issue is one GitHub issue in a configured target.
type Issue struct {
	Number    int
	Title     string
	Body      string
	Labels    []string
	State     string // OPEN or CLOSED
	CreatedAt string // RFC3339 creation time, "" when gh omits it
	ClosedAt  string // RFC3339, empty while open
	// Comments holds the issue's latest comments, newest first. Only the
	// collectors fill it, and only for factory:needs-human issues (park
	// reasons for the drawer).
	Comments []string
	// ParkedAt is the createdAt of the newest non-empty park-reason
	// comment; the collectors fill it alongside Comments (F34: the
	// parked-at stamp beside the latest park reason).
	ParkedAt string
}

// PullRequest is one GitHub pull request in a configured target.
type PullRequest struct {
	Number     int
	Title      string
	Body       string
	Labels     []string
	State      string // OPEN, MERGED, or CLOSED
	CreatedAt  string // RFC3339 creation time (prOpenedAt), "" when gh omits it
	MergedAt   string // RFC3339, empty unless merged
	ClosedAt   string // RFC3339, empty while open
	HeadBranch string
	URL        string
}

// TargetState is one target repo's collected factory state: every issue,
// every PR, and the local branch names. It is the sole input to the pure
// projection and is constructible from literals in tests with zero I/O.
type TargetState struct {
	Repo     string // "owner/repo"
	Issues   []Issue
	PRs      []PullRequest
	Branches []string
}

// Issue returns the issue with the given number, if present.
func (s TargetState) Issue(number int) (Issue, bool) {
	for _, is := range s.Issues {
		if is.Number == number {
			return is, true
		}
	}
	return Issue{}, false
}

// hasBranch reports whether the local branch list contains name.
func (s TargetState) hasBranch(name string) bool {
	for _, b := range s.Branches {
		if b == name {
			return true
		}
	}
	return false
}

// hasLabel reports whether labels contains want.
func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}

// queueLabels keeps the queue/verdict labels of the factory vocabulary,
// in collected order — the drawer wire field `labels` carries exactly
// these (design decision #8): queue state from the issue, verdicts from
// the issue or its linked PR. Unrelated labels and the bare factory
// membership marker never surface.
func queueLabels(labels []string) []string {
	var out []string
	for _, l := range labels {
		if queueAndVerdictLabels[l] {
			out = append(out, l)
		}
	}
	return out
}

// queueAndVerdictLabels is the vocabulary subset the drawer surfaces:
// queue state (ready, needs-human, needs-info, needs-maintainer) and
// verdicts (review, approved, request-changes).
var queueAndVerdictLabels = map[string]bool{
	LabelReady:           true,
	LabelNeedsHuman:      true,
	LabelNeedsInfo:       true,
	LabelNeedsMaintainer: true,
	LabelReview:          true,
	LabelApproved:        true,
	LabelRequestChanges:  true,
}

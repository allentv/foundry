package board

import "testing"

// Task 1.1 — pin every factory label string: internal/dispatch hardcodes
// the same vocabulary and the two must move together.
func TestFactoryLabelConstantsPinned(t *testing.T) {
	cases := []struct{ got, want string }{
		{LabelFactory, "factory"},
		{LabelReady, "factory:ready"},
		{LabelNeedsHuman, "factory:needs-human"},
		{LabelReview, "factory:review"},
		{LabelNeedsInfo, "factory:needs-info"},
		{LabelNeedsMaintainer, "factory:needs-maintainer"},
		{LabelApproved, "factory-approved"},
		{LabelRequestChanges, "factory-request-changes"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("label = %q, want %q", tc.got, tc.want)
		}
	}
}

// Task 1.1 — pin the foundry/issue-<n> claim-branch pattern dispatch also
// builds.
func TestBranchPatternPinned(t *testing.T) {
	if BranchPrefix != "foundry/issue-" {
		t.Errorf("BranchPrefix = %q, want %q", BranchPrefix, "foundry/issue-")
	}
	if got := IssueBranch(42); got != "foundry/issue-42" {
		t.Errorf("IssueBranch(42) = %q, want %q", got, "foundry/issue-42")
	}
	if got := IssueBranch(0); got != "foundry/issue-0" {
		t.Errorf("IssueBranch(0) = %q, want %q", got, "foundry/issue-0")
	}
}

// Task 1.1 — pin the column display names and their order: both are JSON
// and HTML contract.
func TestColumnNamesAndOrderPinned(t *testing.T) {
	want := []Column{"Parked", "Inbox", "Ready", "In progress", "In review", "Done"}
	got := ColumnOrder()
	if len(got) != len(want) {
		t.Fatalf("ColumnOrder() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ColumnOrder()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	// A fresh slice each call so callers cannot corrupt the order.
	got[0] = "mutated"
	if again := ColumnOrder(); again[0] != ColumnParked {
		t.Errorf("ColumnOrder() shares backing storage: %v", again)
	}
}

// Task 1.1 — TargetState is constructible from literals with zero I/O.
func TestTargetStateLiteralConstruction(t *testing.T) {
	st := TargetState{
		Repo: "acme/api",
		Issues: []Issue{
			{Number: 10, Title: "t", Labels: []string{LabelFactory}, State: StateOpen},
		},
		PRs: []PullRequest{
			{Number: 1, State: StateMerged, HeadBranch: IssueBranch(10), MergedAt: "2026-01-01T00:00:00Z"},
		},
		Branches: []string{"main", "foundry/issue-10"},
	}
	is, ok := st.Issue(10)
	if !ok || is.Title != "t" {
		t.Errorf("Issue(10) = %+v, %v; want found", is, ok)
	}
	if _, ok := st.Issue(11); ok {
		t.Error("Issue(11) unexpectedly found")
	}
	if !st.hasBranch("foundry/issue-10") || st.hasBranch("foundry/issue-11") {
		t.Errorf("hasBranch mismatch: %v", st.Branches)
	}
	if !hasLabel(is.Labels, LabelFactory) || hasLabel(is.Labels, LabelReady) {
		t.Errorf("hasLabel mismatch: %v", is.Labels)
	}
}

package board

import "testing"

// Task 1.2 — the pure child-column projection under the spec's fixed
// precedence, incl. the parked-beats-review and claimed-but-unpushed
// scenarios and the stray-branch rule.
func TestProjectChildPrecedence(t *testing.T) {
	branch42 := IssueBranch(42)
	base := func(labels ...string) Issue {
		return Issue{Number: 42, State: StateOpen, Labels: labels}
	}
	closed := func() Issue {
		return Issue{Number: 42, State: StateClosed}
	}
	pr := func(state string, labels ...string) PullRequest {
		return PullRequest{Number: 9, State: state, HeadBranch: branch42, Labels: labels}
	}

	cases := []struct {
		name     string
		issue    Issue
		prs      []PullRequest
		branches []string
		want     Column
	}{
		{"merged pr is done", base(), []PullRequest{pr(StateMerged)}, []string{branch42}, ColumnDone},
		{"merged pr beats parked", base(LabelNeedsHuman), []PullRequest{pr(StateMerged)}, nil, ColumnDone},
		{"merged pr beats open review pr", base(), []PullRequest{pr(StateMerged), pr(StateOpen, LabelReview)}, nil, ColumnDone},
		{"parked beats review", base(LabelNeedsHuman), []PullRequest{pr(StateOpen, LabelReview)}, []string{branch42}, ColumnParked},
		{"parked alone", base(LabelNeedsHuman), nil, nil, ColumnParked},
		{"parked beats ready and branch", base(LabelNeedsHuman, LabelReady), nil, []string{branch42}, ColumnParked},
		{"open review pr is in review", base(), []PullRequest{pr(StateOpen, LabelReview)}, []string{branch42}, ColumnInReview},
		{"in review beats ready", base(LabelReady), []PullRequest{pr(StateOpen, LabelReview)}, nil, ColumnInReview},
		{"closed review pr is not in review", base(), []PullRequest{pr(StateClosed, LabelReview)}, []string{branch42}, ColumnInProgress},
		{"open pr without review label is not in review", base(), []PullRequest{pr(StateOpen)}, nil, ColumnInbox},
		{"claimed but not yet pushed", base(LabelReady), nil, []string{branch42}, ColumnInProgress},
		{"claim branch without ready label", base(), nil, []string{branch42}, ColumnInProgress},
		{"claim branch for another issue ignores", base(), nil, []string{IssueBranch(7)}, ColumnInbox},
		{"ready label without branch", base(LabelReady), nil, nil, ColumnReady},
		{"needs-info alone is inbox", base(LabelNeedsInfo), nil, nil, ColumnInbox},
		{"bare issue is inbox", base(), nil, nil, ColumnInbox},
		{
			// Stray-branch rule: the claim branch of a closed issue is
			// ignored rather than misfiled into In progress.
			name:     "closed issue ignores lingering branch",
			issue:    closed(),
			branches: []string{branch42},
			want:     ColumnInbox,
		},
		{
			name:     "closed issue with merged pr is still done",
			issue:    closed(),
			prs:      []PullRequest{pr(StateMerged)},
			branches: []string{branch42},
			want:     ColumnDone,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := TargetState{Repo: "acme/api", Issues: []Issue{tc.issue}, PRs: tc.prs, Branches: tc.branches}
			if got := projectChild(st, tc.issue); got != tc.want {
				t.Errorf("projectChild = %q, want %q", got, tc.want)
			}
		})
	}
}

// Task 1.2 — a stray foundry/issue-<n> branch with no open issue never
// produces a card or misfiles another child: projection is driven by
// issues only.
func TestStrayBranchIgnored(t *testing.T) {
	st := TargetState{
		Repo:     "acme/api",
		Issues:   []Issue{{Number: 7, State: StateOpen, Labels: []string{LabelFactory}}},
		Branches: []string{"main", "foundry/issue-99"},
	}
	if got := projectChild(st, st.Issues[0]); got != ColumnInbox {
		t.Errorf("projectChild = %q, want Inbox (stray branch must not leak)", got)
	}
	bindings := ParseBindings([]TargetState{st})
	if len(bindings) != 1 || bindings[0].Root.Number != 7 {
		t.Fatalf("bindings = %+v, want a single task for #7", bindings)
	}
	for _, b := range bindings {
		for _, c := range b.Children {
			if c.Number == 99 {
				t.Errorf("stray branch surfaced as child: %+v", c)
			}
		}
	}
}

// Task 1.2 — the Done-cap input: completion time per child, preferring the
// linked PR's mergedAt and falling back to the issue's closedAt.
func TestChildCompletedAt(t *testing.T) {
	branch42 := IssueBranch(42)
	cases := []struct {
		name  string
		issue Issue
		prs   []PullRequest
		want  string
	}{
		{
			name:  "merged pr timestamp",
			issue: Issue{Number: 42, State: StateOpen},
			prs: []PullRequest{{
				Number: 9, State: StateMerged, HeadBranch: branch42,
				MergedAt: "2026-12-01T10:00:00Z",
			}},
			want: "2026-12-01T10:00:00Z",
		},
		{
			name:  "latest merged pr wins",
			issue: Issue{Number: 42, State: StateOpen},
			prs: []PullRequest{
				{Number: 3, State: StateMerged, HeadBranch: branch42, MergedAt: "2026-11-30T10:00:00Z"},
				{Number: 9, State: StateMerged, HeadBranch: branch42, MergedAt: "2026-12-01T10:00:00Z"},
			},
			want: "2026-12-01T10:00:00Z",
		},
		{
			name:  "merged pr beats issue closedAt",
			issue: Issue{Number: 42, State: StateClosed, ClosedAt: "2026-12-02T10:00:00Z"},
			prs: []PullRequest{{
				Number: 9, State: StateMerged, HeadBranch: branch42,
				MergedAt: "2026-12-01T10:00:00Z",
			}},
			want: "2026-12-01T10:00:00Z",
		},
		{
			name:  "falls back to closedAt without a merged pr",
			issue: Issue{Number: 42, State: StateClosed, ClosedAt: "2026-12-02T10:00:00Z"},
			prs: []PullRequest{{
				Number: 9, State: StateOpen, HeadBranch: branch42,
			}},
			want: "2026-12-02T10:00:00Z",
		},
		{
			name:  "empty when nothing completed",
			issue: Issue{Number: 42, State: StateOpen},
			prs:   []PullRequest{{Number: 9, State: StateOpen, HeadBranch: branch42}},
			want:  "",
		},
		{
			name:  "unlinked pr does not count",
			issue: Issue{Number: 42, State: StateOpen},
			prs:   []PullRequest{{Number: 9, State: StateMerged, HeadBranch: "other-branch", MergedAt: "2026-12-01T10:00:00Z"}},
			want:  "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := TargetState{Repo: "acme/api", Issues: []Issue{tc.issue}, PRs: tc.prs}
			if got := childCompletedAt(st, tc.issue); got != tc.want {
				t.Errorf("childCompletedAt = %q, want %q", got, tc.want)
			}
		})
	}
}

// Task 1.2 — the drawer's receipt source: the linked PR body, trimmed,
// preferring merged over open review over any linked PR.
func TestLinkedPRReceipt(t *testing.T) {
	branch42 := IssueBranch(42)
	st := TargetState{
		Repo: "acme/api",
		PRs: []PullRequest{
			{Number: 1, State: StateOpen, HeadBranch: branch42, Body: "draft"},
			{Number: 2, State: StateMerged, HeadBranch: branch42, Body: "  shipped receipt  "},
		},
	}
	pr, ok := linkedPR(st, 42)
	if !ok || pr.Number != 2 {
		t.Fatalf("linkedPR = %+v, %v; want merged #2", pr, ok)
	}
	if pr.Body != "  shipped receipt  " {
		t.Errorf("Body = %q", pr.Body)
	}
	if _, ok := linkedPR(st, 7); ok {
		t.Error("linkedPR for unlinked issue unexpectedly found")
	}
}

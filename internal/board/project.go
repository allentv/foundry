package board

import "time"

// projectChild places one bound child issue into exactly one column by the
// spec's fixed precedence:
//
//	Done       — a linked PR (claim branch) is merged
//	Parked     — label factory:needs-human
//	In review  — open linked PR labeled factory:review
//	In progress — claim branch exists for an open issue, no review PR
//	Ready      — label factory:ready, no claim branch
//	Inbox      — anything else
//
// A claim branch only counts while its issue is open: a stray branch for a
// closed or nonexistent issue is ignored, never misfiled.
func projectChild(st TargetState, issue Issue) Column {
	branch := IssueBranch(issue.Number)
	merged, openReview := false, false
	for _, pr := range st.PRs {
		if pr.HeadBranch != branch {
			continue
		}
		switch {
		case pr.State == StateMerged:
			merged = true
		case pr.State == StateOpen && hasLabel(pr.Labels, LabelReview):
			openReview = true
		}
	}
	if merged {
		return ColumnDone
	}
	if hasLabel(issue.Labels, LabelNeedsHuman) {
		return ColumnParked
	}
	if openReview {
		return ColumnInReview
	}
	if issue.State == StateOpen && st.hasBranch(branch) {
		return ColumnInProgress
	}
	if hasLabel(issue.Labels, LabelReady) {
		return ColumnReady
	}
	return ColumnInbox
}

// childCompletedAt returns when a child finished: the latest mergedAt
// among its linked merged PRs, falling back to the issue's closedAt, and ""
// when neither exists. Aggregation takes the latest of these across a
// task's children to order the Done cap.
func childCompletedAt(st TargetState, issue Issue) string {
	branch := IssueBranch(issue.Number)
	mergedAt := ""
	for _, pr := range st.PRs {
		if pr.HeadBranch == branch && pr.State == StateMerged && pr.MergedAt != "" {
			mergedAt = later(mergedAt, pr.MergedAt)
		}
	}
	if mergedAt != "" {
		return mergedAt
	}
	return issue.ClosedAt
}

// linkedPR returns the issue's PR by claim branch for the drawer receipt,
// preferring a merged PR, then an open review PR, then any linked PR.
func linkedPR(st TargetState, number int) (PullRequest, bool) {
	branch := IssueBranch(number)
	best := PullRequest{}
	bestRank := -1
	for _, pr := range st.PRs {
		if pr.HeadBranch != branch {
			continue
		}
		rank := 0
		switch {
		case pr.State == StateMerged:
			rank = 2
		case pr.State == StateOpen && hasLabel(pr.Labels, LabelReview):
			rank = 1
		}
		if rank > bestRank {
			best, bestRank = pr, rank
		}
	}
	return best, bestRank >= 0
}

// later returns the chronologically later of two RFC3339 timestamps; an
// empty value never wins.
func later(a, b string) string {
	if a == "" || (b != "" && newer(b, a)) {
		return b
	}
	return a
}

// newer reports whether a is later than b. Unparseable timestamps fall
// back to lexicographic comparison, which is chronological for the
// uniform RFC3339 format gh emits.
func newer(a, b string) bool {
	if a == b || a == "" {
		return false
	}
	if b == "" {
		return true
	}
	ta, ea := time.Parse(time.RFC3339, a)
	tb, eb := time.Parse(time.RFC3339, b)
	if ea != nil || eb != nil {
		return a > b
	}
	return ta.After(tb)
}

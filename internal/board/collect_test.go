package board

import (
	"errors"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/execx"
)

// call records one invocation made through the execx capture seam.
type call struct {
	dir  string
	name string
	args []string
}

// swapCapture installs a recording fake over execx.Capture and restores
// the live seam when the test finishes.
func swapCapture(t *testing.T, on func(c call) (string, error)) *[]call {
	t.Helper()
	calls := &[]call{}
	old := execx.Capture
	execx.Capture = func(dir, name string, args ...string) (string, error) {
		*calls = append(*calls, call{dir, name, args})
		if on != nil {
			return on(call{dir, name, args})
		}
		return "", nil
	}
	t.Cleanup(func() { execx.Capture = old })
	return calls
}

// Fixture JSON mirrors what gh --json emits: labels as objects (with one
// string-shaped label for the defensive path), null timestamps on open
// items.
const fixtureIssues = `[
	{"number":42,"title":"Claimed half","body":"Root binds acme/web#22.","labels":[{"name":"factory"},{"name":"factory:needs-human"}],"state":"OPEN","closedAt":null,"createdAt":"2026-12-15T10:00:00Z"},
	{"number":7,"title":"Plain issue","body":"","labels":["factory"],"state":"CLOSED","closedAt":"2026-11-30T12:00:00Z","createdAt":"2026-11-01T09:00:00Z"}
]`

const fixturePRs = `[
	{"number":9,"title":"foundry: #42","body":"  receipts here  ","labels":[{"name":"factory:review"}],"state":"OPEN","createdAt":"2026-12-16T08:00:00Z","mergedAt":null,"closedAt":null,"headRefName":"foundry/issue-42","url":"https://github.com/acme/api/pull/9"},
	{"number":3,"title":"foundry: #7","body":"merged receipt","labels":[],"state":"MERGED","createdAt":"2026-11-20T08:00:00Z","mergedAt":"2026-11-30T12:05:00Z","closedAt":"2026-11-30T12:05:00Z","headRefName":"foundry/issue-7","url":"https://github.com/acme/api/pull/3"}
]`

const fixtureComments = `{"comments":[
	{"body":"first observation","createdAt":"2026-12-01T09:00:00Z"},
	{"body":"  latest park reason  ","createdAt":"2026-12-02T09:00:00Z"},
	{"body":"   ","createdAt":"2026-12-03T09:00:00Z"}
]}`

// Task 2.1 — Collect builds TargetState through the execx seam: one
// batched issue list, one batched PR list, one branch ref listing, plus a
// comment fetch only for parked issues.
func TestCollectBuildsTargetStateThroughSeam(t *testing.T) {
	wantArgs := map[string]string{
		"issue list": "issue list --state all --limit 200 --json number,title,body,labels,state,closedAt,createdAt",
		"pr list":    "pr list --state all --limit 200 --json number,title,body,labels,state,mergedAt,closedAt,headRefName,url,createdAt",
		"branches":   "for-each-ref --format=%(refname:short) refs/heads",
		"view 42":    "issue view 42 --json comments",
	}
	calls := swapCapture(t, func(c call) (string, error) {
		switch strings.Join(c.args, " ") {
		case wantArgs["issue list"]:
			return fixtureIssues, nil
		case wantArgs["pr list"]:
			return fixturePRs, nil
		case wantArgs["branches"]:
			return "main\nfoundry/issue-42\nfoundry/issue-7\nfoundry/issue-99\n", nil
		case wantArgs["view 42"]:
			return fixtureComments, nil
		}
		return "", errors.New("unexpected call: " + c.name + " " + strings.Join(c.args, " "))
	})

	st, err := Collect(Target{Dir: "/src/api", Repo: "acme/api"})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if st.Repo != "acme/api" {
		t.Errorf("Repo = %q", st.Repo)
	}
	if len(st.Issues) != 2 {
		t.Fatalf("issues = %+v, want 2", st.Issues)
	}
	issue42, issue7 := st.Issues[0], st.Issues[1]
	// Object-shaped labels decoded; string-shaped labels too.
	if !hasLabel(issue42.Labels, LabelFactory) || !hasLabel(issue42.Labels, LabelNeedsHuman) || len(issue42.Labels) != 2 {
		t.Errorf("issue 42 labels = %v", issue42.Labels)
	}
	if !hasLabel(issue7.Labels, LabelFactory) || len(issue7.Labels) != 1 {
		t.Errorf("issue 7 labels = %v", issue7.Labels)
	}
	if issue42.State != StateOpen || issue42.ClosedAt != "" {
		t.Errorf("issue 42 state/closedAt = %q/%q", issue42.State, issue42.ClosedAt)
	}
	if issue7.State != StateClosed || issue7.ClosedAt != "2026-11-30T12:00:00Z" {
		t.Errorf("issue 7 state/closedAt = %q/%q", issue7.State, issue7.ClosedAt)
	}
	if issue42.CreatedAt != "2026-12-15T10:00:00Z" || issue7.CreatedAt != "2026-11-01T09:00:00Z" {
		t.Errorf("issue createdAt = %q/%q", issue42.CreatedAt, issue7.CreatedAt)
	}

	if len(st.PRs) != 2 {
		t.Fatalf("prs = %+v, want 2", st.PRs)
	}
	pr9, pr3 := st.PRs[0], st.PRs[1]
	if pr9.State != StateOpen || pr9.HeadBranch != "foundry/issue-42" || !hasLabel(pr9.Labels, LabelReview) {
		t.Errorf("pr 9 = %+v", pr9)
	}
	if pr9.URL != "https://github.com/acme/api/pull/9" || pr9.MergedAt != "" {
		t.Errorf("pr 9 url/mergedAt = %q/%q", pr9.URL, pr9.MergedAt)
	}
	if pr3.State != StateMerged || pr3.MergedAt != "2026-11-30T12:05:00Z" || pr3.HeadBranch != "foundry/issue-7" {
		t.Errorf("pr 3 = %+v", pr3)
	}
	if pr9.CreatedAt != "2026-12-16T08:00:00Z" || pr3.CreatedAt != "2026-11-20T08:00:00Z" {
		t.Errorf("pr createdAt = %q/%q", pr9.CreatedAt, pr3.CreatedAt)
	}

	wantBranches := []string{"main", "foundry/issue-42", "foundry/issue-7", "foundry/issue-99"}
	if len(st.Branches) != len(wantBranches) {
		t.Fatalf("branches = %v", st.Branches)
	}
	for i := range wantBranches {
		if st.Branches[i] != wantBranches[i] {
			t.Errorf("branches[%d] = %q, want %q", i, st.Branches[i], wantBranches[i])
		}
	}

	// Parked issue got its latest comments (newest first, whitespace-only
	// dropped); the non-parked issue fetched none.
	if len(issue42.Comments) != 2 ||
		issue42.Comments[0] != "latest park reason" ||
		issue42.Comments[1] != "first observation" {
		t.Errorf("issue 42 comments = %v", issue42.Comments)
	}
	if len(issue7.Comments) != 0 {
		t.Errorf("issue 7 comments = %v, want none", issue7.Comments)
	}
	// The parked-at stamp is the newest non-empty comment's createdAt —
	// the whitespace-only comment at 2026-12-03 must not win.
	if issue42.ParkedAt != "2026-12-02T09:00:00Z" {
		t.Errorf("issue 42 parkedAt = %q, want 2026-12-02T09:00:00Z", issue42.ParkedAt)
	}
	if issue7.ParkedAt != "" {
		t.Errorf("issue 7 parkedAt = %q, want empty", issue7.ParkedAt)
	}

	// Exact batched call sequence: issues, PRs, branches, parked view.
	if len(*calls) != 4 {
		t.Fatalf("recorded %d calls, want 4: %+v", len(*calls), *calls)
	}
	order := []string{
		wantArgs["issue list"],
		wantArgs["pr list"],
		wantArgs["branches"],
		wantArgs["view 42"],
	}
	for i, want := range order {
		got := (*calls)[i]
		if got.dir != "/src/api" {
			t.Errorf("call[%d] dir = %q, want /src/api", i, got.dir)
		}
		if strings.Join(got.args, " ") != want {
			t.Errorf("call[%d] = %s %s, want %q", i, got.name, strings.Join(got.args, " "), want)
		}
		// Every recorded invocation passes the read-only allowlist.
		if err := checkReadOnly(got.name, got.args); err != nil {
			t.Errorf("call[%d] violates read-only: %v", i, err)
		}
	}
}

// Task 2.1 — a runner failure propagates as an error instead of a partial
// silent state.
func TestCollectPropagatesRunnerError(t *testing.T) {
	swapCapture(t, func(c call) (string, error) {
		return "", errors.New("gh: authentication required")
	})
	if _, err := Collect(Target{Dir: "/src/api", Repo: "acme/api"}); err == nil {
		t.Fatal("Collect returned nil error for a failing runner")
	}
}

// Task 2.1 — CollectAll stops at the first failing target and returns the
// states collected so far.
func TestCollectAllStopsOnFirstError(t *testing.T) {
	fail := false
	swapCapture(t, func(c call) (string, error) {
		if fail {
			return "", errors.New("boom")
		}
		switch {
		case strings.HasPrefix(strings.Join(c.args, " "), "issue list"),
			strings.HasPrefix(strings.Join(c.args, " "), "pr list"):
			return "[]", nil
		}
		return "", nil // branch listing may legitimately be empty
	})

	states, err := CollectAll([]Target{{Dir: "/src/api", Repo: "acme/api"}})
	if err != nil || len(states) != 1 {
		t.Fatalf("CollectAll ok target: states=%v err=%v", states, err)
	}

	fail = true
	states, err = CollectAll([]Target{
		{Dir: "/src/api", Repo: "acme/api"},
		{Dir: "/src/web", Repo: "acme/web"},
	})
	if err == nil {
		t.Fatal("CollectAll returned nil error for a failing target")
	}
	if len(states) != 0 {
		t.Errorf("states before failure = %v, want none", states)
	}
}

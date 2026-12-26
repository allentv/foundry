package board

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

// issueLimit is the per-call cap on gh issue list / gh pr list so one
// batched call per target per request stays bounded.
const issueLimit = "200"

// parkReasonLimit is how many of a parked issue's latest comments the
// drawer shows as park reasons.
const parkReasonLimit = 3

// Target is one configured board target: a local checkout and its
// "owner/repo" name.
type Target struct {
	Dir  string
	Repo string
}

// Collect reads one target's factory state — all issues, all PRs, local
// branch names, and the latest comments of factory:needs-human issues —
// through the read-only allowlist and the execx seam (design: one batched
// gh --json set per target per request).
func Collect(t Target) (TargetState, error) {
	st := TargetState{Repo: t.Repo}

	out, err := captureRO(t.Dir, "gh", "issue", "list",
		"--state", "all", "--limit", issueLimit,
		"--json", "number,title,body,labels,state,closedAt,createdAt")
	if err != nil {
		return st, fmt.Errorf("board: %s issue list: %w", t.Repo, err)
	}
	var ghIssues []ghIssue
	if err := json.Unmarshal([]byte(out), &ghIssues); err != nil {
		return st, fmt.Errorf("board: %s issue list: %w", t.Repo, err)
	}
	for _, gi := range ghIssues {
		issue, err := gi.toIssue()
		if err != nil {
			return st, fmt.Errorf("board: %s issues: %w", t.Repo, err)
		}
		st.Issues = append(st.Issues, issue)
	}

	out, err = captureRO(t.Dir, "gh", "pr", "list",
		"--state", "all", "--limit", issueLimit,
		"--json", "number,title,body,labels,state,mergedAt,closedAt,headRefName,url,createdAt")
	if err != nil {
		return st, fmt.Errorf("board: %s pr list: %w", t.Repo, err)
	}
	var ghPRs []ghPR
	if err := json.Unmarshal([]byte(out), &ghPRs); err != nil {
		return st, fmt.Errorf("board: %s pr list: %w", t.Repo, err)
	}
	for _, gp := range ghPRs {
		pr, err := gp.toPullRequest()
		if err != nil {
			return st, fmt.Errorf("board: %s prs: %w", t.Repo, err)
		}
		st.PRs = append(st.PRs, pr)
	}

	out, err = captureRO(t.Dir, "git", "for-each-ref",
		"--format=%(refname:short)", "refs/heads")
	if err != nil {
		return st, fmt.Errorf("board: %s branches: %w", t.Repo, err)
	}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			st.Branches = append(st.Branches, line)
		}
	}

	// Park reasons: fetch comments only for parked issues, to keep calls
	// cheap.
	for i := range st.Issues {
		if !hasLabel(st.Issues[i].Labels, LabelNeedsHuman) {
			continue
		}
		out, err = captureRO(t.Dir, "gh", "issue", "view",
			strconv.Itoa(st.Issues[i].Number), "--json", "comments")
		if err != nil {
			return st, fmt.Errorf("board: %s issue view %d comments: %w",
				t.Repo, st.Issues[i].Number, err)
		}
		var wc struct {
			Comments []ghComment `json:"comments"`
		}
		if err := json.Unmarshal([]byte(out), &wc); err != nil {
			return st, fmt.Errorf("board: %s issue view %d comments: %w",
				t.Repo, st.Issues[i].Number, err)
		}
		st.Issues[i].Comments, st.Issues[i].ParkedAt = latestComments(wc.Comments, parkReasonLimit)
	}

	return st, nil
}

// CollectAll collects every target in order, stopping at the first error.
func CollectAll(targets []Target) ([]TargetState, error) {
	states := make([]TargetState, 0, len(targets))
	for _, t := range targets {
		st, err := Collect(t)
		if err != nil {
			return states, err
		}
		states = append(states, st)
	}
	return states, nil
}

// captureRO runs one command through the read-only allowlist and then the
// execx capture seam; a verb that fails the allowlist never reaches the
// runner.
func captureRO(dir, name string, args ...string) (string, error) {
	if err := checkReadOnly(name, args); err != nil {
		return "", err
	}
	return execx.Capture(dir, name, args...)
}

// ghIssue is gh issue list's wire shape.
type ghIssue struct {
	Number    int               `json:"number"`
	Title     string            `json:"title"`
	Body      string            `json:"body"`
	Labels    []json.RawMessage `json:"labels"`
	State     string            `json:"state"`
	CreatedAt string            `json:"createdAt"`
	ClosedAt  string            `json:"closedAt"`
}

func (gi ghIssue) toIssue() (Issue, error) {
	labels, err := decodeLabels(gi.Labels)
	if err != nil {
		return Issue{}, err
	}
	return Issue{
		Number:    gi.Number,
		Title:     gi.Title,
		Body:      gi.Body,
		Labels:    labels,
		State:     gi.State,
		CreatedAt: gi.CreatedAt,
		ClosedAt:  gi.ClosedAt,
	}, nil
}

// ghPR is gh pr list's wire shape.
type ghPR struct {
	Number      int               `json:"number"`
	Title       string            `json:"title"`
	Body        string            `json:"body"`
	Labels      []json.RawMessage `json:"labels"`
	State       string            `json:"state"`
	CreatedAt   string            `json:"createdAt"`
	MergedAt    string            `json:"mergedAt"`
	ClosedAt    string            `json:"closedAt"`
	HeadRefName string            `json:"headRefName"`
	URL         string            `json:"url"`
}

func (gp ghPR) toPullRequest() (PullRequest, error) {
	labels, err := decodeLabels(gp.Labels)
	if err != nil {
		return PullRequest{}, err
	}
	return PullRequest{
		Number:     gp.Number,
		Title:      gp.Title,
		Body:       gp.Body,
		Labels:     labels,
		State:      gp.State,
		CreatedAt:  gp.CreatedAt,
		MergedAt:   gp.MergedAt,
		ClosedAt:   gp.ClosedAt,
		HeadBranch: gp.HeadRefName,
		URL:        gp.URL,
	}, nil
}

// ghComment is gh issue view --json comments' per-comment wire shape.
type ghComment struct {
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

// decodeLabels accepts gh's label objects ({"name": …}) as well as plain
// label strings — both shapes have been observed from gh --json.
func decodeLabels(raws []json.RawMessage) ([]string, error) {
	labels := make([]string, 0, len(raws))
	for _, raw := range raws {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			labels = append(labels, s)
			continue
		}
		var obj struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, fmt.Errorf("board: unparseable label %s", raw)
		}
		labels = append(labels, obj.Name)
	}
	return labels, nil
}

// latestComments returns up to keep non-empty comment bodies, newest
// first, plus the createdAt of the newest of those bodies ("" when
// none kept) — the parked-at stamp the drawer renders beside the latest
// park reason (F34).
func latestComments(comments []ghComment, keep int) ([]string, string) {
	sort.SliceStable(comments, func(i, j int) bool {
		return comments[i].CreatedAt < comments[j].CreatedAt
	})
	out := make([]string, 0, keep)
	createdAt := ""
	for i := len(comments) - 1; i >= 0 && len(out) < keep; i-- {
		body := strings.TrimSpace(comments[i].Body)
		if body != "" {
			if createdAt == "" {
				createdAt = comments[i].CreatedAt
			}
			out = append(out, body)
		}
	}
	return out, createdAt
}

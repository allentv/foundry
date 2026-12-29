package dispatch

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// liveEvent is one observable piece of GitHub state, reduced to the
// source event ID that keys dedupe (design D3), the factory issue it
// belongs to, and a timestamp for ordering.
type liveEvent struct {
	ID      string // comment:<url> | verdict:<pr>:<state>:<submittedAt> | label:<label>:<from>:<to>:<issue>
	Issue   string // attributed issue number ("" = not factory-managed)
	Kind    string // "comment" | "verdict" | "label"
	TS      string // RFC3339 — ordering within a pass
	PR      string // PR number when the event lives on a PR
	Payload json.RawMessage
}

// ghJSON shapes for the read-only queries the pass makes (canned in
// tests through the execx seam; field names validated against gh).
type ghPR struct {
	Number      int    `json:"number"`
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	IsDraft     bool   `json:"isDraft"`
	UpdatedAt   string `json:"updatedAt"`
	Labels      []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

type ghIssue struct {
	Number    int    `json:"number"`
	UpdatedAt string `json:"updatedAt"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

type ghComment struct {
	Author struct {
		Login string `json:"login"`
		IsBot bool   `json:"isBot"`
	} `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
	URL       string `json:"url"`
}

// ghReview is one GitHub review submission — the unit of a verdict
// round (task 4.2 reads these journal entries). Unlike the verdict
// LABELS (factory-applied, one per state), every human review is a
// distinct event, so rounds stay countable after dedupe.
type ghReview struct {
	Author struct {
		Login string `json:"login"`
		IsBot bool   `json:"isBot"`
	} `json:"author"`
	State       string `json:"state"`
	SubmittedAt string `json:"submittedAt"`
	CommitRef   string `json:"commitRef"`
}

// reviewVerdict maps GitHub review states to the canonical verdict
// vocabulary review-decide already uses. Every other state (COMMENTED,
// PENDING, DISMISSED) is not a verdict round and is ignored.
var reviewVerdict = map[string]string{
	"APPROVED":          "approve",
	"CHANGES_REQUESTED": "request_changes",
}

// issueVerdictLabels are the triage verdict labels reconciled as
// level-based issue state (the vocabulary internal/dispatch pins).
var issueVerdictLabels = []string{"factory:needs-info", "factory:needs-maintainer", "factory:ready"}

// factoryPRPrefix attributes a PR to its issue: the claim branch shape.
const factoryPRPrefix = "foundry/issue-"

// rateLimitBackoff is how long the shared limiter holds after a
// rate-limit/403 answer (configuration, not spec).
const rateLimitBackoff = 30e9 // 30s as time.Duration nanoseconds

// ghCapture runs one read-only gh query through the shared limiter
// before use: one token per call, all workers, one budget (design D4).
// A rate-limit answer backs off the SHARED limiter, not the worker.
func ghCapture(lim *tokenBucket, dir string, args ...string) (string, error) {
	lim.Wait()
	out, err := execx.Capture(dir, "gh", args...)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "403") || strings.Contains(msg, "rate limit") {
			lim.Backoff(rateLimitBackoff)
		}
		return out, fmt.Errorf("gh %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

// selfLogin resolves the authenticated identity — the factory's own
// comments must never re-trigger a follow-up (self-loop guard).
func selfLogin(target string) (string, error) {
	lim := newTokenBucket(1, 1)
	out, err := ghCapture(lim, target, "api", "user", "--jq", ".login")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// fetchLiveEvents reads the current GitHub level for one target
// (read-only: list/view queries only) and reduces it to ordered live
// events. Order is (ts, id), so events missed during downtime are
// enqueued in arrival order on the first pass after restart. ignored
// counts attributable failures (non-factory PRs) that were skipped.
func fetchLiveEvents(target, self string, lim *tokenBucket) ([]liveEvent, int, error) {
	var events []liveEvent
	ignored := 0

	// PRs: reviews (verdict rounds) + comments (factory PRs only).
	raw, err := ghCapture(lim, target, "pr", "list", "--state", "open",
		"--json", "number,headRefName,headRefOid,isDraft,updatedAt,labels")
	if err != nil {
		return nil, ignored, err
	}
	var prs []ghPR
	if err := json.Unmarshal([]byte(raw), &prs); err != nil {
		return nil, ignored, fmt.Errorf("parse pr list: %w", err)
	}
	for _, pr := range prs {
		issue := strings.TrimPrefix(pr.HeadRefName, factoryPRPrefix)
		if issue == pr.HeadRefName || issue == "" {
			ignored++ // not a factory claim branch
			continue
		}
		prNum := fmt.Sprint(pr.Number)
		craw, err := ghCapture(lim, target, "pr", "view", prNum, "--json", "comments,reviews")
		if err != nil {
			return nil, ignored, err
		}
		var body struct {
			Comments []ghComment `json:"comments"`
			Reviews  []ghReview  `json:"reviews"`
		}
		if err := json.Unmarshal([]byte(craw), &body); err != nil {
			return nil, ignored, fmt.Errorf("parse pr %d: %w", pr.Number, err)
		}
		for _, c := range body.Comments {
			if skipComment(c.Author.Login, c.Author.IsBot, self) {
				continue
			}
			payload, _ := json.Marshal(map[string]string{
				"excerpt": excerpt(c.Body), "pr": prNum,
			})
			events = append(events, liveEvent{
				ID: "comment:" + c.URL, Issue: issue, Kind: "comment",
				TS: c.CreatedAt, PR: prNum, Payload: payload,
			})
		}
		for _, r := range body.Reviews {
			verdict, ok := reviewVerdict[r.State]
			if !ok || r.SubmittedAt == "" {
				continue
			}
			if skipComment(r.Author.Login, r.Author.IsBot, self) {
				continue
			}
			payload, _ := json.Marshal(map[string]string{
				"verdict": verdict, "pr": prNum, "sha": r.CommitRef,
				"submittedAt": r.SubmittedAt,
			})
			events = append(events, liveEvent{
				ID:    fmt.Sprintf("verdict:%s:%s:%s", prNum, r.State, r.SubmittedAt),
				Issue: issue, Kind: "verdict",
				TS: r.SubmittedAt, PR: prNum, Payload: payload,
			})
		}
	}

	// Issues: comments + verdict-label transitions (factory issues only).
	raw, err = ghCapture(lim, target, "issue", "list", "--state", "open",
		"--json", "number,updatedAt,labels")
	if err != nil {
		return nil, ignored, err
	}
	var issues []ghIssue
	if err := json.Unmarshal([]byte(raw), &issues); err != nil {
		return nil, ignored, fmt.Errorf("parse issue list: %w", err)
	}
	for _, is := range issues {
		issue := fmt.Sprint(is.Number)
		live := map[string]bool{}
		factory := false
		for _, l := range is.Labels {
			if strings.HasPrefix(l.Name, "factory") {
				factory = true
			}
			live[l.Name] = true
		}
		if !factory {
			ignored++
			continue
		}

		// Level-based label diff: live level vs the journal's latest
		// recorded level per tracked label (newest wins), synthesizing
		// both additions and removals as transitions.
		log, err := journal.Open(journal.StateDir(target), issue)
		if err != nil {
			return nil, ignored, err
		}
		entries, _, err := log.Replay()
		if err != nil {
			return nil, ignored, err
		}
		recorded := recordedLabelState(entries, issue)
		for _, label := range issueVerdictLabels {
			to := "none"
			if live[label] {
				to = "present"
			}
			from, known := recorded[label]
			if !known {
				from = "none"
			}
			if from == to {
				continue // level matches recorded state: no transition
			}
			payload, _ := json.Marshal(map[string]string{
				"label": label, "from": from, "to": to,
			})
			events = append(events, liveEvent{
				ID:    fmt.Sprintf("label:%s:%s:%s:issue%s", label, from, to, issue),
				Issue: issue, Kind: "label",
				TS: is.UpdatedAt, Payload: payload,
			})
		}

		craw, err := ghCapture(lim, target, "issue", "view", issue, "--json", "comments")
		if err != nil {
			return nil, ignored, err
		}
		var body struct {
			Comments []ghComment `json:"comments"`
		}
		if err := json.Unmarshal([]byte(craw), &body); err != nil {
			return nil, ignored, fmt.Errorf("parse issue %s comments: %w", issue, err)
		}
		for _, c := range body.Comments {
			if skipComment(c.Author.Login, c.Author.IsBot, self) {
				continue
			}
			payload, _ := json.Marshal(map[string]string{"excerpt": excerpt(c.Body)})
			events = append(events, liveEvent{
				ID: "comment:" + c.URL, Issue: issue, Kind: "comment",
				TS: c.CreatedAt, Payload: payload,
			})
		}
	}

	sort.SliceStable(events, func(i, j int) bool {
		if events[i].TS != events[j].TS {
			return events[i].TS < events[j].TS
		}
		return events[i].ID < events[j].ID
	})
	return events, ignored, nil
}

// skipComment filters the factory's own voice and bots (level-based
// self-loop guard): their comments/reviews never re-trigger a follow-up.
func skipComment(login string, isBot bool, self string) bool {
	return isBot || self == "" || login == self
}

// excerpt compresses a comment body for the inbox payload: single-line,
// bounded.
func excerpt(body string) string {
	body = strings.ReplaceAll(body, "\n", " ")
	if r := []rune(body); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return body
}

// followupFor maps a detected transition to the existing CLI entry
// point it dispatches (task 3.2: spawn existing entry points only —
// the watch command itself performs no GitHub writes; argv[0] is the
// CLI verb, the same shapes the board's allowlist table pins). nil
// means queued-only: the message still reaches the agent at session
// start, but no workflow is spawned.
func followupFor(target string, ev liveEvent) []string {
	switch ev.Kind {
	case "comment":
		if ev.PR != "" {
			return []string{"review", target, ev.PR}
		}
		return []string{"triage", target, ev.Issue}
	case "label":
		return []string{"triage", target, ev.Issue}
	case "verdict":
		// ID shape verdict:<pr>:<state>:<submittedAt> — the GitHub state
		// sits between pr and timestamp.
		if strings.Contains(ev.ID, ":CHANGES_REQUESTED:") {
			return []string{"implement", target, ev.Issue}
		}
		return nil // approve: humans merge; nothing for us to spawn
	}
	return nil
}

// labelState is one issue label's latest recorded level: label ->
// "present" | "none".
type labelState map[string]string

// recordedLabelState scans a journal for its kind=label entries of this
// issue and returns each tracked label's latest recorded to-state
// (append-only history, newest entry wins).
func recordedLabelState(entries []journal.Entry, issue string) labelState {
	st := labelState{}
	suffix := ":issue" + issue
	for _, e := range entries {
		// Any entry carrying a label-shaped source ID for this issue
		// records that level (spawned or queued-only) — the ID shape is
		// the discriminator, not the entry kind.
		if !strings.HasSuffix(e.EventID, suffix) || !strings.HasPrefix(e.EventID, "label:") {
			continue
		}
		mid := strings.TrimSuffix(strings.TrimPrefix(e.EventID, "label:"), suffix)
		// mid = "<label>:<from>:<to>"; from/to ∈ {present,none} and are
		// peeled from the right, because labels themselves contain
		// colons (factory:ready).
		to, rest, ok := peelState(mid)
		if !ok {
			continue
		}
		_, label, ok := peelState(rest)
		if !ok {
			continue
		}
		st[label] = to
	}
	return st
}

// peelState removes a trailing ":present" or ":none" token.
func peelState(s string) (state, rest string, ok bool) {
	if strings.HasSuffix(s, ":present") {
		return "present", strings.TrimSuffix(s, ":present"), true
	}
	if strings.HasSuffix(s, ":none") {
		return "none", strings.TrimSuffix(s, ":none"), true
	}
	return "", s, false
}

// journalEmpty reports whether the issue's journal has no complete
// entries yet — the baseline test: a first-ever observation records
// state without spawning (a factory that never saw this issue cannot
// claim something was missed).
func journalEmpty(target, issue string) (bool, error) {
	log, err := journal.Open(journal.StateDir(target), issue)
	if err != nil {
		return false, err
	}
	entries, _, err := log.Replay()
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// reconcileTarget runs one target's repo pass: fetch the live level,
// diff it against the journal, write-ahead each new event into the
// inbox, and dispatch follow-ups for the transitions that warrant one
// (spec: detection writes ahead of dispatch). The pass is strictly
// sequential — one writer per journal/inbox file (design D4).
func reconcileTarget(s *shardState, self string, lim *tokenBucket) {
	s.phase = "fetch"
	events, ignored, err := fetchLiveEvents(s.target, self, lim)
	if err != nil {
		s.err = err
		return
	}
	s.events = len(events)
	s.ignored = ignored

	baseline := map[string]bool{}
	for _, ev := range events {
		if ev.Issue == "" {
			s.ignored++
			continue
		}
		s.phase = "dispatch"
		if _, seen := baseline[ev.Issue]; !seen {
			empty, err := journalEmpty(s.target, ev.Issue)
			if err != nil {
				s.err = err
				return
			}
			baseline[ev.Issue] = empty
		}
		msg := journal.Message{EventID: ev.ID, Kind: ev.Kind, Payload: ev.Payload}

		// Baseline (first observation of an issue the factory has never
		// journaled): record the level, queue the message, spawn nothing.
		if baseline[ev.Issue] {
			recorded, err := recordEvent(s.target, ev.Issue, msg)
			if err != nil {
				s.err = err
				return
			}
			if recorded {
				s.queued++
			}
			continue
		}

		if argv := followupFor(s.target, ev); argv != nil {
			spawned, err := writeAheadSpawn(s.target, ev.Issue, msg, argv)
			if err != nil {
				s.err = err
				return
			}
			if spawned {
				s.queued++
				s.spawned++
			}
			continue
		}
		recorded, err := recordEvent(s.target, ev.Issue, msg)
		if err != nil {
			s.err = err
			return
		}
		if recorded {
			s.queued++
		}
	}
}

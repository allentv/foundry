package watchdog

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// round is one journal verdict entry in replay order.
type round struct {
	seq     uint64
	ts      time.Time
	pr      string
	sha     string
	verdict string
	payload json.RawMessage
}

// parseRound validates one kind="verdict" entry against the documented
// source event vocabulary (verdict:<pr>:<gh-review-state>:<submittedAt>,
// payload {verdict, pr, sha}) and decodes it. Anything that does not
// parse makes the whole loop check fail closed rather than silently
// narrowing it.
func parseRound(e journal.Entry, ts time.Time) (round, error) {
	var p struct {
		Verdict string `json:"verdict"`
		PR      string `json:"pr"`
		SHA     string `json:"sha"`
	}
	if err := json.Unmarshal(e.Payload, &p); err != nil || p.Verdict == "" || p.PR == "" {
		return round{}, fmt.Errorf("verdict entry seq=%d has malformed payload %s",
			e.Seq, clip(string(e.Payload), 200))
	}
	// Event ID: verdict:<pr>:<gh-review-state>:<submittedAt> — one ID
	// per review INSTANCE, so same-verdict rounds at one sha stay
	// countable (dedupe by source event would collapse them otherwise).
	parts := strings.SplitN(e.EventID, ":", 4)
	if len(parts) != 4 || parts[0] != "verdict" || parts[1] == "" || parts[3] == "" {
		return round{}, fmt.Errorf("verdict entry seq=%d has malformed event_id %q",
			e.Seq, e.EventID)
	}
	if parts[1] != p.PR {
		return round{}, fmt.Errorf(
			"verdict entry seq=%d event_id pr %q disagrees with payload pr %q",
			e.Seq, parts[1], p.PR)
	}
	state, known := reviewState[p.Verdict]
	if !known || state != parts[2] {
		return round{}, fmt.Errorf(
			"verdict entry seq=%d event_id state %q disagrees with payload verdict %q",
			e.Seq, parts[2], p.Verdict)
	}
	return round{
		seq:     e.Seq,
		ts:      ts,
		pr:      parts[1],
		sha:     p.SHA,
		verdict: p.Verdict,
		payload: e.Payload,
	}, nil
}

// reviewState mirrors the reconciler's verdict vocabulary: the GitHub
// review state that produces each canonical verdict round.
var reviewState = map[string]string{
	"approve":         "APPROVED",
	"request_changes": "CHANGES_REQUESTED",
}

// nackDecision returns a KindNackLoop decision when the trailing run of
// identical verdicts with no intervening worktree commit reaches
// cfg.RoundCap, nil when the loop is below cap or absent, and an error
// when the commit evidence cannot be read (fail closed).
//
// Episode ID: "nack:<issue>:<verdict>:<firstSeq>:<rounds>". firstSeq
// pins the loop's identity — an intervening push or verdict change ends
// a run, so a loop that later restarts starts at a new journal sequence
// and is a new episode — while rounds grows only when the same loop is
// observed again: repeated passes over an unchanged loop recompute the
// identical key and dedupe to zero decisions, and one more round is a
// fresh observation of the ongoing loop earning an updated comment.
// Every input is journal data, so the key is stable across passes.
func nackDecision(cfg Config, st claimState, wtPath, issue string) (*Escalation, error) {
	if len(st.rounds) < cfg.RoundCap {
		return nil, nil // cannot reach the cap, however runs split
	}
	commits, err := commitTimesSince(wtPath, st.rounds[0].ts)
	if err != nil {
		return nil, err
	}
	runStart := 0
	for i := 1; i < len(st.rounds); i++ {
		prev, cur := st.rounds[i-1], st.rounds[i]
		if prev.verdict != cur.verdict || prev.pr != cur.pr ||
			commitsBetween(commits, prev.ts, cur.ts) {
			runStart = i
		}
	}
	run := st.rounds[runStart:]
	if len(run) < cfg.RoundCap {
		return nil, nil
	}

	evidence := make([]string, 0, len(run)+1)
	for i, r := range run {
		evidence = append(evidence, fmt.Sprintf(
			"round %d: seq=%d ts=%s pr=%s sha=%s verdict=%s payload=%s",
			i+1, r.seq, r.ts.Format(time.RFC3339Nano), r.pr, r.sha, r.verdict, r.payload))
	}
	evidence = append(evidence, fmt.Sprintf(
		"no worktree commit between the rounds above since seq=%d", run[0].seq))
	return &Escalation{
		Issue:     issue,
		EpisodeID: fmt.Sprintf("nack:%s:%s:%d:%d", issue, run[0].verdict, run[0].seq, len(run)),
		Kind:      KindNackLoop,
		Reason: fmt.Sprintf("verdict %q repeated for %d consecutive rounds (cap %d) with no push between rounds",
			run[0].verdict, len(run), cfg.RoundCap),
		Evidence: evidence,
	}, nil
}

// commitTimesSince lists worktree commit timestamps newer than since
// (local git only). A push between rounds shows up as a commit whose
// timestamp falls between two verdict timestamps.
func commitTimesSince(wtPath string, since time.Time) ([]time.Time, error) {
	out, err := execx.Capture("", "git", "-C", wtPath, "log",
		"--format=%cI", "--since="+since.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("worktree git log --since: %w", err)
	}
	var times []time.Time
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		ts, err := time.Parse(time.RFC3339, line)
		if err != nil {
			return nil, fmt.Errorf("worktree commit date %q: %w", line, err)
		}
		times = append(times, ts)
	}
	return times, nil
}

// commitsBetween reports a worktree commit landing after from and at or
// before to — i.e. a push between the two rounds.
func commitsBetween(commits []time.Time, from, to time.Time) bool {
	for _, c := range commits {
		if c.After(from) && !c.After(to) {
			return true
		}
	}
	return false
}

// clip bounds corrupt-record excerpts in evaluation-error reasons.
func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

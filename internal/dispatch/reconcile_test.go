package dispatch

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/allentv/foundry/internal/journal"
)

// Fixture failure shapes (message text matters: ghCapture's backoff
// keys on 403/rate-limit).
func errUnexpectedBinary(c call) error { return errors.New(c.name + ": not found") }
func errNoCredential() error           { return errors.New("gh: auth login to use the GitHub API") }
func errFetchBoom() error              { return errors.New("gh: could not resolve to a PullRequest") }
func errUnexpectedArgs(k string) error { return errors.New("gh: unexpected args: " + k) }

// fixtureSelf is the authenticated identity in the canned gh fixtures:
// the factory's own voice, which must be filtered.
const fixtureSelf = "factorybot"

const (
	fixturePRList = `[{"number":1,"headRefName":"foundry/issue-9","headRefOid":"abc123",` +
		`"isDraft":false,"updatedAt":"2026-12-29T01:00:00Z","labels":[{"name":"factory:review"}]}]`
	fixtureIssue56 = `[{"number":5,"updatedAt":"2026-12-29T02:00:00Z",` +
		`"labels":[{"name":"factory"},{"name":"factory:ready"}]},` +
		`{"number":6,"updatedAt":"2026-12-29T02:00:00Z","labels":[{"name":"factory"}]}]`
)

// ghFixture answers the pass's read-only gh queries from canned JSON.
type ghFixture struct {
	self      string
	prList    string
	prView    string // body for pr 1
	issueList string
	issueView map[string]string // issue number -> body
	// failPrList marks targets whose pr list query errors (isolation test).
	failPrList map[string]bool
}

// respond answers one captured command: gh queries from the fixture,
// anything else rejected (compose with git forwarding in tests that
// also need real git through a swapped seam).
func (f *ghFixture) respond(c call) (string, error) {
	if c.name != "gh" {
		return "", errUnexpectedBinary(c)
	}
	key := strings.Join(c.args, " ")
	switch {
	case key == "api user --jq .login":
		if f.self == "" {
			return "", errNoCredential()
		}
		return f.self, nil
	case strings.HasPrefix(key, "pr list "):
		if f.failPrList[c.dir] {
			// A generic fetch failure (NOT rate-limit text: that
			// legitimately backs off the shared limiter for 30s,
			// which belongs in its own unit test, not here).
			return "", errFetchBoom()
		}
		return f.prList, nil
	case strings.HasPrefix(key, "pr view "):
		return f.prView, nil
	case strings.HasPrefix(key, "issue list "):
		return f.issueList, nil
	case strings.HasPrefix(key, "issue view "):
		n := strings.TrimSuffix(strings.TrimPrefix(key, "issue view "), " --json comments")
		return f.issueView[n], nil
	}
	return "", errUnexpectedArgs(key)
}

// swap installs the fixture over the execx capture seam; the returned
// slice records every command for assertions.
func (f *ghFixture) swap(t *testing.T) *[]call {
	t.Helper()
	return swapSeam(t, nil, f.respond)
}

// seedHistory gives an issue journal history so it is past baseline
// (a factory that ran before), and pre-consumes the named comment
// events so their journal delivery is consistent with the inbox.
func seedHistory(t *testing.T, target, issue string, consumed ...string) {
	t.Helper()
	state := journal.StateDir(target)
	l, err := journal.Open(state, issue)
	if err != nil {
		t.Fatal(err)
	}
	ib, err := journal.OpenInbox(state, issue)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range consumed {
		if _, err := l.Append("comment", id, nil); err != nil {
			t.Fatal(err)
		}
		m := journal.Message{EventID: id, Kind: "comment"}
		if err := ib.Write(m); err != nil {
			t.Fatal(err)
		}
		live, _, err := ib.Drain()
		if err != nil || len(live) != 1 {
			t.Fatalf("drain during seed: %v %d", err, len(live))
		}
		if err := ib.Consume(live[0]); err != nil {
			t.Fatal(err)
		}
	}
	if len(consumed) == 0 {
		// Non-empty history without messages: one intent entry.
		if _, err := l.Append("intent", "", "seeded"); err != nil {
			t.Fatal(err)
		}
	}
}

// journalEntries returns the issue's journal entries in order.
func journalEntries(t *testing.T, target, issue string) []journal.Entry {
	t.Helper()
	l, err := journal.Open(journal.StateDir(target), issue)
	if err != nil {
		t.Fatal(err)
	}
	entries, quarantined, err := l.Replay()
	if err != nil {
		t.Fatal(err)
	}
	if len(quarantined) != 0 {
		t.Fatalf("unexpected quarantine: %+v", quarantined)
	}
	return entries
}

// inboxLive returns the issue's unconsumed messages in drain order.
func inboxLive(t *testing.T, target, issue string) []journal.Message {
	t.Helper()
	ib, err := journal.OpenInbox(journal.StateDir(target), issue)
	if err != nil {
		t.Fatal(err)
	}
	live, quarantined, err := ib.Drain()
	if err != nil || len(quarantined) != 0 {
		t.Fatalf("drain: %v %+v", err, quarantined)
	}
	return live
}

// Task 3.1: events missed during downtime are both enqueued on the
// first pass after restart, in arrival order; the previously recorded
// comment is not re-offered and the factory's own comment is filtered.
// Runs in a synctest bubble — no wall-clock dependence.
func TestReconcileDowntimeEventsInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		seedHistory(t, target, "9", "comment:https://x/c0")

		fx := &ghFixture{
			self:   fixtureSelf,
			prList: fixturePRList,
			prView: `{"comments":[
				{"author":{"login":"human"},"body":"second","createdAt":"2026-12-29T00:50:00Z","url":"https://x/c2"},
				{"author":{"login":"factorybot"},"body":"mine","createdAt":"2026-12-29T00:45:00Z","url":"https://x/cs"},
				{"author":{"login":"human"},"body":"first","createdAt":"2026-12-29T00:40:00Z","url":"https://x/c1"},
				{"author":{"login":"human"},"body":"old","createdAt":"2026-12-29T00:30:00Z","url":"https://x/c0"}
			],"reviews":[]}`,
			issueList: `[]`,
		}
		fx.swap(t)
		starts := swapStart(t, nil)

		s := &shardState{target: target}
		reconcileTarget(s, fixtureSelf, newTokenBucket(100, 100))
		if s.err != nil {
			t.Fatalf("pass failed: %v", s.err)
		}
		// Four observable comments; the self-authored one never becomes
		// an event (filtered at fetch), so events=4 (c0,c1,cs,c2 minus
		// cs is filtered pre-count... c0,c1,c2 + cs counted? cs never
		// appended → events=3? see assertion below.
		if s.events != 3 {
			t.Errorf("events = %d, want 3 (self comment filtered at fetch)", s.events)
		}
		if s.spawned != 2 || s.queued != 2 {
			t.Errorf("spawned=%d queued=%d, want 2/2 (c1, c2)", s.spawned, s.queued)
		}
		if len(*starts) != 2 {
			t.Fatalf("start calls = %d, want 2", len(*starts))
		}
		for _, st := range *starts {
			// The review entry point takes the PR number, not the issue.
			if len(st.argv) != 3 || st.argv[0] != "review" || st.argv[1] != target || st.argv[2] != "1" {
				t.Errorf("follow-up argv = %v, want [review %s 1]", st.argv, target)
			}
		}

		// Enqueue order = arrival order: journal delivery of c1 before c2.
		entries := journalEntries(t, target, "9")
		var delivered []string
		for _, e := range entries {
			if strings.HasPrefix(e.EventID, "comment:") {
				delivered = append(delivered, e.EventID)
			}
		}
		want := []string{
			"comment:https://x/c0", // seeded history
			"comment:https://x/c1",
			"comment:https://x/c2",
		}
		if strings.Join(delivered, ",") != strings.Join(want, ",") {
			t.Errorf("delivered order = %v, want %v", delivered, want)
		}

		// Exactly the two new messages are unconsumed (set-wise; the
		// virtual clock pins message timestamps, so order is proven by
		// the journal above, not by drain order).
		live := inboxLive(t, target, "9")
		got := map[string]bool{}
		for _, m := range live {
			got[m.EventID] = true
		}
		if len(live) != 2 || !got["comment:https://x/c1"] || !got["comment:https://x/c2"] {
			t.Errorf("unconsumed = %+v, want exactly c1 and c2", live)
		}
	})
}

// Task 3.1: first-ever observation of an issue the factory never
// journaled records the baseline without spawning anything.
func TestReconcileBaselineRecordsWithoutSpawning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		fx := &ghFixture{
			self:   fixtureSelf,
			prList: fixturePRList,
			prView: `{"comments":[
				{"author":{"login":"human"},"body":"a","createdAt":"2026-12-29T00:10:00Z","url":"https://x/b1"},
				{"author":{"login":"human"},"body":"b","createdAt":"2026-12-29T00:11:00Z","url":"https://x/b2"}
			],"reviews":[]}`,
			issueList: `[]`,
		}
		fx.swap(t)
		starts := swapStart(t, nil)

		s := &shardState{target: target}
		reconcileTarget(s, fixtureSelf, newTokenBucket(100, 100))
		if s.err != nil {
			t.Fatalf("pass failed: %v", s.err)
		}
		if s.queued != 2 || s.spawned != 0 {
			t.Errorf("queued=%d spawned=%d, want 2/0 (baseline never spawns)", s.queued, s.spawned)
		}
		if len(*starts) != 0 {
			t.Errorf("baseline spawned: %+v", (*starts)[0])
		}
		entries := journalEntries(t, target, "9")
		if len(entries) != 2 || entries[0].EventID != "comment:https://x/b1" ||
			entries[1].EventID != "comment:https://x/b2" {
			t.Errorf("baseline journal = %+v, want two comment entries in order", entries)
		}
		if len(inboxLive(t, target, "9")) != 2 {
			t.Error("baseline messages not queued")
		}
	})
}

// Task 3.1: level-based label diff — an addition on a journaled issue
// spawns retriage; a removal synthesizes its own transition; a fresh
// issue's labels are baseline.
func TestReconcileLabelTransitions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		seedHistory(t, target, "5") // issue 5: history, live adds factory:ready
		seedHistory(t, target, "6") // issue 6: history records ready present, live removed it
		// issue 7: never journaled — first observation is baseline.
		l6, err := journal.Open(journal.StateDir(target), "6")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l6.Append("label", "label:factory:ready:none:present:issue6",
			map[string]string{"label": "factory:ready", "from": "none", "to": "present"}); err != nil {
			t.Fatal(err)
		}

		fx := &ghFixture{
			self:   fixtureSelf,
			prList: `[]`,
			issueList: `[{"number":5,"updatedAt":"2026-12-29T02:00:00Z","labels":[{"name":"factory"},{"name":"factory:ready"}]},` +
				`{"number":6,"updatedAt":"2026-12-29T02:01:00Z","labels":[{"name":"factory"}]},` +
				`{"number":7,"updatedAt":"2026-12-29T02:02:00Z","labels":[{"name":"factory"},{"name":"factory:ready"}]}]`,
			issueView: map[string]string{
				"5": `{"comments":[]}`, "6": `{"comments":[]}`, "7": `{"comments":[]}`,
			},
		}
		fx.swap(t)
		starts := swapStart(t, nil)

		s := &shardState{target: target}
		reconcileTarget(s, fixtureSelf, newTokenBucket(100, 100))
		if s.err != nil {
			t.Fatalf("pass failed: %v", s.err)
		}
		// issue 5: addition -> triage; issue 6: removal -> triage;
		// issue 7: baseline record, no spawn.
		if s.spawned != 2 || s.queued != 3 {
			t.Errorf("spawned=%d queued=%d, want 2/3", s.spawned, s.queued)
		}
		if len(*starts) != 2 {
			t.Fatalf("starts = %+v, want 2 triage spawns", *starts)
		}
		spawnedFor := map[string]bool{}
		for _, st := range *starts {
			if len(st.argv) != 3 || st.argv[0] != "triage" {
				t.Errorf("argv = %v, want triage", st.argv)
				continue
			}
			spawnedFor[st.argv[2]] = true
		}
		if !spawnedFor["5"] || !spawnedFor["6"] {
			t.Errorf("triage targets = %v, want issues 5 and 6", spawnedFor)
		}
		// The transitions are recorded with shape-stable IDs.
		e5 := journalEntries(t, target, "5")
		if !hasEvent(e5, "label:factory:ready:none:present:issue5") {
			t.Errorf("issue 5 journal missing addition: %+v", e5)
		}
		e6 := journalEntries(t, target, "6")
		if !hasEvent(e6, "label:factory:ready:present:none:issue6") {
			t.Errorf("issue 6 journal missing removal: %+v", e6)
		}
		// Baseline issue 7: recorded without a spawn (its entry carries
		// no argv — queued-only).
		e7 := journalEntries(t, target, "7")
		if !hasEvent(e7, "label:factory:ready:none:present:issue7") {
			t.Errorf("issue 7 journal missing baseline: %+v", e7)
		}
		for _, e := range e7 {
			if e.EventID == "label:factory:ready:none:present:issue7" &&
				strings.Contains(string(e.Payload), `"argv"`) {
				t.Errorf("baseline must not spawn: %s", e.Payload)
			}
		}
	})
}

// hasEvent reports whether entries carry the source event ID.
func hasEvent(entries []journal.Entry, id string) bool {
	for _, e := range entries {
		if e.EventID == id {
			return true
		}
	}
	return false
}

// Task 3.1/4.2 evidence: every human review becomes a distinct
// verdict entry with payload {verdict, pr, sha} — two same-verdict
// rounds at one sha stay countable (dedupe is per review instance),
// approve is queued-only, changes-requested spawns rework.
func TestReconcileVerdictRoundsRecorded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		seedHistory(t, target, "9")

		fx := &ghFixture{
			self:   fixtureSelf,
			prList: fixturePRList,
			prView: `{"comments":[],"reviews":[
				{"author":{"login":"maintainer"},"state":"CHANGES_REQUESTED","submittedAt":"2026-12-29T01:00:00Z","commitRef":"abc123"},
				{"author":{"login":"maintainer"},"state":"CHANGES_REQUESTED","submittedAt":"2026-12-29T01:10:00Z","commitRef":"abc123"},
				{"author":{"login":"maintainer"},"state":"APPROVED","submittedAt":"2026-12-29T01:20:00Z","commitRef":"abc123"}
			]}`,
			issueList: `[]`,
		}
		fx.swap(t)
		starts := swapStart(t, nil)

		s := &shardState{target: target}
		reconcileTarget(s, fixtureSelf, newTokenBucket(100, 100))
		if s.err != nil {
			t.Fatalf("pass failed: %v", s.err)
		}
		// Two request_changes spawn implement; approve is queued-only.
		if s.spawned != 2 || s.queued != 3 {
			t.Errorf("spawned=%d queued=%d, want 2/3", s.spawned, s.queued)
		}
		for _, st := range *starts {
			if st.argv[0] != "implement" || st.argv[2] != "9" {
				t.Errorf("argv = %v, want implement <target> 9", st.argv)
			}
		}
		// All three rounds journaled as kind=verdict with round payload.
		var rounds []map[string]any
		for _, e := range journalEntries(t, target, "9") {
			if e.Kind != "verdict" {
				continue
			}
			var p map[string]any
			if err := json.Unmarshal(e.Payload, &p); err != nil {
				t.Fatalf("verdict payload: %v", err)
			}
			rounds = append(rounds, p)
		}
		if len(rounds) != 3 {
			t.Fatalf("verdict rounds = %d, want 3 (dedupe is per review instance)", len(rounds))
		}
		wantVerdicts := []string{"request_changes", "request_changes", "approve"}
		for i, p := range rounds {
			if p["verdict"] != wantVerdicts[i] || p["pr"] != "1" || p["sha"] != "abc123" {
				t.Errorf("round %d payload = %v, want verdict=%s pr=1 sha=abc123",
					i, p, wantVerdicts[i])
			}
		}
	})
}

// Task 3.3 (rate): one pass is one rate-bounded tick — gh queries draw
// tokens from the shared limiter, so elapsed bubble time proves the
// budget is enforced (no tight loops, one GitHub budget).
func TestPassIsRateBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		seedHistory(t, target, "9")
		fx := &ghFixture{
			self:      fixtureSelf,
			prList:    fixturePRList,
			prView:    `{"comments":[],"reviews":[]}`,
			issueList: `[]`,
		}
		fx.swap(t)
		swapStart(t, nil)

		lim := newTokenBucket(10, 1) // one token, refill 10/s
		start := time.Now()
		s := &shardState{target: target}
		reconcileTarget(s, fixtureSelf, lim)
		if s.err != nil {
			t.Fatalf("pass failed: %v", s.err)
		}
		// Queries: pr list, pr view, issue list = 3; first is free,
		// the rest wait ~100ms each.
		elapsed := time.Since(start)
		if elapsed < 150*time.Millisecond {
			t.Errorf("elapsed = %v, want >= ~200ms of rate limiting", elapsed)
		}
	})
}

// Task 3.3 (rate): a rate-limit answer backs off the SHARED limiter —
// the next worker's query waits out the hold.
func TestRateLimitBacksOffSharedLimiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim := newTokenBucket(100, 1)
		lim.Wait() // consume the burst
		lim.Backoff(2 * time.Second)
		start := time.Now()
		lim.Wait()
		elapsed := time.Since(start)
		if elapsed < 2*time.Second {
			t.Errorf("elapsed = %v, want >= 2s shared hold", elapsed)
		}
	})
}

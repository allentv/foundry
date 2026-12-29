package watchdog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// testNow is the clock every test injects through Config.Now, and the
// epoch every fixture timestamp derives from: absolute times throughout,
// so no test depends on the wall clock and none sleeps.
var testNow = time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)

// testConfig pins the evaluation clock to testNow; roundCap 0 exercises
// the default (3).
func testConfig(roundCap int) Config {
	return Config{RoundCap: roundCap, Now: func() time.Time { return testNow }}
}

// fixture is a claimed issue: a git target with the sibling state dir,
// a worktree at <state>/worktrees/job-<issue>, and a lease at
// <state>/jobs/<issue>.base. The lease starts pinned to the (old) base
// commit so fixtures lean stale; tests touch what they need.
type fixture struct {
	stateDir string
	wt       string
	lease    string
}

func newFixture(t *testing.T, issue string, baseCommit time.Time) fixture {
	t.Helper()
	target := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	setCommitDates(t, baseCommit)
	if _, err := execx.Capture("", "git", "init", "-q", target); err != nil {
		t.Fatalf("git init: %v", err)
	}
	gitRun(t, target, "commit", "--allow-empty", "-m", "base")
	sha := gitRun(t, target, "rev-parse", "HEAD")

	stateDir := target + "-foundry"
	if err := os.MkdirAll(filepath.Join(stateDir, "jobs"), 0o755); err != nil {
		t.Fatalf("mkdir jobs: %v", err)
	}
	wt := filepath.Join(stateDir, "worktrees", "job-"+issue)
	gitRun(t, target, "worktree", "add", "-b", "foundry/issue-"+issue, wt, sha)

	lease := filepath.Join(stateDir, "jobs", issue+".base")
	if err := os.WriteFile(lease, []byte(sha+"\n"), 0o644); err != nil {
		t.Fatalf("write lease: %v", err)
	}
	touch(t, lease, baseCommit)
	return fixture{stateDir: stateDir, wt: wt, lease: lease}
}

// gitRun runs git through the default execx seam (the real binary),
// with signing disabled so fixtures behave on any developer machine.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "commit.gpgsign=false"}, args...)
	out, err := execx.Capture(dir, "git", full...)
	if err != nil {
		t.Fatalf("git %s (dir=%q): %v", strings.Join(args, " "), dir, err)
	}
	return out
}

func setCommitDates(t *testing.T, at time.Time) {
	t.Setenv("GIT_COMMITTER_DATE", at.Format("2006-01-02T15:04:05+00:00"))
	t.Setenv("GIT_AUTHOR_DATE", at.Format("2006-01-02T15:04:05+00:00"))
}

// wtCommit adds an empty commit to the claimed branch at a controlled
// time — it writes only into the sibling state dir's worktree, never
// the target checkout.
func wtCommit(t *testing.T, wt string, at time.Time) {
	t.Helper()
	setCommitDates(t, at)
	gitRun(t, wt, "commit", "--allow-empty", "-m", "change "+at.Format(time.RFC3339))
}

func touch(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func testEntry(seq uint64, ts time.Time, kind, eventID, payload string) journal.Entry {
	return journal.Entry{
		Seq:     seq,
		TS:      ts.Format(time.RFC3339Nano),
		Kind:    kind,
		EventID: eventID,
		Payload: json.RawMessage(payload),
	}
}

func verdictEntry(seq uint64, ts time.Time, pr, sha, verdict string) journal.Entry {
	payload := fmt.Sprintf(`{"verdict":%q,"pr":%q,"sha":%q}`, verdict, pr, sha)
	// Reconciler ID shape: verdict:<pr>:<gh-review-state>:<submittedAt>,
	// one ID per review instance.
	state := reviewState[verdict]
	if state == "" {
		state = verdict
	}
	id := fmt.Sprintf("verdict:%s:%s:%s", pr, state, ts.Format(time.RFC3339Nano))
	return testEntry(seq, ts, "verdict", id, payload)
}

// writeJournal materializes journal entries with controlled timestamps
// and pins the log's mtime, standing in for history an applier or agent
// wrote earlier.
func writeJournal(t *testing.T, stateDir, issue string, mtime time.Time, entries ...journal.Entry) {
	t.Helper()
	dir := filepath.Join(stateDir, "journal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir journal: %v", err)
	}
	var b strings.Builder
	for _, e := range entries {
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatalf("marshal journal entry: %v", err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	p := filepath.Join(dir, issue+".log")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write journal: %v", err)
	}
	touch(t, p, mtime)
}

// Spec run-watchdog, "Watchdog runs twice on the same stale claim":
// without a recorded escalation the pass yields exactly one decision,
// keyed by a deterministic episode; with that escalation in the journal
// the second pass over the identical state yields zero decisions —
// the applier therefore produces exactly one escalation comment.
func TestStaleClaimEpisodeIdempotent(t *testing.T) {
	f := newFixture(t, "12", testNow.Add(-30*time.Hour))
	touch(t, f.lease, testNow.Add(-3*time.Hour))

	first := Evaluate(testConfig(0), f.stateDir)
	if len(first) != 1 {
		t.Fatalf("without a recorded escalation want exactly one decision, got %d: %+v", len(first), first)
	}
	d := first[0]
	if d.Kind != KindStale {
		t.Errorf("Kind = %q, want %q", d.Kind, KindStale)
	}
	if d.Issue != "12" {
		t.Errorf("Issue = %q, want 12", d.Issue)
	}
	wantEpisode := fmt.Sprintf("stale:12:%d", testNow.Add(-3*time.Hour).Unix())
	if d.EpisodeID != wantEpisode {
		t.Errorf("EpisodeID = %q, want %q", d.EpisodeID, wantEpisode)
	}
	if !strings.Contains(d.Reason, "no progress") {
		t.Errorf("Reason = %q, want a no-progress summary", d.Reason)
	}
	if strings.Contains(d.Reason, "evaluation error") {
		t.Errorf("Reason = %q: a healthy-path stale decision must not report an evaluation error", d.Reason)
	}
	if !strings.Contains(strings.Join(d.Evidence, "\n"), "lease mtime") {
		t.Errorf("Evidence = %+v, want it to cite the lease mtime", d.Evidence)
	}

	// The applier records the escalation; the second pass over the
	// unchanged stale state must be quiet.
	writeJournal(t, f.stateDir, "12", testNow.Add(-3*time.Hour),
		testEntry(1, testNow.Add(-3*time.Hour), "escalation", EscalationEventID(d.EpisodeID), "{}"))
	second := Evaluate(testConfig(0), f.stateDir)
	if len(second) != 0 {
		t.Fatalf("escalation already recorded: want zero decisions, got %d: %+v", len(second), second)
	}
}

// Spec run-watchdog, "Active claim is untouched": progress just inside
// the TTL — from a lease touch, a journal write's mtime, a parsed
// journal entry timestamp, or a worktree commit — yields no decisions.
func TestActiveClaimUntouched(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, f fixture)
	}{
		{"lease touch inside TTL", func(t *testing.T, f fixture) {
			touch(t, f.lease, testNow.Add(-time.Hour))
		}},
		{"journal mtime inside TTL", func(t *testing.T, f fixture) {
			writeJournal(t, f.stateDir, "12", testNow.Add(-time.Hour),
				testEntry(1, testNow.Add(-5*time.Hour), "intent", "", "{}"))
		}},
		{"journal entry timestamp inside TTL", func(t *testing.T, f fixture) {
			writeJournal(t, f.stateDir, "12", testNow.Add(-19*time.Hour),
				testEntry(1, testNow.Add(-time.Hour), "intent", "", "{}"))
		}},
		{"worktree commit inside TTL", func(t *testing.T, f fixture) {
			wtCommit(t, f.wt, testNow.Add(-time.Hour))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, "12", testNow.Add(-30*time.Hour))
			tc.setup(t, f)
			if decs := Evaluate(testConfig(0), f.stateDir); len(decs) != 0 {
				t.Fatalf("active claim must be untouched, got %d decisions: %+v", len(decs), decs)
			}
		})
	}
}

// Spec run-watchdog, "Evaluation error parks, not proceeds": corrupt
// lease state comes back as one KindStale decision with an
// evaluation-error reason (never an error return a caller could read as
// healthy), and it too dedupes against its recorded escalation.
func TestCorruptLeaseFailsClosed(t *testing.T) {
	f := newFixture(t, "12", testNow.Add(-30*time.Hour))
	if err := os.WriteFile(f.lease, []byte("not-a-sha\n"), 0o644); err != nil {
		t.Fatalf("corrupt lease: %v", err)
	}
	touch(t, f.lease, testNow.Add(-3*time.Hour))

	decs := Evaluate(testConfig(0), f.stateDir)
	if len(decs) != 1 {
		t.Fatalf("want exactly one fail-closed decision, got %d: %+v", len(decs), decs)
	}
	d := decs[0]
	if d.Kind != KindStale {
		t.Errorf("Kind = %q, want %q", d.Kind, KindStale)
	}
	if d.Issue != "12" {
		t.Errorf("Issue = %q, want 12", d.Issue)
	}
	if !strings.HasPrefix(d.Reason, "evaluation error:") || !strings.Contains(d.Reason, "invalid claim sha") {
		t.Errorf("Reason = %q, want an evaluation-error explanation naming the corrupt lease", d.Reason)
	}
	wantEpisode := fmt.Sprintf("stale:12:%d", testNow.Add(-3*time.Hour).Unix())
	if d.EpisodeID != wantEpisode {
		t.Errorf("EpisodeID = %q, want lease-keyed %q", d.EpisodeID, wantEpisode)
	}

	writeJournal(t, f.stateDir, "12", testNow.Add(-3*time.Hour),
		testEntry(1, testNow.Add(-3*time.Hour), "escalation", EscalationEventID(d.EpisodeID), "{}"))
	if decs := Evaluate(testConfig(0), f.stateDir); len(decs) != 0 {
		t.Fatalf("escalation already recorded: want zero decisions, got %d: %+v", len(decs), decs)
	}
}

// A jobs directory that exists but cannot be read is a target-level
// evaluation failure: one fail-closed decision with an empty Issue for
// the applier to surface, never an empty (reads-as-healthy) result.
func TestUnlistableClaimsFailClosed(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "repo-foundry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "jobs"), []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("seed jobs file: %v", err)
	}
	decs := Evaluate(testConfig(0), stateDir)
	if len(decs) != 1 {
		t.Fatalf("want exactly one fail-closed decision, got %d: %+v", len(decs), decs)
	}
	d := decs[0]
	if d.Issue != "" {
		t.Errorf("Issue = %q, want empty (target-level failure)", d.Issue)
	}
	if !strings.HasPrefix(d.Reason, "evaluation error:") || !strings.Contains(d.Reason, "cannot list claims") {
		t.Errorf("Reason = %q, want an evaluation-error listing failure", d.Reason)
	}
}

// Task 4.2: RoundCap identical verdicts with no push between rounds
// parks with the full round history as evidence (lines cite journal
// seqs), and the recorded escalation makes the next pass quiet.
func TestNackLoopParksAtCapWithRoundHistory(t *testing.T) {
	f := newFixture(t, "12", testNow.Add(-10*time.Hour))
	wtCommit(t, f.wt, testNow.Add(-6*time.Hour))
	verdict := "request_changes"
	writeJournal(t, f.stateDir, "12", testNow.Add(-time.Hour),
		verdictEntry(1, testNow.Add(-5*time.Hour), "7", "sha1", verdict),
		verdictEntry(2, testNow.Add(-4*time.Hour-50*time.Minute), "7", "sha2", verdict),
		verdictEntry(3, testNow.Add(-4*time.Hour-40*time.Minute), "7", "sha3", verdict))
	touch(t, f.lease, testNow.Add(-time.Hour))

	decs := Evaluate(testConfig(3), f.stateDir)
	if len(decs) != 1 {
		t.Fatalf("want exactly one NACK-loop decision, got %d: %+v", len(decs), decs)
	}
	d := decs[0]
	if d.Kind != KindNackLoop {
		t.Errorf("Kind = %q, want %q", d.Kind, KindNackLoop)
	}
	if d.Issue != "12" {
		t.Errorf("Issue = %q, want 12", d.Issue)
	}
	if want := "nack:12:" + verdict + ":1:3"; d.Evidence == nil || d.EpisodeID != want {
		t.Errorf("EpisodeID = %q, want %q", d.EpisodeID, want)
	}
	if !strings.Contains(d.Reason, "3 consecutive rounds") {
		t.Errorf("Reason = %q, want the round count", d.Reason)
	}
	if len(d.Evidence) < 3 {
		t.Fatalf("Evidence = %+v, want one line per round", d.Evidence)
	}
	for i, wantSeq := range []string{"seq=1", "seq=2", "seq=3"} {
		line := d.Evidence[i]
		if !strings.Contains(line, wantSeq) {
			t.Errorf("Evidence[%d] = %q, want it to cite %s", i, line, wantSeq)
		}
		if !strings.Contains(line, verdict) {
			t.Errorf("Evidence[%d] = %q, want the verdict value", i, line)
		}
	}

	writeJournal(t, f.stateDir, "12", testNow.Add(-time.Hour),
		verdictEntry(1, testNow.Add(-5*time.Hour), "7", "sha1", verdict),
		verdictEntry(2, testNow.Add(-4*time.Hour-50*time.Minute), "7", "sha2", verdict),
		verdictEntry(3, testNow.Add(-4*time.Hour-40*time.Minute), "7", "sha3", verdict),
		testEntry(4, testNow.Add(-time.Hour), "escalation", EscalationEventID(d.EpisodeID), "{}"))
	if decs := Evaluate(testConfig(3), f.stateDir); len(decs) != 0 {
		t.Fatalf("escalation already recorded: want zero decisions, got %d: %+v", len(decs), decs)
	}
}

// Below the configured cap the loop stays quiet — no decision at all.
func TestNackLoopBelowCapStaysQuiet(t *testing.T) {
	f := newFixture(t, "12", testNow.Add(-10*time.Hour))
	wtCommit(t, f.wt, testNow.Add(-6*time.Hour))
	verdict := "request_changes"
	writeJournal(t, f.stateDir, "12", testNow.Add(-time.Hour),
		verdictEntry(1, testNow.Add(-5*time.Hour), "7", "sha1", verdict),
		verdictEntry(2, testNow.Add(-4*time.Hour-50*time.Minute), "7", "sha2", verdict))
	touch(t, f.lease, testNow.Add(-time.Hour))

	if decs := Evaluate(testConfig(3), f.stateDir); len(decs) != 0 {
		t.Fatalf("round cap not reached: want zero decisions, got %d: %+v", len(decs), decs)
	}
}

// A worktree commit landing between two verdicts is a push: it breaks
// the run, so the same three verdicts stay below cap — and a loop that
// reaches the cap after the push is a new episode, keyed by the new
// run's first journal sequence.
func TestNackLoopPushBetweenRoundsResets(t *testing.T) {
	f := newFixture(t, "12", testNow.Add(-10*time.Hour))
	wtCommit(t, f.wt, testNow.Add(-6*time.Hour))
	verdict := "request_changes"
	entry := func(seq uint64, at time.Time, sha string) journal.Entry {
		return verdictEntry(seq, at, "7", sha, verdict)
	}
	writeJournal(t, f.stateDir, "12", testNow.Add(-time.Hour),
		entry(1, testNow.Add(-5*time.Hour), "sha1"),
		entry(2, testNow.Add(-3*time.Hour-50*time.Minute), "sha2"),
		entry(3, testNow.Add(-3*time.Hour-40*time.Minute), "sha3"))
	// Push between rounds 1 and 2: a commit inside that window.
	wtCommit(t, f.wt, testNow.Add(-4*time.Hour))
	touch(t, f.lease, testNow.Add(-time.Hour))

	if decs := Evaluate(testConfig(3), f.stateDir); len(decs) != 0 {
		t.Fatalf("push between rounds must reset the loop: want zero decisions, got %d: %+v", len(decs), decs)
	}

	// The loop restarts after the push and reaches the cap again:
	// a fresh episode pinned to the new run's first sequence.
	writeJournal(t, f.stateDir, "12", testNow.Add(-time.Hour),
		entry(1, testNow.Add(-5*time.Hour), "sha1"),
		entry(2, testNow.Add(-3*time.Hour-50*time.Minute), "sha2"),
		entry(3, testNow.Add(-3*time.Hour-40*time.Minute), "sha3"),
		entry(4, testNow.Add(-3*time.Hour-30*time.Minute), "sha4"))
	decs := Evaluate(testConfig(3), f.stateDir)
	if len(decs) != 1 {
		t.Fatalf("post-push loop at cap: want one decision, got %d: %+v", len(decs), decs)
	}
	d := decs[0]
	if want := "nack:12:" + verdict + ":2:3"; d.EpisodeID != want {
		t.Errorf("EpisodeID = %q, want %q (new run, new episode)", d.EpisodeID, want)
	}
	if !strings.Contains(d.Evidence[0], "round 1: seq=2") {
		t.Errorf("Evidence[0] = %q, want the post-push run to start at seq=2", d.Evidence[0])
	}
}

// Evaluate scans every state dir it is handed, in one pass, with one
// decision set per claim.
func TestEvaluateScansEveryStateDir(t *testing.T) {
	f1 := newFixture(t, "12", testNow.Add(-30*time.Hour))
	f2 := newFixture(t, "13", testNow.Add(-30*time.Hour))
	touch(t, f1.lease, testNow.Add(-3*time.Hour))
	touch(t, f2.lease, testNow.Add(-3*time.Hour))

	decs := Evaluate(testConfig(0), f1.stateDir, f2.stateDir)
	if len(decs) != 2 {
		t.Fatalf("want one decision per stale claim across both targets, got %d: %+v", len(decs), decs)
	}
	issues := map[string]string{decs[0].Issue: decs[0].EpisodeID, decs[1].Issue: decs[1].EpisodeID}
	if len(issues) != 2 {
		t.Fatalf("want distinct issues, got %+v", issues)
	}
	for _, issue := range []string{"12", "13"} {
		want := fmt.Sprintf("stale:%s:%d", issue, testNow.Add(-3*time.Hour).Unix())
		if issues[issue] != want {
			t.Errorf("issue %s episode = %q, want %q", issue, issues[issue], want)
		}
	}
}

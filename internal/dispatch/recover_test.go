package dispatch

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// swapWithGit installs a seam where git goes to the real binaries,
// gh execs are recorded as successes (the park path's label/comment
// mutations), and gh captures go to respond — one swapped process can
// run real claim/git, canned GitHub reads, and recorded escalations.
func swapWithGit(t *testing.T, respond func(c call) (string, error)) *[]call {
	t.Helper()
	realExec, realCapture := execx.ExecInherit, execx.Capture
	return swapSeam(t,
		func(c call) int {
			switch c.name {
			case "git":
				return realExec(c.dir, c.name, c.args...)
			case "gh":
				return 0 // recorded by swapSeam; mutations are canned
			}
			t.Errorf("unexpected exec through swapped seam: %s %s", c.name, c.args)
			return 1
		},
		func(c call) (string, error) {
			if c.name == "git" {
				return realCapture(c.dir, c.name, c.args...)
			}
			return respond(c)
		})
}

// Task 2.2, empty-inbox scenario: a fresh recovery claims, explicitly
// announces the empty inbox and the absent checkpoint, and — without a
// credential — skips reconciliation loudly instead of blocking, with
// nothing spawned.
func TestRecoverAnnouncesEmptyInbox(t *testing.T) {
	target, _ := newClone(t)
	setClaimEnv(t, target, "43")

	fx := &ghFixture{self: "", prList: `[]`, issueList: `[]`} // no credential
	swapWithGit(t, fx.respond)
	starts := swapStart(t, nil)

	out, code := runCmd(t, "recover")
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, out)
	}
	for _, want := range []string{
		"FOUNDRY: claimed #43 at ",
		"FOUNDRY: recover: inbox empty",
		"FOUNDRY: recover: no checkpoint",
		"FOUNDRY: recover: tail entries=0 quarantined=0",
		"FOUNDRY: recover: reconcile skipped: GitHub credential unavailable",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if len(*starts) != 0 {
		t.Errorf("recovery spawned something: %+v", (*starts)[0])
	}
}

// Task 2.2, crash simulation: a session claimed, wrote ahead a message,
// and died at the spawn boundary. The replacement's recovery resumes
// the lease, drains EXACTLY the unconsumed message, rebuilds context
// from checkpoint + tail (seq > watermark), and reconciles the live
// level — nothing lost, nothing duplicated.
func TestRecoverRebuildsSurvivingQueue(t *testing.T) {
	target, _ := newClone(t)
	setClaimEnv(t, target, "42")
	state := journal.StateDir(target)

	// Session 1: claim through the real seam, journal history, then
	// crash between the durable write and the spawn.
	if out, code := runCmd(t, "claim"); code != 0 {
		t.Fatalf("session-1 claim: exit=%d %s", code, out)
	}
	log, err := journal.Open(state, "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := log.Append("comment", "comment:https://x/c0", nil); err != nil {
		t.Fatal(err)
	}
	if err := log.WriteCheckpoint(1, "session 1: claim resumed, review pending"); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Append("intent", "", "in-flight work"); err != nil {
		t.Fatal(err)
	}
	crashed := false
	starts := swapStart(t, func(c startCall) error {
		if !crashed {
			crashed = true
			panic("simulated process death at the spawn boundary")
		}
		return nil
	})
	live := journal.Message{
		EventID: "comment:https://x/live", Kind: "comment",
		Payload: json.RawMessage(`{"excerpt":"please answer"}`),
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected simulated crash")
			}
		}()
		_, _ = writeAheadSpawn(target, "42", live, []string{"review", target, "1"})
	}()
	if !crashed {
		t.Fatal("crash simulation did not run")
	}

	// Session 2: recovery under the swapped seam (real git + canned gh).
	fx := &ghFixture{self: fixtureSelf, prList: `[]`, issueList: `[]`}
	swapWithGit(t, fx.respond)

	out, code := runCmd(t, "recover")
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, out)
	}
	for _, want := range []string{
		"FOUNDRY: resumed claim foundry/issue-42",
		"FOUNDRY: recover: inbox comment comment:https://x/live",
		`FOUNDRY: recover: checkpoint seq=1 summary="session 1: claim resumed, review pending"`,
		"FOUNDRY: recover: tail entries=2 quarantined=0",
		"FOUNDRY: recover: reconcile events=0 ignored=0 queued=0 spawned=0",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "inbox empty") {
		t.Errorf("unconsumed message not announced:\n%s", out)
	}
	if n := strings.Count(out, "FOUNDRY: recover: inbox comment "); n != 1 {
		t.Errorf("inbox announcements = %d, want exactly 1", n)
	}
	if len(*starts) != 1 { // only the crashed pre-recovery attempt
		t.Errorf("start attempts = %d, want 1 (the crash)", len(*starts))
	}

	// The queue is still unconsumed — recovery announces, the acting
	// session consumes.
	ib, err := journal.OpenInbox(state, "42")
	if err != nil {
		t.Fatal(err)
	}
	pending, _, err := ib.Drain()
	if err != nil || len(pending) != 1 || pending[0].EventID != live.EventID {
		t.Fatalf("queue after recovery: err=%v pending=%+v", err, pending)
	}
	// Checkpoint + tail read left the log intact: full history survives.
	entries, quarantined, err := func() ([]journal.Entry, []journal.Quarantined, error) {
		l, err := journal.Open(state, "42")
		if err != nil {
			return nil, nil, err
		}
		return l.Replay()
	}()
	if err != nil || len(entries) != 3 || len(quarantined) != 0 {
		t.Fatalf("journal after recovery: err=%v entries=%d q=%d", err, len(entries), len(quarantined))
	}
}

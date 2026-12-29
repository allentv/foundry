package dispatch

import (
	"strings"
	"sync"
	"testing"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// startCall records one detached spawn made through execx.Start.
type startCall struct {
	dir     string
	logFile string
	argv    []string
}

// swapStart installs a recording fake over the detached-start seam and
// restores it when the test finishes. A nil onStart records only.
func swapStart(t *testing.T, onStart func(c startCall) error) *[]startCall {
	t.Helper()
	var mu sync.Mutex
	calls := &[]startCall{}
	old := execx.Start
	execx.Start = func(dir, name, logFile string, args ...string) error {
		c := startCall{dir, logFile, append([]string{}, args...)}
		mu.Lock() // pool workers may spawn concurrently (task 3.2)
		*calls = append(*calls, c)
		mu.Unlock()
		if onStart != nil {
			return onStart(c)
		}
		return nil
	}
	t.Cleanup(func() { execx.Start = old })
	return calls
}

// Task 2.1: the spawn is impossible without a prior durable write — a
// message the inbox refuses leaves the start seam untouched.
func TestSpawnRefusedWhenMessageNotDurable(t *testing.T) {
	target := t.TempDir()
	starts := swapStart(t, nil)

	// EventID the inbox rejects (boundary validation): no durable write
	// can exist, so no spawn may happen.
	spawned, err := writeAheadSpawn(target, "1",
		journal.Message{Kind: "comment"}, []string{"review", target, "1"})
	if err == nil {
		t.Fatal("expected refusal for undurable message")
	}
	if spawned {
		t.Error("spawned despite refused write")
	}
	if len(*starts) != 0 {
		t.Errorf("start seam touched despite refused write: %+v", *starts)
	}
}

// Task 2.1: at the moment of spawn the message is durable on disk and
// the journal delivery entry exists — both written BEFORE the spawn
// (observed from inside the Start call).
func TestWritesHappenBeforeSpawn(t *testing.T) {
	target := t.TempDir()
	state := journal.StateDir(target)
	issue := "1"
	msg := journal.Message{EventID: "comment:5", Kind: "comment"}

	var saw struct {
		liveMsg  bool
		delivery bool
		entries  int
	}
	starts := swapStart(t, func(c startCall) error {
		l, oerr := journal.Open(state, issue)
		if oerr != nil {
			t.Errorf("journal open at spawn: %v", oerr)
			return nil
		}
		es, _, rerr := l.Replay()
		if rerr != nil {
			t.Errorf("journal read at spawn: %v", rerr)
			return nil
		}
		saw.entries = len(es)

		ib, oerr := journal.OpenInbox(state, issue)
		if oerr != nil {
			t.Errorf("inbox open at spawn: %v", oerr)
			return nil
		}
		live, _, derr := ib.Drain()
		if derr != nil {
			t.Errorf("inbox drain at spawn: %v", derr)
			return nil
		}
		saw.liveMsg = len(live) == 1 && live[0].EventID == msg.EventID
		saw.delivery = len(es) == 1 && saw.liveMsg
		return nil
	})

	spawned, err := writeAheadSpawn(target, issue, msg, []string{"review", target, "9"})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if !spawned {
		t.Fatal("first delivery must spawn")
	}
	if len(*starts) != 1 {
		t.Fatalf("start count = %d, want 1", len(*starts))
	}
	if !saw.liveMsg {
		t.Error("message not durable at spawn time")
	}
	if !saw.delivery {
		t.Errorf("journal delivery entry missing at spawn time (entries=%d)", saw.entries)
	}
	got := (*starts)[0]
	if got.dir != target {
		t.Errorf("spawn dir = %q, want target %q", got.dir, target)
	}
	if len(got.argv) != 3 || got.argv[0] != "review" || got.argv[2] != "9" {
		t.Errorf("argv = %v, want [review <target> 9]", got.argv)
	}
	if got.logFile == "" {
		t.Error("detached spawn has no log file")
	}

	// Second delivery of the same source event converges: no second
	// spawn, message set unchanged (at-least-once, exactly-once effect).
	spawned, err = writeAheadSpawn(target, issue, msg, []string{"review", target, "9"})
	if err != nil {
		t.Fatalf("re-delivery: %v", err)
	}
	if spawned {
		t.Error("already-recorded event spawned again")
	}
	if len(*starts) != 1 {
		t.Errorf("start count after re-delivery = %d, want 1", len(*starts))
	}
}

// Task 2.1: simulated crash between write and spawn (the child never
// starts — the seam panics at entry) loses nothing: the message is
// durable and unconsumed, the journal records the delivery, and a
// replacement session's drain yields exactly that message.
func TestCrashBetweenWriteAndSpawnLosesNothing(t *testing.T) {
	target := t.TempDir()
	state := journal.StateDir(target)
	issue := "2"
	msg := journal.Message{EventID: "verdict:9:abc123:changes", Kind: "verdict"}

	crashed := false
	starts := swapStart(t, func(c startCall) error {
		if !crashed {
			crashed = true
			panic("simulated process death at the spawn boundary")
		}
		return nil
	})

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected simulated crash")
			}
		}()
		_, _ = writeAheadSpawn(target, issue, msg, []string{"review", target, "9"})
	}()
	if len(*starts) != 1 {
		t.Fatalf("start attempts = %d, want 1", len(*starts))
	}

	// The durable state is complete: recovery inherits the work.
	ib, err := journal.OpenInbox(state, issue)
	if err != nil {
		t.Fatal(err)
	}
	live, quarantined, err := ib.Drain()
	if err != nil || len(quarantined) != 0 {
		t.Fatalf("drain: err=%v q=%+v", err, quarantined)
	}
	if len(live) != 1 || live[0].EventID != msg.EventID {
		t.Fatalf("unconsumed queue after crash = %+v, want exactly the message", live)
	}

	l, err := journal.Open(state, issue)
	if err != nil {
		t.Fatal(err)
	}
	entries, _, err := l.Replay()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Kind != msg.Kind || entries[0].EventID != msg.EventID {
		t.Fatalf("journal after crash = %+v, want one %s entry", entries, msg.Kind)
	}
	if !strings.Contains(string(entries[0].Payload), `"argv"`) {
		t.Fatalf("spawned entry lacks argv evidence: %s", entries[0].Payload)
	}

	// The journal now records the event, so a re-delivery converges
	// without a second spawn — the queued message is the single effect.
	spawned, err := writeAheadSpawn(target, issue, msg, []string{"review", target, "9"})
	if err != nil {
		t.Fatalf("re-delivery: %v", err)
	}
	if spawned {
		t.Error("re-delivery after recorded delivery must not spawn again")
	}
	if len(*starts) != 1 {
		t.Errorf("start count = %d, want 1", len(*starts))
	}
	live, _, err = ib.Drain()
	if err != nil || len(live) != 1 {
		t.Fatalf("queue after re-delivery = %+v", live)
	}
}

// Queued-only events (no follow-up spawn) are recorded exactly once and
// never spawn.
func TestRecordEventQueuesWithoutSpawning(t *testing.T) {
	target := t.TempDir()
	state := journal.StateDir(target)
	starts := swapStart(t, nil)
	msg := journal.Message{EventID: "label:7:factory:ready:none:present", Kind: "label"}

	recorded, err := recordEvent(target, "7", msg)
	if err != nil {
		t.Fatal(err)
	}
	if !recorded {
		t.Fatal("first record must be new")
	}
	recorded, err = recordEvent(target, "7", msg)
	if err != nil {
		t.Fatal(err)
	}
	if recorded {
		t.Error("second record must converge")
	}
	if len(*starts) != 0 {
		t.Errorf("queued-only event spawned: %+v", *starts)
	}
	l, err := journal.Open(state, "7")
	if err != nil {
		t.Fatal(err)
	}
	entries, _, err := l.Replay()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Kind != msg.Kind {
		t.Fatalf("journal = %+v, want one %s entry", entries, msg.Kind)
	}
	if strings.Contains(string(entries[0].Payload), `"argv"`) {
		t.Fatalf("queued-only entry must carry no argv: %s", entries[0].Payload)
	}
}

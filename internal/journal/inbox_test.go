package journal

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// Spec: at-least-once delivery with exactly-once effects — a producer
// re-delivering the same source event ID never creates a second
// message, before or after consumption.
func TestInboxDedupeByEventID(t *testing.T) {
	_, state := targetStub(t)
	ib, err := OpenInbox(state, "12")
	if err != nil {
		t.Fatal(err)
	}
	m := Message{EventID: "comment:99", Kind: "comment",
		Payload: json.RawMessage(`{"body":"review"}`)}
	if err := ib.Write(m); err != nil {
		t.Fatal(err)
	}
	if err := ib.Write(m); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("redelivery before consume: err=%v, want ErrDuplicate", err)
	}
	live, _, err := ib.Drain()
	if err != nil || len(live) != 1 {
		t.Fatalf("drain: err=%v len=%d", err, len(live))
	}
	if err := ib.Consume(live[0]); err != nil {
		t.Fatal(err)
	}
	// Re-delivery after consumption is still deduped: the event already
	// produced its effect.
	if err := ib.Write(m); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("redelivery after consume: err=%v, want ErrDuplicate", err)
	}
	live, _, err = ib.Drain()
	if err != nil || len(live) != 0 {
		t.Fatalf("drain after consume: err=%v len=%d, want empty", err, len(live))
	}
	// A distinct event ID is a distinct message.
	if err := ib.Write(Message{EventID: "comment:100", Kind: "comment"}); err != nil {
		t.Fatal(err)
	}
	live, _, err = ib.Drain()
	if err != nil || len(live) != 1 {
		t.Fatalf("distinct event not delivered: err=%v len=%d", err, len(live))
	}
}

// Spec: termination preserves pending messages — a fresh handle (new
// process) drains exactly the unconsumed set the dead one left.
func TestInboxSurvivesSimulatedTermination(t *testing.T) {
	_, state := targetStub(t)
	ib, err := OpenInbox(state, "13")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"comment:1", "comment:2", "comment:3"} {
		if err := ib.Write(Message{EventID: id, Kind: "comment"}); err != nil {
			t.Fatal(err)
		}
	}
	all, _, err := ib.Drain()
	if err != nil || len(all) != 3 {
		t.Fatalf("drain: err=%v len=%d", err, len(all))
	}
	// Dead session consumed exactly one message before termination.
	if err := ib.Consume(all[0]); err != nil {
		t.Fatal(err)
	}

	// Replacement session: new handle, same state dir.
	ib2, err := OpenInbox(state, "13")
	if err != nil {
		t.Fatal(err)
	}
	pending, quarantined, err := ib2.Drain()
	if err != nil || len(quarantined) != 0 {
		t.Fatalf("replacement drain: err=%v q=%+v", err, quarantined)
	}
	if len(pending) != 2 {
		t.Fatalf("unconsumed set = %d messages, want 2", len(pending))
	}
	// Drain order is chronological (ts then name), so queued work is
	// stable across sessions.
	if pending[0].EventID != "comment:2" || pending[1].EventID != "comment:3" {
		t.Fatalf("queue order: %s, %s", pending[0].EventID, pending[1].EventID)
	}
}

// Spec/D5: a malformed complete message record is quarantined at drain
// rather than delivered — loud, diagnosable, never fed onward.
func TestInboxDrainQuarantinesMalformed(t *testing.T) {
	_, state := targetStub(t)
	ib, err := OpenInbox(state, "14")
	if err != nil {
		t.Fatal(err)
	}
	if err := ib.Write(Message{EventID: "comment:7", Kind: "comment"}); err != nil {
		t.Fatal(err)
	}
	// Hand-plant two malformed complete records (broken JSON, and a
	// missing event_id).
	if err := os.WriteFile(ib.livePath("broken"), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ib.livePath("no-id"), []byte(`{"kind":"comment"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	live, quarantined, err := ib.Drain()
	if err != nil {
		t.Fatal(err)
	}
	if len(live) != 1 || live[0].EventID != "comment:7" {
		t.Fatalf("malformed record delivered: %+v", live)
	}
	if len(quarantined) != 2 {
		t.Fatalf("quarantined = %+v, want 2", quarantined)
	}
	for _, q := range quarantined {
		if q.Reason == "" {
			t.Errorf("quarantine lacks diagnosable note: %+v", q)
		}
	}
	// Quarantined files are renamed out of the live set — a second drain
	// neither delivers nor re-reports them.
	live, quarantined, err = ib.Drain()
	if err != nil || len(live) != 1 || len(quarantined) != 0 {
		t.Fatalf("second drain: err=%v live=%d q=%d", err, len(live), len(quarantined))
	}
	des, err := os.ReadDir(ib.Dir())
	if err != nil {
		t.Fatal(err)
	}
	quarantinedFiles := 0
	for _, de := range des {
		if strings.HasSuffix(de.Name(), ".quarantine") {
			quarantinedFiles++
		}
	}
	if quarantinedFiles != 2 {
		t.Fatalf("quarantined files on disk = %d, want 2", quarantinedFiles)
	}
}

// Spec: consuming MUST NOT modify the journal's recorded history —
// journal bytes are identical across a consume.
func TestConsumeLeavesJournalUntouched(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "15")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("delivery", "comment:5", "offered"); err != nil {
		t.Fatal(err)
	}
	journalBefore, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}

	ib, err := OpenInbox(state, "15")
	if err != nil {
		t.Fatal(err)
	}
	if err := ib.Write(Message{EventID: "comment:5", Kind: "comment"}); err != nil {
		t.Fatal(err)
	}
	live, _, err := ib.Drain()
	if err != nil || len(live) != 1 {
		t.Fatalf("drain: %v %d", err, len(live))
	}
	if err := ib.Consume(live[0]); err != nil {
		t.Fatal(err)
	}
	// Idempotent consume of an already-consumed message is a no-op.
	if err := ib.Consume(live[0]); err != nil {
		t.Fatalf("second consume: %v", err)
	}

	journalAfter, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(journalBefore) != string(journalAfter) {
		t.Fatal("consume modified the journal")
	}
	entries, quarantined, err := l.Replay()
	if err != nil || len(entries) != 1 || len(quarantined) != 0 {
		t.Fatalf("journal after consume: err=%v entries=%d q=%d", err, len(entries), len(quarantined))
	}
}

// Dedupe key sanity: two event IDs that sanitize identically still get
// distinct files (hash suffix) — no false dedupe, no overwrite.
func TestSlugCollisionSafe(t *testing.T) {
	a, b := slug("comment:1/2"), slug("comment:1_2")
	if a == b {
		t.Fatalf("slug collision: %q == %q", a, b)
	}
	if strings.ContainsAny(a, "/") || strings.ContainsAny(b, "/") {
		t.Fatalf("slug not filename-safe: %q %q", a, b)
	}
	if slug("comment:1/2") != a {
		t.Fatal("slug not deterministic")
	}
}

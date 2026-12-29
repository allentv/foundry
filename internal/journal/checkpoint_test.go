package journal

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec: checkpoints bound recovery replay — recovery reads the last
// checkpoint plus only the entries after it; entries at or below the
// watermark are never processed again.
func TestRecoveryReadsCheckpointPlusTailOnly(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "9")
	if err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if _, err := l.Append("intent", "", "bulk"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.WriteCheckpoint(40, "compacted context"); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		if _, err := l.Append("intent", "", "tail"); err != nil {
			t.Fatal(err)
		}
	}
	// Plant a schema-invalid record at seq 20 (below the watermark) and
	// another at seq 43 (in the tail). The below-watermark record must
	// NOT be re-processed: it never appears in the tail nor in the
	// quarantine.
	raw, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	bad := []string{`{"seq":20,"ts":"t","kind":""}`, `{"seq":48,"ts":"t","kind":""}`}
	out := make([]string, 0, len(lines)+2)
	for _, ln := range lines {
		out = append(out, ln)
		if strings.Contains(ln, `"seq":21`) {
			out = append(out, bad[0])
		}
	}
	out = append(out, bad[1])
	if err := os.WriteFile(l.Path(), []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec, err := l.Tail()
	if err != nil {
		t.Fatal(err)
	}
	if rec.Summary != "compacted context" {
		t.Fatalf("summary = %q", rec.Summary)
	}
	tail, quarantined := rec.Entries, rec.Quarantined
	// Tail: exactly 41..47 — nothing <= 40 ever returned — and the
	// malformed record planted at seq 48 (tail region) is quarantined
	// instead of delivered.
	var seqs []uint64
	for _, e := range tail {
		if e.Seq <= 40 {
			t.Fatalf("entry seq %d re-read below watermark", e.Seq)
		}
		seqs = append(seqs, e.Seq)
	}
	want := []uint64{41, 42, 43, 44, 45, 46, 47}
	if fmt.Sprint(seqs) != fmt.Sprint(want) {
		t.Fatalf("tail seqs = %v, want %v", seqs, want)
	}
	// Only the in-tail malformed record is quarantined; the one at seq
	// 20 (<= watermark) was never read.
	if len(quarantined) != 1 || !strings.Contains(quarantined[0].Reason, "incomplete record") {
		t.Fatalf("quarantine = %+v, want exactly the seq-48 record", quarantined)
	}
	if strings.Contains(quarantined[0].Raw, `"seq":20`) {
		t.Fatal("below-watermark record was re-read")
	}
	// The checkpoint file itself is untouched by recovery reads.
	ck, ok, err := l.ReadCheckpoint()
	if err != nil || !ok || ck.Seq != 40 {
		t.Fatalf("checkpoint damaged by recovery: %+v ok=%v err=%v", ck, ok, err)
	}
}

// Trigger: bounded tail size compacts; below the bound nothing is
// written; after compaction the tail shrinks to zero.
func TestMaybeCheckpointTriggersAtBound(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "5")
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if _, err := l.Append("intent", "", "x"); err != nil {
			t.Fatal(err)
		}
	}
	wrote, err := l.MaybeCheckpoint("sum-4", 3)
	if err != nil {
		t.Fatal(err)
	}
	if !wrote {
		t.Fatal("tail 4 >= bound 3: checkpoint expected")
	}
	ck, ok, err := l.ReadCheckpoint()
	if err != nil || !ok || ck.Seq != 4 || ck.Summary != "sum-4" {
		t.Fatalf("checkpoint = %+v ok=%v err=%v", ck, ok, err)
	}
	// No new entries: bound not reached again.
	if wrote, err = l.MaybeCheckpoint("sum-8", 3); err != nil || wrote {
		t.Fatalf("second maybe: wrote=%v err=%v", wrote, err)
	}
	for range 3 {
		if _, err := l.Append("intent", "", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if wrote, err = l.MaybeCheckpoint("sum-7", 3); err != nil || !wrote {
		t.Fatalf("tail 7 >= bound 3: wrote=%v err=%v", wrote, err)
	}
	ck, _, _ = l.ReadCheckpoint()
	if ck.Seq != 7 {
		t.Fatalf("checkpoint seq = %d, want 7", ck.Seq)
	}
}

// Spec: a checkpoint MUST NEVER absorb entries still unconsumed in the
// inbox — checkpointing leaves the inbox byte-identical.
func TestCheckpointCannotSwallowInbox(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "11")
	if err != nil {
		t.Fatal(err)
	}
	ib, err := OpenInbox(state, "11")
	if err != nil {
		t.Fatal(err)
	}
	msg := Message{EventID: "comment:42", Kind: "comment", Payload: json.RawMessage(`{"body":"hi"}`)}
	if err := ib.Write(msg); err != nil {
		t.Fatal(err)
	}
	inboxBefore := snapDir(t, ib.Dir())
	for range 5 {
		if _, err := l.Append("intent", "", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.WriteCheckpoint(5, "ctx"); err != nil {
		t.Fatal(err)
	}
	inboxAfter := snapDir(t, ib.Dir())
	if len(inboxAfter) != len(inboxBefore) {
		t.Fatalf("checkpoint changed inbox: %d -> %d paths", len(inboxBefore), len(inboxAfter))
	}
	for k, v := range inboxBefore {
		if inboxAfter[k] != v {
			t.Fatalf("checkpoint mutated inbox file %s", k)
		}
	}
	live, quarantined, err := ib.Drain()
	if err != nil || len(quarantined) != 0 {
		t.Fatalf("drain after checkpoint: %v %+v", err, quarantined)
	}
	if len(live) != 1 || live[0].EventID != "comment:42" {
		t.Fatalf("unconsumed message lost at next drain: %+v", live)
	}
}

// Task 1.1: zero paths written into a temp target checkout across a
// full journal + checkpoint + inbox pass; every produced path resolves
// inside the sibling state dir.
func TestStateNeverTouchesTarget(t *testing.T) {
	target, state := targetStub(t)
	before := snapDir(t, target)

	l, err := Open(state, "1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("intent", "", "do"); err != nil {
		t.Fatal(err)
	}
	if err := l.WriteCheckpoint(1, "ctx"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Replay(); err != nil {
		t.Fatal(err)
	}
	ib, err := OpenInbox(state, "1")
	if err != nil {
		t.Fatal(err)
	}
	if err := ib.Write(Message{EventID: "comment:1", Kind: "comment"}); err != nil {
		t.Fatal(err)
	}
	live, _, err := ib.Drain()
	if err != nil || len(live) != 1 {
		t.Fatalf("drain: %v %d", err, len(live))
	}
	if err := ib.Consume(live[0]); err != nil {
		t.Fatal(err)
	}

	after := snapDir(t, target)
	if len(after) != len(before) {
		t.Fatalf("target paths changed: %d -> %d", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("target file changed: %s", k)
		}
	}
	var produced []string
	if err := filepath.WalkDir(state, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		produced = append(produced, p)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(produced) == 0 {
		t.Fatal("state dir empty")
	}
	assertPathsInside(t, produced, state)
}

// Guard: an issue name can never escape the state dir.
func TestUnsafeIssueRejected(t *testing.T) {
	_, state := targetStub(t)
	for _, issue := range []string{"", "../evil", "a/b", `a\b`, ".hidden"} {
		if _, err := Open(state, issue); err == nil {
			t.Errorf("Open accepted unsafe issue %q", issue)
		}
		if _, err := OpenInbox(state, issue); err == nil {
			t.Errorf("OpenInbox accepted unsafe issue %q", issue)
		}
	}
}

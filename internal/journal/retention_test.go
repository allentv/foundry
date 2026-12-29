package journal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Task 1.2: compaction drops only checkpoint-covered old entries —
// above-watermark entries, recent entries, and unparseable lines all
// survive, and a replay returns exactly the survivors.
func TestCompactKeepsInFlightAndUnparseable(t *testing.T) {
	_, state := targetStub(t)
	old := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	cutoff := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)

	l, err := Open(state, "5")
	if err != nil {
		t.Fatal(err)
	}
	for range 3 { // seq 1..3, old
		if _, err := l.Append("intent", "", "old"); err != nil {
			t.Fatal(err)
		}
	}
	// Force old timestamps (Append stamps now): rewrite lines.
	ageLog(t, l.Path(), old)
	if err := l.WriteCheckpoint(3, "compacted"); err != nil {
		t.Fatal(err)
	}
	// seq 4..5 recent (above watermark), then an unparseable line, then
	// seq 6 also above watermark.
	appendLine(t, l.Path(), `{"seq":4,"ts":"`+recent.Format(time.RFC3339Nano)+`","kind":"intent"}`)
	appendLine(t, l.Path(), `{not parseable`)
	appendLine(t, l.Path(), `{"seq":6,"ts":"`+recent.Format(time.RFC3339Nano)+`","kind":"intent"}`)

	dropped, kept, err := Compact(state, "5", cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if dropped != 3 || kept != 3 {
		t.Fatalf("dropped=%d kept=%d, want 3/3 (old below watermark out; recent + unparseable in)", dropped, kept)
	}

	entries, quarantined, err := l.Replay()
	if err != nil {
		t.Fatal(err)
	}
	var seqs []uint64
	for _, e := range entries {
		seqs = append(seqs, e.Seq)
	}
	if len(entries) != 2 || entries[0].Seq != 4 || entries[1].Seq != 6 {
		t.Fatalf("replay after compact = %v (quarantined=%+v), want seq 4 and 6", seqs, quarantined)
	}
	// The unparseable line was NOT deleted: replay quarantines it.
	if len(quarantined) != 1 {
		t.Fatalf("quarantine after compact = %+v, want the unparseable line kept", quarantined)
	}
	// Checkpoint untouched.
	ck, ok, err := l.ReadCheckpoint()
	if err != nil || !ok || ck.Seq != 3 {
		t.Fatalf("checkpoint damaged: %+v ok=%v err=%v", ck, ok, err)
	}
}

// No checkpoint: nothing is ever dropped (entries may be in flight).
func TestCompactWithoutCheckpointIsNoop(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "6")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := l.Append("intent", "", "x"); err != nil {
			t.Fatal(err)
		}
	}
	ageLog(t, l.Path(), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	dropped, kept, err := Compact(state, "6", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || dropped != 0 || kept != 2 {
		t.Fatalf("dropped=%d kept=%d err=%v, want 0/2 nil (no checkpoint)", dropped, kept, err)
	}
}

// Task 1.2 keep-list: PruneInbox removes aged consumed/quarantined/tmp
// files but NEVER an unconsumed message, however old.
func TestPruneInboxKeepList(t *testing.T) {
	_, state := targetStub(t)
	old := time.Now().Add(-72 * time.Hour)
	cutoff := time.Now().Add(-24 * time.Hour)

	ib, err := OpenInbox(state, "7")
	if err != nil {
		t.Fatal(err)
	}
	live := Message{EventID: "comment:https://x/ancient-live", Kind: "comment"}
	if err := ib.Write(live); err != nil {
		t.Fatal(err)
	}
	consumed := Message{EventID: "comment:https://x/old-done", Kind: "comment"}
	if err := ib.Write(consumed); err != nil {
		t.Fatal(err)
	}
	lm, _, err := ib.Drain()
	if err != nil || len(lm) != 2 {
		t.Fatalf("drain: %v %d", err, len(lm))
	}
	if err := ib.Consume(lm[1]); err != nil { // consume old-done
		t.Fatal(err)
	}
	// Hand-plant aged quarantine + tmp; age everything planted.
	if err := os.WriteFile(filepath.Join(ib.Dir(), "bad.msg.quarantine"), []byte("{x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ib.Dir(), "orphan.msg.tmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"bad.msg.quarantine", "orphan.msg.tmp"} {
		p := filepath.Join(ib.Dir(), n)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	// The consumed message's mtime is fresh — age it to prove the rule
	// is kind-based, not just age-based. The ancient LIVE message is
	// aged too: it must still survive (keep-list, not age-only).
	for _, de := range mustList(t, ib.Dir()) {
		if strings.HasSuffix(de, ".msg.consumed") || de == slug(live.EventID)+".msg" {
			if err := os.Chtimes(filepath.Join(ib.Dir(), de), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}

	removed, err := PruneInbox(state, "7", cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 3 {
		t.Fatalf("removed=%d, want 3 (consumed + quarantine + tmp)", removed)
	}
	left := mustList(t, ib.Dir())
	if len(left) != 1 || left[0] != slug(live.EventID)+".msg" {
		t.Fatalf("remaining = %v, want exactly the ancient live message", left)
	}
	// And the live message still drains.
	live2, q, err := ib.Drain()
	if err != nil || len(q) != 0 || len(live2) != 1 {
		t.Fatalf("drain after prune: err=%v q=%+v live=%d", err, q, len(live2))
	}
}

// helpers

// ageLog rewrites every parseable entry with the given timestamp —
// standing in for history that accreted over days.
func ageLog(t *testing.T, path string, ts time.Time) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimRight(string(data), "\n")
	out := ""
	for _, ln := range strings.Split(text, "\n") {
		if ln == "" {
			continue
		}
		var e Entry
		if json.Unmarshal([]byte(ln), &e) == nil && e.Seq > 0 {
			e.TS = ts.Format(time.RFC3339Nano)
			b, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			ln = string(b)
		}
		out += ln + "\n"
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func mustList(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	return out
}

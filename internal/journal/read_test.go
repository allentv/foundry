package journal

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadMissingFileCreatesNothing pins the read-only contract: a
// journal that was never written reads as empty and no state (not even
// the journal directory) comes into existence.
func TestReadMissingFileCreatesNothing(t *testing.T) {
	_, state := targetStub(t)

	entries, err := Read(state, "42")
	if err != nil {
		t.Fatalf("Read on a missing journal: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("want empty result, got %d entries", len(entries))
	}
	if _, err := os.Stat(filepath.Join(state, "journal")); !os.IsNotExist(err) {
		t.Fatalf("Read created the journal dir: %v", err)
	}
}

// TestReadReturnsAppendedEntries reads back what Append wrote, in
// sequence order, without touching a byte of state.
func TestReadReturnsAppendedEntries(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("comment", "comment:https://x/1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("label", "label:factory:ready::issue42", nil); err != nil {
		t.Fatal(err)
	}

	before := snapDir(t, state)
	entries, err := Read(state, "42")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 entries, got %d", len(entries))
	}
	if entries[0].Kind != "comment" || entries[1].Kind != "label" {
		t.Errorf("order/kinds wrong: %q, %q", entries[0].Kind, entries[1].Kind)
	}
	if entries[0].Seq != 1 || entries[1].Seq != 2 {
		t.Errorf("seqs wrong: %d, %d", entries[0].Seq, entries[1].Seq)
	}
	if after := snapDir(t, state); !dirsEqual(before, after) {
		t.Error("Read mutated state")
	}
}

// TestReadSkipsTornTail: a crash mid-append leaves a partial trailing
// line; Read skips it without quarantining or truncating.
func TestReadSkipsTornTail(t *testing.T) {
	_, state := targetStub(t)
	l, err := Open(state, "7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("comment", "comment:https://x/2", nil); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(l.Path(), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(`{"seq":2,"ts":"2026-`)); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	entries, err := Read(state, "7")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Seq != 1 {
		t.Fatalf("want only the complete entry, got %+v", entries)
	}
	if _, err := os.Stat(l.QuarantinePath()); !os.IsNotExist(err) {
		t.Error("Read wrote a quarantine file")
	}
}

// TestReadSkipsMalformedQuietly: complete-but-invalid and
// non-monotonic lines are skipped silently — Read never writes the
// quarantine that Replay would persist.
func TestReadSkipsMalformedQuietly(t *testing.T) {
	_, state := targetStub(t)
	dir := filepath.Join(state, "journal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"seq":1,"ts":"t1","kind":"comment"}
not json at all
{"seq":1,"ts":"t1-dup","kind":"comment"}
{"seq":2,"ts":"t2","kind":"label"}
`
	if err := os.WriteFile(filepath.Join(dir, "9.log"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := Read(state, "9")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Seq != 1 || entries[1].Seq != 2 {
		t.Fatalf("want seq 1 and 2 only, got %+v", entries)
	}
	if _, err := os.Stat(filepath.Join(dir, "9.quarantine")); !os.IsNotExist(err) {
		t.Error("Read wrote a quarantine file")
	}
}

// TestReadRejectsUnsafeIssue mirrors Open's path-escape guard.
func TestReadRejectsUnsafeIssue(t *testing.T) {
	_, state := targetStub(t)
	for _, issue := range []string{"", "../evil", "a/b", `a\b`, "..", ".hidden"} {
		if _, err := Read(state, issue); err == nil {
			t.Errorf("Read(%q): want error, got nil", issue)
		}
	}
}

// dirsEqual compares two snapDir snapshots.
func dirsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

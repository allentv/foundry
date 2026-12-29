package journal

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// targetStub creates a temp "target checkout" with one committed-looking
// file, plus its sibling state dir — the layout every test must respect:
// state goes to <target>-foundry, never into target itself.
func targetStub(t *testing.T) (target, state string) {
	t.Helper()
	target = filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "README.md"), []byte("target\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return target, StateDir(target)
}

// snapDir hashes every path and its contents under root.
func snapDir(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		if d.IsDir() {
			snap[rel+"/"] = "dir"
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		snap[rel] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// assertInsideState fails when any key of snap is not under stateRoot
// relative to target's parent — i.e. a path leaked into the target.
func assertPathsInside(t *testing.T, paths []string, root string) {
	t.Helper()
	absRoot, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(abs, absRoot+string(filepath.Separator)) && abs != absRoot {
			t.Errorf("path escaped the state dir: %s (root %s)", p, absRoot)
		}
	}
}

// seedLog writes raw journal lines, bypassing Append (to plant torn or
// malformed records).
func seedLog(t *testing.T, state, issue string, raw string) string {
	t.Helper()
	dir := filepath.Join(state, "journal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, issue+".log")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Spec: replay reconstructs history in order; a torn trailing entry is
// skipped without discarding prior entries, and appending resumes
// cleanly after crash recovery.
func TestReplayOrderAndTornTail(t *testing.T) {
	target, state := targetStub(t)
	l, err := Open(state, "7")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		if _, err := l.Append("intent", "", map[string]string{"n": fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate a crash mid-append: a torn line with no newline.
	f, err := os.OpenFile(l.Path(), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"seq":6,"ts":"2026-12-29T`); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	entries, quarantined, err := l.Replay()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 || len(quarantined) != 0 {
		t.Fatalf("replay: got %d entries, %d quarantined; want 5, 0", len(entries), len(quarantined))
	}
	for i, e := range entries {
		if e.Seq != uint64(i+1) {
			t.Fatalf("replay out of order: position %d has seq %d", i, e.Seq)
		}
	}

	// Reopen: the torn tail is physically dropped, the next append does
	// not merge into it, and the sequence continues.
	l2, err := Open(state, "7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l2.Append("intent", "", "after-crash"); err != nil {
		t.Fatal(err)
	}
	entries, quarantined, err = l2.Replay()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 || len(quarantined) != 0 {
		t.Fatalf("after recovery: got %d entries, %d quarantined; want 6, 0", len(entries), len(quarantined))
	}
	if entries[5].Seq != 6 || entries[5].Kind != "intent" {
		t.Fatalf("recovered append merged into torn tail: %+v", entries[5])
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
}

// Spec/D5: a malformed COMPLETE entry is quarantined with a diagnosable
// note — never silently skipped, never fed onward.
func TestMalformedCompleteEntryQuarantined(t *testing.T) {
	target, state := targetStub(t)
	before := snapDir(t, target)

	l, err := Open(state, "3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("intent", "", "first"); err != nil {
		t.Fatal(err)
	}
	// Two complete-but-malformed records: broken JSON, and a
	// schema-invalid record (no kind).
	raw, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, []byte("{not json}\n")...)
	raw = append(raw, []byte(`{"seq":3,"ts":"t","kind":""}`+"\n")...)
	if err := os.WriteFile(l.Path(), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	// Reopen: the sequence scan sees past the malformed records (a
	// parseable-but-invalid record still holds its sequence).
	l2, err := Open(state, "3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l2.Append("intent", "", "last"); err != nil {
		t.Fatal(err)
	}
	l = l2

	entries, quarantined, err := l.Replay()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d clean entries, want 2 (malformed never fed onward)", len(entries))
	}
	if entries[0].Seq != 1 || entries[1].Seq != 4 {
		t.Fatalf("clean entries wrong: %+v", entries)
	}
	if len(quarantined) != 2 {
		t.Fatalf("got %d quarantined, want 2", len(quarantined))
	}
	for _, q := range quarantined {
		if q.Reason == "" || q.Raw == "" {
			t.Errorf("quarantine entry lacks diagnosable note: %+v", q)
		}
	}

	// The quarantine is persisted as a loud artifact.
	data, err := os.ReadFile(l.QuarantinePath())
	if err != nil {
		t.Fatalf("quarantine file missing: %v", err)
	}
	for _, want := range []string{"invalid JSON", "incomplete record"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("quarantine file missing reason %q:\n%s", want, data)
		}
	}

	// A subsequent clean replay removes the stale quarantine.
	seedLog(t, state, "3", string(raw[:0]) /* empty */)
	if err := os.WriteFile(l.QuarantinePath(), []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Replay(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.QuarantinePath()); err == nil {
		t.Error("stale quarantine not cleared after clean replay")
	}

	after := snapDir(t, target)
	for k, v := range before {
		if after[k] != v {
			t.Errorf("target changed at %s", k)
		}
	}
	if len(after) != len(before) {
		t.Errorf("target gained paths: %d -> %d", len(before), len(after))
	}
}

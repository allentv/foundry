package dispatch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allentv/foundry/internal/journal"
)

// ageJournal rewrites every parseable entry's TS to old — history that
// accreted days ago (dispatch-local copy; journal's test helpers are
// not importable).
func ageJournal(t *testing.T, path string, old time.Time) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := ""
	for _, ln := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if ln == "" {
			continue
		}
		var e journal.Entry
		if json.Unmarshal([]byte(ln), &e) == nil && e.Seq > 0 {
			e.TS = old.Format(time.RFC3339Nano)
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

// plantPruneFixture builds a sibling state dir with aged and fresh
// members in every prunable category plus the never-touch set.
func plantPruneFixture(t *testing.T, target string, old time.Time) {
	t.Helper()
	state := journal.StateDir(target)

	// Inbox: ancient LIVE message (keep), aged consumed (remove), fresh
	// consumed (keep).
	ib, err := journal.OpenInbox(state, "9")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"comment:https://x/ancient", "comment:https://x/old-done", "comment:https://x/fresh-done"} {
		if err := ib.Write(journal.Message{EventID: id, Kind: "comment"}); err != nil {
			t.Fatal(err)
		}
	}
	live, _, err := ib.Drain()
	if err != nil || len(live) != 3 {
		t.Fatalf("drain: %v %d", err, len(live))
	}
	for _, m := range live {
		if m.EventID == "comment:https://x/ancient" {
			continue // stays unconsumed
		}
		if err := ib.Consume(m); err != nil {
			t.Fatal(err)
		}
	}
	for _, de := range dirNames(t, ib.Dir()) {
		p := filepath.Join(ib.Dir(), de)
		switch {
		case strings.HasSuffix(de, ".msg"):
			// The ancient but UNCONSUMED message: the keep-list wins
			// over age, so it must survive a prune even when aged.
			age(t, p, old)
		case strings.HasSuffix(de, ".msg.consumed") && strings.Contains(de, "old-done"):
			age(t, p, old)
		}
	}

	// Journal: 2 aged entries below the watermark + 2 fresh above it,
	// plus an aged quarantine record.
	l, err := journal.Open(state, "9")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := l.Append("intent", "", "history"); err != nil {
			t.Fatal(err)
		}
	}
	ageJournal(t, l.Path(), old)
	if err := l.WriteCheckpoint(2, "compacted history"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := l.Append("comment", "comment:https://x/inflight", "live"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(l.QuarantinePath(), []byte("stale diag\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	age(t, l.QuarantinePath(), old)

	// Detached logs: one aged (remove), one fresh (keep).
	logs := filepath.Join(state, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	oldLog, newLog := filepath.Join(logs, "old.log"), filepath.Join(logs, "new.log")
	for _, p := range []string{oldLog, newLog} {
		if err := os.WriteFile(p, []byte("spawn output\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	age(t, oldLog, old)

	// Evaluations: two aged + one fresh for issue 9 (newest kept anyway
	// would keep the fresh one); a single aged artifact for issue 8 is
	// the newest of its issue and must survive.
	ev9 := filepath.Join(state, "evaluations", "9")
	ev8 := filepath.Join(state, "evaluations", "8")
	for _, d := range []string{ev9, ev8} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a, b, c := filepath.Join(ev9, "run-a.md"), filepath.Join(ev9, "run-b.md"), filepath.Join(ev9, "run-c.md")
	x := filepath.Join(ev8, "run-x.md")
	for _, p := range []string{a, b, c, x} {
		if err := os.WriteFile(p, []byte("# score\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	age(t, a, old)
	age(t, c, old)
	age(t, x, old) // newest (only) artifact of issue 8: kept

	// Never-touch set: lease and worktree, both aged.
	jobs := filepath.Join(state, "jobs")
	wt := filepath.Join(state, "worktrees", "job-9")
	for _, d := range []string{jobs, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lease := filepath.Join(jobs, "9.base")
	if err := os.WriteFile(lease, []byte(strings.Repeat("ab", 20)), 0o644); err != nil {
		t.Fatal(err)
	}
	wtFile := filepath.Join(wt, "file.txt")
	if err := os.WriteFile(wtFile, []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	age(t, lease, old)
	age(t, wtFile, old)
	age(t, wt, old)
	age(t, jobs, old)
}

func dirNames(t *testing.T, dir string) []string {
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

func age(t *testing.T, p string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
}

// Task 1.2: a prune pass removes aged state by category, keeps the
// keep-list set byte-identical (including the ancient live message),
// compacts exactly the checkpoint-covered entries, and leaves the
// target checkout untouched.
func TestPruneRemovesAgedKeepsFresh(t *testing.T) {
	target, _ := newClone(t) // snapTree needs a real git checkout
	setRegistry(t, target)
	old := time.Now().Add(-72 * time.Hour)
	plantPruneFixture(t, target, old)
	before := snapTree(t, target)

	out, code := runCaptured(t, func() int {
		return Commands["prune"]([]string{"-keep", "24h"})
	})
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, out)
	}
	want := "FOUNDRY: prune: target=" + target +
		" removed=7 (inbox=1 journal=2 logs=1 evaluations=2 quarantine=1)"
	if !strings.Contains(out, want) {
		t.Errorf("summary line mismatch:\nwant %s\ngot:\n%s", want, out)
	}

	state := journal.StateDir(target)

	// Keep-list: ancient live message survives and still drains.
	ib, err := journal.OpenInbox(state, "9")
	if err != nil {
		t.Fatal(err)
	}
	live, q, err := ib.Drain()
	if err != nil || len(q) != 0 || len(live) != 1 ||
		live[0].EventID != "comment:https://x/ancient" {
		t.Fatalf("live inbox after prune: err=%v q=%+v live=%+v", err, q, live)
	}
	// Inbox after prune: the aged consumed file is gone; the fresh
	// consumed file and the ancient live message both remain.
	names := dirNames(t, ib.Dir())
	if len(names) != 2 {
		t.Fatalf("inbox files after prune = %v, want ancient live + fresh consumed", names)
	}
	joined := strings.Join(names, " ")
	if strings.Contains(joined, "old-done") {
		t.Errorf("aged consumed message survived: %v", names)
	}
	if !strings.Contains(joined, "fresh-done") || !strings.Contains(joined, ".msg ") && !strings.HasSuffix(joined, ".msg") {
		t.Errorf("keep-list casualty in inbox: %v", names)
	}

	// Journal: 2 old below-watermark entries compacted away; 2 fresh
	// in-flight entries replay exactly; checkpoint intact.
	l, err := journal.Open(state, "9")
	if err != nil {
		t.Fatal(err)
	}
	entries, quarantined, err := l.Replay()
	if err != nil || len(quarantined) != 0 {
		t.Fatalf("replay: err=%v q=%+v", err, quarantined)
	}
	if len(entries) != 2 || entries[0].Seq != 3 || entries[1].Seq != 4 {
		t.Fatalf("journal after compact = %+v, want seq 3,4", entries)
	}
	ck, ok, err := l.ReadCheckpoint()
	if err != nil || !ok || ck.Seq != 2 {
		t.Fatalf("checkpoint after prune: %+v ok=%v err=%v", ck, ok, err)
	}
	if _, err := os.Stat(l.QuarantinePath()); !os.IsNotExist(err) {
		t.Errorf("aged quarantine not removed (err=%v)", err)
	}

	// Logs: aged gone, fresh present.
	if _, err := os.Stat(filepath.Join(state, "logs", "old.log")); !os.IsNotExist(err) {
		t.Errorf("aged log not removed (err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(state, "logs", "new.log")); err != nil {
		t.Errorf("fresh log removed: %v", err)
	}

	// Evaluations: aged run-a/run-c gone, fresh run-b kept, and the
	// sole (newest) artifact of issue 8 kept despite its age.
	ev9 := dirNames(t, filepath.Join(state, "evaluations", "9"))
	if len(ev9) != 1 || ev9[0] != "run-b.md" {
		t.Errorf("issue 9 evaluations = %v, want [run-b.md]", ev9)
	}
	if names := dirNames(t, filepath.Join(state, "evaluations", "8")); len(names) != 1 {
		t.Errorf("newest-per-issue rule broken: %v", names)
	}

	// Never-touch: lease and worktree byte-identical.
	lease := filepath.Join(state, "jobs", "9.base")
	data, err := os.ReadFile(lease)
	if err != nil || len(data) != 40 {
		t.Fatalf("lease damaged: err=%v len=%d", err, len(data))
	}
	if _, err := os.Stat(filepath.Join(state, "worktrees", "job-9", "file.txt")); err != nil {
		t.Errorf("worktree file lost: %v", err)
	}

	// Target checkout untouched.
	after := snapTree(t, target)
	if before != after {
		t.Error("target checkout changed during prune")
	}
}

// Task 1.2: no registry refuses before any deletion.
func TestPruneEmptyRegistryRefuses(t *testing.T) {
	target := t.TempDir()
	setRegistry(t) // no registry file
	old := time.Now().Add(-72 * time.Hour)
	plantPruneFixture(t, target, old)

	out, code := runCaptured(t, func() int { return Commands["prune"](nil) })
	if code != 2 {
		t.Errorf("exit = %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY: prune refused: no targets registered") {
		t.Errorf("refusal line missing:\n%s", out)
	}
	// Nothing deleted: consumed file still on disk.
	if names := dirNames(t, journal.StateDir(target)+"/inbox/9"); len(names) != 3 {
		t.Errorf("files deleted despite refusal: %v", names)
	}
}

// Task 1.2: one broken target is a loud line + exit 1 while the other
// target still prunes.
func TestPruneIsolatesFailingTarget(t *testing.T) {
	good := t.TempDir()
	bad := t.TempDir()
	setRegistry(t, good, bad)
	old := time.Now().Add(-72 * time.Hour)
	plantPruneFixture(t, good, old)

	// Poison the second target: its journal path is a file, so the
	// journal scan fails deterministically.
	badState := journal.StateDir(bad)
	if err := os.MkdirAll(badState, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badState, "journal"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, code := runCaptured(t, func() int {
		return Commands["prune"]([]string{"-keep", "24h"})
	})
	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "target="+bad+" failed after") {
		t.Errorf("no diagnosable failure line for bad target:\n%s", out)
	}
	if !strings.Contains(out, "target="+good+" removed=") {
		t.Errorf("healthy target not pruned/reported:\n%s", out)
	}
	// Healthy target's aged inbox file is gone.
	consumed := ""
	for _, de := range dirNames(t, filepath.Join(journal.StateDir(good), "inbox", "9")) {
		if strings.Contains(de, "old-done") {
			consumed = de
		}
	}
	if consumed != "" {
		t.Errorf("healthy target kept its aged file: %s", consumed)
	}
}

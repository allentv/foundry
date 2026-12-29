package journal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// olderThan reports whether path's mtime predates cutoff. Unreadable
// paths count as NOT older: retention never removes what it cannot
// inspect.
func olderThan(path string, cutoff time.Time) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	return fi.ModTime().Before(cutoff)
}

// Compact rewrites issue's journal, dropping only entries that are
// (a) older than cutoff by their recorded TS, (b) at or below the
// checkpoint watermark (already covered by the compacted summary), and
// (c) parseable. Unparseable lines are kept — replay quarantines them,
// and retention must not hide diagnostics. With no checkpoint nothing
// is dropped (design D3). Returns dropped and kept line counts; the
// rewrite is atomic (temp + rename) and a no-op when nothing qualifies.
func Compact(stateDir, issue string, cutoff time.Time) (dropped, kept int, err error) {
	l, err := Open(stateDir, issue)
	if err != nil {
		return 0, 0, err
	}
	ck, ok, err := l.ReadCheckpoint()
	if err != nil {
		return 0, 0, err
	}
	if !ok {
		// No checkpoint: every entry may still be in flight.
		entries, _, err := l.Replay()
		return 0, len(entries), err
	}
	lines, err := readLines(l.path())
	if err != nil {
		return 0, 0, err
	}
	var out []string
	for _, ln := range lines {
		var e Entry
		if json.Unmarshal([]byte(ln), &e) != nil || e.Seq == 0 {
			out = append(out, ln) // unparseable: keep for replay quarantine
			kept++
			continue
		}
		if e.Seq > ck.Seq {
			out = append(out, ln) // above the watermark: in flight
			kept++
			continue
		}
		ts, perr := time.Parse(time.RFC3339Nano, e.TS)
		if perr != nil || !ts.Before(cutoff) {
			out = append(out, ln)
			kept++
			continue
		}
		dropped++
	}
	if dropped == 0 {
		return 0, kept, nil
	}
	var b strings.Builder
	for _, ln := range out {
		b.WriteString(ln)
		b.WriteByte('\n')
	}
	if err := writeFileAtomic(l.path(), []byte(b.String())); err != nil {
		return 0, kept, err
	}
	return dropped, kept, nil
}

// PruneInbox removes aged inbox files for one issue: consumed messages,
// quarantined records, and orphaned temp files older than cutoff.
// Unconsumed `*.msg` files are never candidates, whatever their age
// (run-journal retention keep-list). Returns the removal count; the
// first failure stops this issue's pass with its path in the error.
func PruneInbox(stateDir, issue string, cutoff time.Time) (removed int, err error) {
	dir := filepath.Join(stateDir, "inbox", issue)
	des, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	for _, de := range des {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		prunable := strings.HasSuffix(name, ".msg.consumed") ||
			strings.HasSuffix(name, ".msg.quarantine") ||
			strings.HasSuffix(name, ".msg.tmp")
		if !prunable {
			continue
		}
		p := filepath.Join(dir, name)
		if !olderThan(p, cutoff) {
			continue
		}
		if err := os.Remove(p); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

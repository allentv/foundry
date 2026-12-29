package journal

import (
	"encoding/json"
	"path/filepath"
)

// Read returns every well-formed entry in issue's journal under
// stateDir, in sequence order. It is strictly read-only: unlike Open it
// never creates the journal directory, never truncates a torn tail, and
// never writes a quarantine file. A missing journal reads as an empty
// result with no error; a torn trailing line, a malformed complete
// line, and a non-monotonic duplicate are each skipped silently rather
// than reported (design: execution-graph D4 — the board's event-history
// projection must not create or mutate any state).
func Read(stateDir, issue string) ([]Entry, error) {
	if err := validIssue(issue); err != nil {
		return nil, err
	}
	lines, err := readLines(filepath.Join(stateDir, "journal", issue+".log"))
	if err != nil {
		return nil, err
	}
	var entries []Entry
	var lastSeq uint64
	for _, ln := range lines {
		var e Entry
		if json.Unmarshal([]byte(ln), &e) != nil {
			continue
		}
		if e.Seq == 0 || e.Kind == "" || e.Seq <= lastSeq {
			continue
		}
		entries = append(entries, e)
		lastSeq = e.Seq
	}
	return entries, nil
}

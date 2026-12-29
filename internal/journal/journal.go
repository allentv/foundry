// Package journal implements the factory's durable run history in the
// sibling <repo>-foundry/ state directory: an append-only JSONL journal
// per issue, checkpoint compaction, and the per-issue write-ahead inbox.
//
// Layout (all paths resolve inside the sibling state dir, never the
// target checkout):
//
//	<state>/journal/<issue>.log      append-only entries {seq, ts, kind, event_id?, payload}
//	<state>/journal/<issue>.ckpt     checkpoint {seq, summary}
//	<state>/journal/<issue>.quarantine  malformed complete entries found on replay
//	<state>/inbox/<issue>/           write-ahead message files
//
// Semantics (spec: run-journal, agent-inbox; design D1–D3, D5):
//   - Append-before-act: Append fsyncs the entry before returning, so a
//     step acting on an intent can only start after the intent is durable.
//   - Replay is ordered by seq; a torn trailing line (crash mid-append)
//     is skipped silently; a malformed *complete* line is quarantined
//     with a diagnosable note and never fed onward.
//   - Checkpoints bound recovery to checkpoint + tail.
//   - Inbox messages are deduped by source event ID, marked in place on
//     consumption, and validated at drain (boundary validation).
package journal

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Entry is one journal record: a single JSON object per line.
type Entry struct {
	Seq     uint64          `json:"seq"`
	TS      string          `json:"ts"`
	Kind    string          `json:"kind"`
	EventID string          `json:"event_id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Quarantined describes one malformed complete record found on replay:
// the line number, the raw line, and why it was rejected. Quarantined
// records are never fed to a consumer (design D5, boundary validation).
type Quarantined struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
	Raw    string `json:"raw"`
}

// StateDir returns the sibling state directory for a target checkout:
// the path with one trailing slash stripped plus the -foundry suffix
// (the same derivation claim uses).
func StateDir(target string) string {
	return strings.TrimRight(target, "/") + "-foundry"
}

// Log is one issue's journal under <state>/journal/.
type Log struct {
	dir     string // <state>/journal
	issue   string
	nextSeq uint64
}

// Open prepares the journal for issue under stateDir (the sibling
// <repo>-foundry directory), creating the journal directory on first
// use and scanning the log to resume the sequence. The issue is
// validated so a journal path can never escape the state dir.
func Open(stateDir, issue string) (*Log, error) {
	if err := validIssue(issue); err != nil {
		return nil, err
	}
	dir := filepath.Join(stateDir, "journal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &Log{dir: dir, issue: issue, nextSeq: 1}
	// Crash recovery for the physical log: drop a torn trailing line so
	// the next append never merges into it (replay skips it read-only;
	// Open makes it physically gone).
	if err := truncateTornTail(l.path()); err != nil {
		return nil, err
	}
	// Resume the sequence from the last parseable entry; a torn tail and
	// malformed complete lines do not consume a sequence.
	if lines, err := readLines(l.path()); err == nil {
		for _, ln := range lines {
			var e Entry
			if json.Unmarshal([]byte(ln), &e) == nil && e.Seq >= l.nextSeq {
				l.nextSeq = e.Seq + 1
			}
		}
	}
	return l, nil
}

func (l *Log) path() string { return filepath.Join(l.dir, l.issue+".log") }

// Path returns the journal file's location (tests and diagnostics).
func (l *Log) Path() string { return l.path() }

// NextSeq returns the sequence the next Append will use.
func (l *Log) NextSeq() uint64 { return l.nextSeq }

// Append durably records one entry: it is fsynced to the log before
// Append returns, so any step acting on the intent it records can only
// begin after the intent is on disk (spec: entries are written before
// the action they authorize).
func (l *Log) Append(kind, eventID string, payload any) (Entry, error) {
	if kind == "" {
		return Entry{}, errors.New("journal: empty entry kind")
	}
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return Entry{}, fmt.Errorf("journal: marshal payload: %w", err)
		}
		raw = b
	}
	e := Entry{
		Seq:     l.nextSeq,
		TS:      nowRFC3339Nano(),
		Kind:    kind,
		EventID: eventID,
		Payload: raw,
	}
	line, err := json.Marshal(e)
	if err != nil {
		return Entry{}, err
	}
	if err := appendLineDurable(l.path(), line); err != nil {
		return Entry{}, err
	}
	l.nextSeq++
	return e, nil
}

// Replay returns every complete entry in sequence order plus the
// malformed complete entries it quarantined along the way. A torn
// trailing line (no final newline) is skipped silently; every other
// malformed line is quarantined and never fed onward. The quarantine is
// persisted to <issue>.quarantine (rewritten per replay, so it is
// idempotent) and returned for the caller's diagnosable note.
func (l *Log) Replay() (entries []Entry, quarantined []Quarantined, err error) {
	return l.replay(0, false)
}

// ReplayAfter implements checkpoint recovery: only entries with seq >
// watermark are validated, returned, and (when malformed) quarantined.
// Entries at or below the watermark were consumed by the checkpoint and
// are never processed again (spec: recovery reads checkpoint + tail
// only). A line that cannot yield a sequence at all is still
// quarantined — its position is unknowable, so it is loud, not silent.
func (l *Log) ReplayAfter(watermark uint64) (entries []Entry, quarantined []Quarantined, err error) {
	return l.replay(watermark, true)
}

func (l *Log) replay(watermark uint64, skipConsumed bool) ([]Entry, []Quarantined, error) {
	lines, err := readLines(l.path())
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	var entries []Entry
	var quarantined []Quarantined
	lastSeq := watermark
	for i, ln := range lines {
		var e Entry
		if err := json.Unmarshal([]byte(ln), &e); err != nil {
			quarantined = append(quarantined, Quarantined{
				Line: i + 1, Reason: "invalid JSON: " + err.Error(), Raw: ln,
			})
			continue
		}
		if skipConsumed && e.Seq <= watermark {
			continue // consumed by the checkpoint: never re-read
		}
		if e.Seq == 0 || e.Kind == "" {
			quarantined = append(quarantined, Quarantined{
				Line: i + 1,
				Reason: fmt.Sprintf("incomplete record (seq=%d kind=%q)",
					e.Seq, e.Kind),
				Raw: ln,
			})
			continue
		}
		if e.Seq <= lastSeq {
			quarantined = append(quarantined, Quarantined{
				Line: i + 1,
				Reason: fmt.Sprintf("sequence %d not monotonic (after %d)",
					e.Seq, lastSeq),
				Raw: ln,
			})
			continue
		}
		entries = append(entries, e)
		lastSeq = e.Seq
	}
	if err := l.writeQuarantine(quarantined); err != nil {
		return nil, nil, err
	}
	return entries, quarantined, nil
}

// QuarantinePath returns the quarantine file's location.
func (l *Log) QuarantinePath() string {
	return filepath.Join(l.dir, l.issue+".quarantine")
}

// writeQuarantine persists the replay's findings (rewritten whole, so
// repeated replays of a static log produce the same file) and removes a
// stale quarantine when the log is clean.
func (l *Log) writeQuarantine(q []Quarantined) error {
	p := l.QuarantinePath()
	if len(q) == 0 {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var b strings.Builder
	for _, rec := range q {
		line, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return os.WriteFile(p, []byte(b.String()), 0o644)
}

// validIssue accepts only names that cannot escape the state dir.
func validIssue(issue string) error {
	if issue == "" {
		return errors.New("journal: empty issue")
	}
	if strings.ContainsAny(issue, `/\`) || issue == ".." || strings.HasPrefix(issue, ".") {
		return fmt.Errorf("journal: unsafe issue name %q", issue)
	}
	return nil
}

// readLines splits a log into lines, dropping a torn trailing line (no
// final newline) and blank lines. A missing file reads as no lines.
func readLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	// Torn tail: only a trailing newline marks a complete final record;
	// everything after the last newline is an incomplete record.
	if cut := strings.LastIndexByte(string(data), '\n'); cut < 0 {
		return nil, nil
	} else {
		data = data[:cut+1]
	}
	var out []string
	for _, ln := range strings.Split(string(data), "\n") {
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out, nil
}

// appendLineDurable appends one whole line with a single O_APPEND write
// and fsyncs it (design D1: atomicity is per-entry; design risks: OS
// O_APPEND single-line writes keep entries whole).
func appendLineDurable(path string, line []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// slug derives the filesystem-safe, deterministic name for a source
// event ID: the sanitized readable prefix plus a hash suffix, so two
// different IDs can never collide after sanitizing (dedupe key = source
// event ID, design D3).
func slug(eventID string) string {
	var b strings.Builder
	for _, r := range eventID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9', r == '-', r == '.', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		if b.Len() >= 64 {
			break
		}
	}
	sum := sha256.Sum256([]byte(eventID))
	return fmt.Sprintf("%s-%x", b.String(), sum[:6])
}

// truncateTornTail removes an incomplete trailing line (a file not
// ending in a newline), keeping every complete record. A missing or
// complete file is untouched.
func truncateTornTail(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(data) == 0 || data[len(data)-1] == '\n' {
		return nil
	}
	cut := strings.LastIndexByte(string(data), '\n')
	if cut < 0 {
		return os.Remove(path)
	}
	return os.Truncate(path, int64(cut+1))
}

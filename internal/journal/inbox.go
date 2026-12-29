package journal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Message is one write-ahead inbox record: durably written by a
// producer before any step acts on it, keyed by its source event ID
// (design D2, D3).
type Message struct {
	EventID string          `json:"event_id"`
	Kind    string          `json:"kind"`
	TS      string          `json:"ts"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ErrDuplicate reports that a message with this source event ID already
// exists (live or consumed): the write is deduped, not an error.
var ErrDuplicate = errors.New("journal: event already recorded")

// Inbox is one issue's message directory under <state>/inbox/<issue>/.
type Inbox struct {
	dir string
}

// OpenInbox prepares the inbox for issue under stateDir, creating the
// directory on first use.
func OpenInbox(stateDir, issue string) (*Inbox, error) {
	if err := validIssue(issue); err != nil {
		return nil, err
	}
	dir := filepath.Join(stateDir, "inbox", issue)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Inbox{dir: dir}, nil
}

// Dir returns the inbox directory (tests and diagnostics).
func (ib *Inbox) Dir() string { return ib.dir }

func (ib *Inbox) livePath(eventID string) string {
	return filepath.Join(ib.dir, slug(eventID)+".msg")
}

func (ib *Inbox) consumedPath(eventID string) string {
	return ib.livePath(eventID) + ".consumed"
}

// Write durably records m (temp file + fsync + rename, so a crash
// never leaves a partial message under the live name). Dedupe is by
// source event ID: an event already live or consumed returns
// ErrDuplicate and writes nothing — at-least-once delivery with
// exactly-once effects (spec: messages are written before consumption).
func (ib *Inbox) Write(m Message) error {
	if m.EventID == "" || m.Kind == "" {
		return errors.New("journal: message needs event_id and kind")
	}
	if _, err := os.Stat(ib.livePath(m.EventID)); err == nil {
		return ErrDuplicate
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Stat(ib.consumedPath(m.EventID)); err == nil {
		return ErrDuplicate
	} else if !os.IsNotExist(err) {
		return err
	}
	if m.TS == "" {
		m.TS = nowRFC3339Nano()
	}
	line, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writeFileAtomic(ib.livePath(m.EventID), line)
}

// Drain lists the unconsumed messages ordered by (ts, name), validating
// every record before delivery: a malformed *complete* message is
// renamed to *.quarantine — loud, diagnosable, never delivered (design
// D5 boundary validation) — and reported in quarantined. A torn tail
// cannot occur (writes are atomic) but an interrupted temp file is
// ignored.
func (ib *Inbox) Drain() (live []Message, quarantined []Quarantined, err error) {
	des, err := os.ReadDir(ib.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	type ordered struct {
		m Message
		n string
	}
	var got []ordered
	for _, de := range des {
		name := de.Name()
		if de.IsDir() || filepath.Ext(name) != ".msg" {
			continue // .consumed, .quarantine, stray .tmp: not live
		}
		data, rerr := os.ReadFile(filepath.Join(ib.dir, name))
		var m Message
		switch {
		case rerr != nil:
			return nil, nil, rerr
		case json.Unmarshal(data, &m) != nil:
			quarantined = appendQuarantine(ib.dir, name, data, "invalid JSON", quarantined)
			continue
		case m.EventID == "" || m.Kind == "":
			quarantined = appendQuarantine(ib.dir, name, data,
				fmt.Sprintf("incomplete record (event_id=%q kind=%q)", m.EventID, m.Kind),
				quarantined)
			continue
		}
		got = append(got, ordered{m: m, n: name})
	}
	sort.Slice(got, func(i, j int) bool {
		if got[i].m.TS != got[j].m.TS {
			return got[i].m.TS < got[j].m.TS
		}
		return got[i].n < got[j].n
	})
	for _, g := range got {
		live = append(live, g.m)
	}
	return live, quarantined, nil
}

// Consume marks m as consumed (rename to *.msg.consumed) so the set of
// unconsumed messages equals the work authorized but not yet acted on.
// It is idempotent: an already-consumed or vanished message is a no-op.
// The journal's recorded history is never modified (spec: consuming
// MUST NOT modify the journal).
func (ib *Inbox) Consume(m Message) error {
	live := ib.livePath(m.EventID)
	if _, err := os.Stat(live); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.Rename(live, ib.consumedPath(m.EventID))
}

// appendQuarantine renames the malformed message out of the live set
// and records a diagnosable note for the drain caller.
func appendQuarantine(dir, name string, data []byte, reason string, into []Quarantined) []Quarantined {
	_ = os.Rename(filepath.Join(dir, name), filepath.Join(dir, name+".quarantine"))
	return append(into, Quarantined{Line: 0, Reason: reason + " in " + name, Raw: string(data)})
}

// writeFileAtomic writes payload to a temp file in the same directory,
// fsyncs it, and renames it onto path (per-record atomicity, design D1).
func writeFileAtomic(path string, payload []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// nowRFC3339Nano is the timestamp source for entries and messages.
func nowRFC3339Nano() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

package journal

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// DefaultCheckpointTail is the bound on unconsumed tail entries before
// MaybeCheckpoint compacts (design D7: bounded replay without waiting
// for session end).
const DefaultCheckpointTail = 64

// Checkpoint is the compaction watermark: replay = summary + entries
// with seq > Seq (design D7). It never touches the inbox.
type Checkpoint struct {
	Seq     uint64 `json:"seq"`
	Summary string `json:"summary"`
}

func (l *Log) ckptPath() string { return filepath.Join(l.dir, l.issue+".ckpt") }

// CkptPath returns the checkpoint file's location (tests and diagnostics).
func (l *Log) CkptPath() string { return l.ckptPath() }

// ReadCheckpoint returns the last checkpoint, or ok=false when none has
// been written.
func (l *Log) ReadCheckpoint() (ck Checkpoint, ok bool, err error) {
	data, err := os.ReadFile(l.ckptPath())
	if err != nil {
		if os.IsNotExist(err) {
			return Checkpoint{}, false, nil
		}
		return Checkpoint{}, false, err
	}
	if err := json.Unmarshal(data, &ck); err != nil {
		return Checkpoint{}, false, err
	}
	return ck, true, nil
}

// ReadCheckpointOf returns issue's checkpoint under stateDir — the
// strictly read-only sibling of the method form: it never creates the
// journal directory, never truncates, never quarantines (the same
// contract as Read, for projections that only read state).
func ReadCheckpointOf(stateDir, issue string) (ck Checkpoint, ok bool, err error) {
	if err := validIssue(issue); err != nil {
		return Checkpoint{}, false, err
	}
	data, err := os.ReadFile(filepath.Join(stateDir, "journal", issue+".ckpt"))
	if err != nil {
		if os.IsNotExist(err) {
			return Checkpoint{}, false, nil
		}
		return Checkpoint{}, false, err
	}
	if err := json.Unmarshal(data, &ck); err != nil {
		return Checkpoint{}, false, err
	}
	return ck, true, nil
}

// WriteCheckpoint records the compaction watermark durably. Callers
// trigger it when the tail since the last checkpoint exceeds a bound
// (MaybeCheckpoint) or at session end (spec: checkpoints bound recovery
// replay).
func (l *Log) WriteCheckpoint(seq uint64, summary string) error {
	line, err := json.Marshal(Checkpoint{Seq: seq, Summary: summary})
	if err != nil {
		return err
	}
	return os.WriteFile(l.ckptPath(), line, 0o644)
}

// MaybeCheckpoint compacts when the tail since the last checkpoint
// reaches tailBound entries (<=0 uses DefaultCheckpointTail). It
// returns true when a checkpoint was written. summary is the compacted
// run context (what's done, what's in flight, current verdict state).
func (l *Log) MaybeCheckpoint(summary string, tailBound int) (bool, error) {
	if tailBound <= 0 {
		tailBound = DefaultCheckpointTail
	}
	ck, ok, err := l.ReadCheckpoint()
	if err != nil {
		return false, err
	}
	var watermark uint64
	if ok {
		watermark = ck.Seq
	}
	entries, _, err := l.replay(watermark, true)
	if err != nil {
		return false, err
	}
	if len(entries) < tailBound {
		return false, nil
	}
	return true, l.WriteCheckpoint(entries[len(entries)-1].Seq, summary)
}

// Recovery is the checkpoint-plus-tail read: the compacted summary, the
// entries after the watermark, and any quarantined records found in the
// tail. It is one concept — a terminated run's rebuildable context —
// so it travels as a single value.
type Recovery struct {
	Summary     string
	Entries     []Entry
	Quarantined []Quarantined
}

// Tail rebuilds in-flight context: the last checkpoint plus only the
// entries after it (spec: restart replays only the tail). With no
// checkpoint it reads the full log. Malformed entries at or above the
// watermark are quarantined as in ReplayAfter.
func (l *Log) Tail() (Recovery, error) {
	ck, ok, err := l.ReadCheckpoint()
	if err != nil {
		return Recovery{}, err
	}
	var rec Recovery
	if ok {
		rec.Summary = ck.Summary
	}
	rec.Entries, rec.Quarantined, err = l.ReplayAfter(ck.Seq)
	return rec, err
}

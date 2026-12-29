package dispatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// deliveryMu serializes the write-ahead critical section (prepare →
// record → spawn) per process, so a double delivery — the same source
// event reaching two pool workers at once — converges to exactly one
// message, one journal entry, and one spawn (task 3.2, concurrency
// safe under the race detector). Shards own their state; this lock
// guards only the shared inbox/journal files' decision window.
var deliveryMu sync.Mutex

// prepareDelivery is the write-ahead precondition shared by every
// follow-up path (design D6): it durably writes the inbox message
// (deduped by source event ID — an existing live or consumed message
// satisfies the precondition) and reports whether the journal already
// records this source event.
//
// recorded=true means the event was already offered: the message is in
// the queue (or was consumed) and no further spawn/record is due —
// that is what makes double delivery converge to one effect.
func prepareDelivery(target, issue string, msg journal.Message) (log *journal.Log, recorded bool, err error) {
	state := journal.StateDir(target)
	inbox, err := journal.OpenInbox(state, issue)
	if err != nil {
		return nil, false, fmt.Errorf("write-ahead: open inbox: %w", err)
	}
	log, err = journal.Open(state, issue)
	if err != nil {
		return nil, false, fmt.Errorf("write-ahead: open journal: %w", err)
	}
	if err := inbox.Write(msg); err != nil && !errors.Is(err, journal.ErrDuplicate) {
		return nil, false, fmt.Errorf("write-ahead: message not durable, dispatch refused: %w", err)
	}
	entries, _, err := log.Replay()
	if err != nil {
		return nil, false, fmt.Errorf("write-ahead: journal replay: %w", err)
	}
	for _, e := range entries {
		if e.EventID == msg.EventID {
			return log, true, nil
		}
	}
	return log, false, nil
}

// writeAheadSpawn is the write-ahead spawn seam (task 2.1, design D6):
// the inbox message is a required argument, and the durable message
// write plus the journal delivery entry always happen before any spawn
// through execx. Forgetting the write is impossible at this API — the
// spawn is unreachable without it.
//
// Order and crash windows:
//
//  1. inbox.Write(msg)         crash -> message durable and unconsumed:
//     recovery or the next pass delivers it.
//  2. journal delivery entry   (skipped when the event is already
//     recorded — the queue holds it).
//  3. execx.Start (detached)   crash -> same as (1); if the journal has
//     no delivery entry yet, the next pass
//     re-detects the event and spawns then.
//
// spawned reports whether this call actually offered the event; false
// with a nil error means it was already recorded (converged, no work).
func writeAheadSpawn(target, issue string, msg journal.Message, argv []string) (spawned bool, err error) {
	deliveryMu.Lock()
	defer deliveryMu.Unlock()
	return writeAheadSpawnLocked(target, issue, msg, argv)
}

func writeAheadSpawnLocked(target, issue string, msg journal.Message, argv []string) (spawned bool, err error) {
	log, recorded, err := prepareDelivery(target, issue, msg)
	if err != nil {
		return false, err
	}
	if recorded {
		return false, nil
	}
	// The journal entry carries the EVENT's own kind (comment/verdict/
	// label) so later readers — the watchdog's rounds, the label level —
	// find their evidence by kind; the payload stays FLAT (event fields
	// plus argv) because those readers parse it directly.
	payload := map[string]any{}
	if len(msg.Payload) > 0 {
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			return false, fmt.Errorf("write-ahead: payload: %w", err)
		}
	}
	payload["argv"] = argv
	if _, err := log.Append(msg.Kind, msg.EventID, payload); err != nil {
		return false, fmt.Errorf("write-ahead: journal delivery entry: %w", err)
	}
	if err := spawnDetached(target, issue, argv); err != nil {
		return false, fmt.Errorf("write-ahead: spawn: %w", err)
	}
	return true, nil
}

// recordEvent enqueues an event with no follow-up spawn (queued-only):
// the message is durable and the journal records it as reconciled, so
// later passes do not re-detect it, while the agent still inherits it
// from the inbox at session start.
func recordEvent(target, issue string, msg journal.Message) (recorded bool, err error) {
	deliveryMu.Lock()
	defer deliveryMu.Unlock()
	return recordEventLocked(target, issue, msg)
}

func recordEventLocked(target, issue string, msg journal.Message) (recorded bool, err error) {
	log, already, err := prepareDelivery(target, issue, msg)
	if err != nil {
		return false, err
	}
	if already {
		return false, nil
	}
	// Queued-only: same event kind, the event's own payload, no argv —
	// recorded, never spawned.
	var payload any
	if len(msg.Payload) > 0 {
		payload = msg.Payload
	}
	if _, err := log.Append(msg.Kind, msg.EventID, payload); err != nil {
		return false, fmt.Errorf("write-ahead: journal entry: %w", err)
	}
	return true, nil
}

// spawnDetached launches the foundry CLI entry point detached (argv[0]
// is the CLI verb), logging to <state>/logs/ — a follow-up runs a full
// agent workflow, so the watch tick never waits for it (board precedent:
// detached spawn through internal/execx).
func spawnDetached(target, issue string, argv []string) error {
	if len(argv) == 0 {
		return errors.New("spawn: empty argv")
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate foundry executable: %w", err)
	}
	state := journal.StateDir(target)
	logs := filepath.Join(state, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		return err
	}
	logFile := filepath.Join(logs, fmt.Sprintf("%s-%s-%d.log",
		issue, argv[0], time.Now().UnixNano()))
	return execx.Start(target, exe, logFile, argv...)
}

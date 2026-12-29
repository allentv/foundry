package dispatch

import (
	"fmt"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

func init() { register("recover", runRecover) }

// runRecover is the replacement session's entry point (task 2.2,
// design D6 recovery flow), in order:
//
//  1. resume the lease through claim's existing semantics,
//  2. drain the write-ahead inbox — announce every unconsumed message
//     or the explicit emptiness, loudly reporting any quarantined
//     message,
//  3. rebuild context from checkpoint + tail (quarantined journal
//     records reported, never fed onward),
//  4. reconcile against live GitHub state so anything missed while the
//     session was down is enqueued before the agent starts work.
//
// Fail directions: a lease refusal is a hard failure (claim's own
// contract propagates as its exit code); a missing GitHub credential
// skips reconciliation with a loud FOUNDRY: line instead of blocking
// recovery of the surviving queue — the next watch pass reconciles.
// A failed reconcile is a diagnosable non-zero exit (FOUNDRY: line
// with its phase), while everything already announced stays true.
func runRecover(_ []string) int {
	target := trimRepo(execx.RequireEnv("TARGET_REPO"))
	issue := execx.RequireEnv("ISSUE")
	state := journal.StateDir(target)

	// 1. Resume the lease (hard failure on refusal).
	if code := Commands["claim"](nil); code != 0 {
		return code
	}

	// 2. Drain the inbox: the surviving queue, exactly as the session
	// inherits it.
	ib, err := journal.OpenInbox(state, issue)
	if err != nil {
		fmt.Printf("FOUNDRY: recover: inbox: %v\n", err)
		return 1
	}
	live, quarantined, err := ib.Drain()
	if err != nil {
		fmt.Printf("FOUNDRY: recover: inbox: %v\n", err)
		return 1
	}
	if len(live) == 0 {
		fmt.Printf("FOUNDRY: recover: inbox empty\n")
	}
	for _, m := range live {
		fmt.Printf("FOUNDRY: recover: inbox %s %s\n", m.Kind, m.EventID)
	}
	for _, q := range quarantined {
		fmt.Printf("FOUNDRY: recover: quarantined message: %s\n", q.Reason)
	}

	// 3. Rebuild context: checkpoint + tail only.
	log, err := journal.Open(state, issue)
	if err != nil {
		fmt.Printf("FOUNDRY: recover: journal: %v\n", err)
		return 1
	}
	rec, err := log.Tail()
	if err != nil {
		fmt.Printf("FOUNDRY: recover: journal: %v\n", err)
		return 1
	}
	if ck, ok, err := log.ReadCheckpoint(); err != nil {
		fmt.Printf("FOUNDRY: recover: checkpoint: %v\n", err)
		return 1
	} else if ok {
		fmt.Printf("FOUNDRY: recover: checkpoint seq=%d summary=%q\n", ck.Seq, ck.Summary)
	} else {
		fmt.Printf("FOUNDRY: recover: no checkpoint\n")
	}
	fmt.Printf("FOUNDRY: recover: tail entries=%d quarantined=%d\n",
		len(rec.Entries), len(rec.Quarantined))
	for _, q := range rec.Quarantined {
		fmt.Printf("FOUNDRY: recover: quarantined journal record (line %d): %s\n",
			q.Line, q.Reason)
	}

	// 4. Reconcile the live level (credential-gated).
	self, err := selfLogin(target)
	if err != nil {
		fmt.Printf("FOUNDRY: recover: reconcile skipped: GitHub credential unavailable: %v\n", err)
		return 0
	}
	s := &shardState{target: target}
	reconcileTarget(s, self, newTokenBucket(defaultWatchRate, defaultWatchBurst))
	if s.err != nil {
		fmt.Printf("FOUNDRY: recover: target=%s failed at %s: %s\n",
			s.target, s.phase, s.err)
		return 1
	}
	fmt.Printf("FOUNDRY: recover: reconcile events=%d ignored=%d queued=%d spawned=%d\n",
		s.events, s.ignored, s.queued, s.spawned)
	return 0
}

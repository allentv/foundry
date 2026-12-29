package dispatch

import (
	"flag"
	"fmt"

	"github.com/allentv/foundry/internal/journal"
	"github.com/allentv/foundry/internal/registry"
	"github.com/allentv/foundry/internal/watchdog"
)

// Watch tuning defaults: a small bounded pool over targets and one
// shared GitHub budget. Flag-tunable per tick; the pool never exceeds
// one worker per target (design D4).
const (
	defaultWatchWorkers = 4
	defaultWatchRate    = 1.0 // gh queries per second, shared
	defaultWatchBurst   = 5.0
)

func init() {
	register("watch", runWatch)
}

// runWatch is the reconciler's scheduled entry point (task 3.3): one
// pass per tick over every target in the registry — fetch the live
// level, diff against the journal, write-ahead messages, spawn
// follow-ups — then report per target. The command itself performs no
// GitHub writes; every gh query is a read through the shared limiter.
//
// Exit codes: 2 = misconfiguration (no targets, no usable credential —
// refused before anything is recorded); 1 = one or more targets failed
// this pass (each failure printed as a FOUNDRY: line with its phase);
// 0 = every target reconciled.
func runWatch(args []string) int {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	workers := fs.Int("workers", defaultWatchWorkers, "parallel repo passes per tick")
	rate := fs.Float64("rate", defaultWatchRate, "shared gh queries per second")
	burst := fs.Float64("burst", defaultWatchBurst, "rate limiter burst")
	ttl := fs.Duration("ttl", watchdog.DefaultTTL,
		"watchdog progress TTL for this pass (stale threshold)")
	roundCap := fs.Int("round-cap", watchdog.DefaultRoundCap,
		"identical verdict rounds with no push before a NACK escalation")
	if err := fs.Parse(args); err != nil {
		fmt.Printf("FOUNDRY: watch refused: %v\n", err)
		return 2
	}
	if *ttl <= 0 || *roundCap < 1 {
		fmt.Printf("FOUNDRY: watch refused: -ttl and -round-cap must be positive (ttl=%s round-cap=%d)\n",
			*ttl, *roundCap)
		return 2
	}
	// Flag defaults are the watchdog's own constants, so an untuned
	// invocation behaves exactly as before the flags existed.
	wdCfg := watchdog.Config{TTL: *ttl, RoundCap: *roundCap}

	targets := registry.Read()
	if len(targets) == 0 {
		fmt.Printf("FOUNDRY: watch refused: no targets registered in %s\n", registry.Path())
		return 2
	}

	// Credential preflight before anything is recorded: no identity, no
	// pass (spec: refuses with exit 2 naming the missing prerequisite,
	// records nothing as reconciled).
	self, err := selfLogin(targets[0])
	if err != nil {
		fmt.Printf("FOUNDRY: watch refused: GitHub credential unavailable: %v\n", err)
		return 2
	}

	lim := newTokenBucket(*rate, *burst)
	outcomes := runPool(targets, *workers, func(s *shardState) {
		reconcileTarget(s, self, lim)
	})

	exit := 0
	for _, o := range outcomes {
		if o.Err != "" {
			fmt.Printf("FOUNDRY: watch: target=%s failed at %s: %s\n",
				o.Target, o.Phase, o.Err)
			exit = 1
			continue
		}
		fmt.Printf("FOUNDRY: watch: target=%s events=%d ignored=%d queued=%d spawned=%d\n",
			o.Target, o.Events, o.Ignored, o.Queued, o.Spawned)
	}

	// Watchdog pass (task 4.3, design D4/D8): after the pool,
	// sequentially, sibling-dir reads only — evaluate every target's
	// claims and apply each decision through the handoff's fixed
	// park path (label + one evidence comment + one journal entry,
	// idempotent per episode). Escalations are outcomes, not pass
	// failures; an application failure or a target-level evaluation
	// failure is a diagnosable non-zero tick.
	for _, target := range targets {
		for _, d := range watchdog.Evaluate(wdCfg, journal.StateDir(target)) {
			if d.Issue == "" {
				fmt.Printf("FOUNDRY: watch: watchdog evaluation failed target=%s: %s\n",
					target, d.Reason)
				exit = 1
				continue
			}
			if err := applyEscalation(target, d); err != nil {
				fmt.Printf("FOUNDRY: watch: escalation failed target=%s issue=%s: %v\n",
					target, d.Issue, err)
				exit = 1
				continue
			}
			fmt.Printf("FOUNDRY: watch: escalated #%s (%s): %s\n", d.Issue, d.Kind, d.Reason)
		}
	}
	return exit
}

package dispatch

import (
	"fmt"
	"sync"
	"time"
)

// tokenBucket is the shared stdlib rate limiter every worker draws
// tokens from (design D4: one GitHub budget regardless of worker count;
// hand-rolled because new dependencies are forbidden). Backoff lets a
// 403/rate-limit response push the shared horizon forward, so
// parallelism never exceeds one budget.
type tokenBucket struct {
	mu        sync.Mutex
	rate      float64 // tokens per second
	burst     float64
	tokens    float64
	last      time.Time
	holdUntil time.Time
}

func newTokenBucket(rate, burst float64) *tokenBucket {
	return &tokenBucket{
		rate:   rate,
		burst:  burst,
		tokens: burst,
		last:   time.Now(),
	}
}

// Wait blocks until one token is available. Inside a testing/synctest
// bubble the sleep is virtual, so backoff tests run in milliseconds.
func (b *tokenBucket) Wait() {
	for {
		b.mu.Lock()
		now := time.Now()
		if until := b.holdUntil.Sub(now); until > 0 {
			b.mu.Unlock()
			time.Sleep(until)
			continue
		}
		if b.tokens < b.burst {
			b.tokens += now.Sub(b.last).Seconds() * b.rate
			if b.tokens > b.burst {
				b.tokens = b.burst
			}
		}
		b.last = now
		if b.tokens >= 1 {
			b.tokens--
			b.mu.Unlock()
			return
		}
		need := (1 - b.tokens) / b.rate
		b.mu.Unlock()
		time.Sleep(time.Duration(need * float64(time.Second)))
	}
}

// Backoff pushes the shared availability horizon forward by d — one
// worker's rate-limit response slows every worker (design D4).
func (b *tokenBucket) Backoff(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if h := time.Now().Add(d); h.After(b.holdUntil) {
		b.holdUntil = h
	}
}

// shardState is one repo's pass state. It is owned exclusively by its
// worker goroutine for the duration of the pass (D5 actor ownership:
// shards exchange only copied values on channels — never pointers into
// another shard's state).
type shardState struct {
	target  string
	phase   string
	events  int
	ignored int
	queued  int
	spawned int
	err     error
}

// shardOutcome is the copied result a worker publishes for the tick's
// diagnosis. Err is the structured exit reason ({target, phase, error})
// a panicking shard is recovered into at the worker boundary (D5
// let-it-crash): siblings complete, the process survives.
type shardOutcome struct {
	Target  string
	Phase   string
	Err     string
	Events  int
	Ignored int
	Queued  int
	Spawned int
}

func (s *shardState) outcome() shardOutcome {
	o := shardOutcome{
		Target: s.target, Phase: s.phase,
		Events: s.events, Ignored: s.ignored,
		Queued: s.queued, Spawned: s.spawned,
	}
	if s.err != nil {
		o.Err = s.err.Error()
	}
	return o
}

// runPool runs pass over targets with a bounded worker pool: up to
// workers shards run concurrently, each shard's repo pass strictly
// sequential inside (design D4 — wall-clock per tick ≈ slowest repo,
// every journal/inbox file exactly one writer per tick). Outcomes are
// returned in target order. A panicking shard is recovered at the
// worker boundary with its phase as the structured exit reason; sibling
// shards complete unaffected.
func runPool(targets []string, workers int, pass func(s *shardState)) []shardOutcome {
	if workers < 1 {
		workers = 1
	}
	if workers > len(targets) {
		workers = len(targets)
	}
	outcomes := make([]shardOutcome, len(targets))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(i int, t string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s := &shardState{target: t, phase: "start"}
			defer func() {
				if r := recover(); r != nil {
					// Structured exit reason {target, phase, error}: s.phase
					// still holds the phase the shard died in (D5).
					s.err = fmt.Errorf("panic: %v", r)
				}
				outcomes[i] = s.outcome()
			}()
			pass(s)
		}(i, t)
	}
	wg.Wait()
	return outcomes
}

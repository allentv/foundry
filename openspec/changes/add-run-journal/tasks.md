# Tasks

## 1. Journal, checkpoints, and inbox core

- [ ] 1.1 Implement the sibling-dir journal (`journal/<issue>.log`, JSONL,
      monotonic `seq`, ordered replay, torn-tail skip, loud quarantine of
      malformed *complete* entries) as Go code in the shared layout, with
      tests proving: replay order, torn trailing entry ignored, malformed
      complete entry quarantined with a diagnosable note (never silently
      skipped or fed onward), and zero paths written into a temp target
      checkout
- [ ] 1.2 Implement checkpoint write/read (`journal/<issue>.ckpt`:
      `{seq, summary}`, trigger at bounded tail size and session end) and
      verify a test where recovery reads checkpoint + tail only — entries
      ≤ the watermark are never re-read
- [ ] 1.3 Implement the inbox (`inbox/<issue>/`: write-ahead message files
      with source event IDs, drain listing, consume marking, dedupe by
      event ID) and verify with tests for at-least-once delivery producing
      exactly-once effects, unconsumed sets surviving a simulated
      termination, and a malformed message record quarantined at drain
      rather than delivered (boundary validation, D5)
- [ ] 1.4 Add the extension session-start hook announcing the drained inbox
      (or its explicit emptiness) plus the last checkpoint, respecting the
      loader's no-`x://`-regex constraint, and verify by starting a session
      against a seeded inbox and observing the announcement

## 2. Write-ahead dispatch seam and recovery

- [ ] 2.1 Add the dispatch helper whose spawn requires the inbox message:
      it appends the journal delivery entry and writes the message before
      spawning through `internal/execx`, and verify with swapped-execx
      tests that a spawn is impossible without a prior durable write and
      that a simulated crash between write and spawn loses nothing
- [ ] 2.2 Add the recovery entry point (resume lease via existing claim
      semantics → drain inbox → rebuild context from checkpoint + tail →
      reconcile against live GitHub state) and verify with a crash-sim
      test: kill mid-run, restart, and assert the replacement inherits
      exactly the unconsumed queue and the in-flight intent

## 3. Event reconciler

- [ ] 3.1 Implement the level-based diff (live PR review comments, verdict
      labels, issue labels vs journal-recorded state) producing inbox
      messages keyed by source event IDs, with tests showing two events
      missed during downtime are both enqueued in order on the first pass
      after restart — run under `go test -race` for these reconciliation
      packages, and run the diff/reconcile tests inside a
      `testing/synctest` bubble (stable on the pinned go1.26 toolchain) so
      any goroutine that fails to return fails the test
- [ ] 3.2 Implement the follow-up dispatch (spawn existing CLI entry
      points only; the watch command itself performs no GitHub writes) and
      verify via swapped-execx tests that transitions spawn the right
      entry-point command and that double delivery converges to one effect
      under the worker pool (concurrency-safe fake; single-worker runs
      where order is asserted), that `internal/execx`'s default path
      holds no shared mutable state (goroutine-safe under the pool), that
      a panicking shard is recovered at the worker boundary with a
      structured exit reason while sibling shards complete (D5 let-it-
      crash), and that these pool tests pass under `go test -race` — with
      the pool + shared rate-limiter tests inside a `testing/synctest`
      bubble: leak detection is automatic (undrained pool fails the test)
      and the bubble's fake clock makes limiter backoff tests run in
      milliseconds with no real sleeps
- [ ] 3.3 Author `dagu/watch.yaml` (cron schedule mirroring `report.yaml`),
      wire `foundry dispatch watch` (no repo param: registry-driven,
      bounded worker pool, shard-by-repo with sequential passes,
      shared stdlib rate limiter), and verify: `dagu dry dagu/watch.yaml`
      passes, a run without credentials refuses with exit 2 naming the
      missing prerequisite (nothing recorded as reconciled), one pass =
      one rate-bounded tick, and a multi-target pass with one failing
      target still reconciles the others (per-target isolation test)
- [ ] 3.4 Document the watch loop (README section: coverage, cadence,
      level-based semantics, token-mount hygiene) and verify the greps and
      named commands in the doc match the shipped CLI

## 4. Run watchdog

- [ ] 4.1 Implement progress-TTL evaluation (journal write / worktree
      commit / lease touch all count as progress) and idempotent escalation
      keyed by episode ID through the existing
      label+comment code path, with tests showing two passes over the same
      stale claim produce exactly one escalation comment and an active
      claim is untouched
- [ ] 4.2 Implement NACK-loop detection (same verdict for N consecutive
      rounds with no push between) escalating with the round history, and
      verify with a test that the configured round cap parks with evidence
- [ ] 4.3 Integrate the watchdog into `foundry dispatch watch` and verify
      fail-closed behavior: unreadable claim state escalates rather than
      passes healthy, and escalation never touches the worktree, lease, or
      pushes anything

## 5. Shadow advisor

- [ ] 5.1 Implement `foundry dispatch evaluate`: read-only over journal
      (checkpoint + tail), labels, and gate results; scores against the
      rubric file and writes `evaluations/<issue>/<run>.md` stating rubric
      score, rounds, rework, gate failures, wall-clock, and cost footprint
      when recorded — verify with a seeded-run test asserting the artifact
      content and byte-identical factory state afterward (out-of-loop)
- [ ] 5.2 Author the evaluation rubric under `dagu/rubrics/` and verify an
      offline evaluation (no model-provider access) produces a complete
      artifact citing journal sequences/verdict labels for each finding
- [ ] 5.3 Document the advisor in the README (what it scores, that it
      never gates, local-only output) and verify the doc's commands run as
      written

## 6. Integration verification

- [ ] 6.1 Full gate after all edits: `gofmt -l .` empty, `go vet ./...`
      clean, `go test -count=1 ./...` green, `golangci-lint run ./...`
      clean, `mise run verify` green, and `git diff go.mod` empty (no new
      dependencies)
- [ ] 6.2 End-to-end recovery + reconcile scenario: terminate a run
      mid-workflow, restart through the recovery entry point, deliver a PR
      comment while down, and assert one convergent follow-up, one
      escalation max, and a readable evaluation artifact afterward — with
      `git status --porcelain` clean in the target checkout throughout

## Workflow follow-up

- Archive the change after implementation review (order: after
  `add-e2e-sandbox`, which is currently in flight).
- Follow-ups recorded in design.md as deferrable: journal retention
  cleanup, TTL/cadence tuning, evaluation surfacing as a GitHub comment.

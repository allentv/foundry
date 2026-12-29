# Proposal

## Why

A foundry run lives only as long as its agent process: when a session is
terminated (timeout, crash, machine reboot), the reasoning in flight — the
plan, the attempts already tried and abandoned, the intent behind a half-done
diff — is lost, and a replacement agent must rediscover it from git archaeology
or repeat failed work. Separately, the factory has no liveness or event
awareness: nothing watches PR review comments or label transitions to wake an
agent, nothing detects a stuck claim or a request-changes loop, and no run is
ever scored after the fact. This change borrows the durability primitives that
databases and controller loops already solved — a WAL-style journal with
checkpoints, write-ahead inboxes, level-based reconciliation, lease TTLs, and
an out-of-band evaluator — to make factory runs recoverable, event-driven, and
self-critiquing.

## What Changes

- **Append-only run journal** in the sibling state dir (`<repo>-foundry/`),
  one journal per issue: every intent, action, and event is appended before
  it is acted on (write-ahead), with periodic **checkpoints** (compacted
  context snapshots) so recovery replays only the tail, not the whole log.
  Journal files are agent-readable at session start; the journal is the
  factory's local source of run history (GitHub labels remain the
  human-visible signal layer).
- **Agent inbox**: durable per-issue message directory drained at session
  start. Messages (events, callbacks, human comments) are written before
  being consumed; consumption is idempotent and deduped by event ID, giving
  at-least-once delivery with exactly-once effects. A terminated agent's
  unconsumed messages *are* the unfinished work queue for its replacement.
- **Scheduled event reconciler**: a scheduled dagu workflow (pattern:
  existing `report.yaml`) that level-based reconciles live GitHub state
  (PR review comments, review verdicts, label transitions) against the
  journal's recorded state and, on a detected transition, enqueues an inbox
  message and dispatches the appropriate follow-up (e.g. re-review,
  question answered). Polling is the transport — no inbound webhooks.
- **Run watchdog**: liveness detection for claimed worktrees (lease TTL /
  heartbeat: no progress in N bounded time ⇒ escalate) and NACK-loop
  detection (repeated identical `request_changes` rounds ⇒ bounded retries
  then park with round history). Default direction is escalate-to-human,
  matching the fail-closed house style.
- **Shadow advisor**: a strictly read-only, out-of-band evaluator that runs
  after a run completes, reads the journal, and writes an evaluation
  artifact (verdict rounds, rework, gate failures, cost footprint, timing).
  It never gates or participates in the control loop.
- Recovery flow for a new agent after termination: resume lease/worktree
  (existing `work-claims`), drain inbox, replay journal tail from last
  checkpoint, then reconcile against live GitHub state before acting.

No breaking changes: no existing command behavior, exit codes, or
`FOUNDRY:` line contracts change; the board's read-only guarantee and
allowlist are untouched.

## Capabilities

### New Capabilities

- `run-journal` — append-only, write-ahead event journal per issue with
  checkpoint compaction; the durable run-history foundation the inbox,
  watchdog, and advisor all read.
- `agent-inbox` — durable write-ahead message inbox per issue, drained and
  re-armed at agent session start with idempotent consumption.
- `event-reconciler` — scheduled level-based reconciliation of live GitHub
  state against the journal, converting detected transitions into inbox
  messages and dispatched follow-ups.
- `run-watchdog` — liveness and loop detection over claims and verdict
  rounds, escalating to `factory:needs-human` by default.
- `run-advisor` — post-run, read-only evaluation of a run written from the
  journal, never influencing the run it scores.

### Modified Capabilities

None — existing specs (board read-only guarantee, claims/handoff contracts,
gate exit codes) are deliberately unchanged.

## Impact

- **New code**: Go commands in `internal/dispatch` and entry points in
  `internal/cli` (stdlib only — no new `go.mod` dependencies; all process
  execution through `internal/execx`).
- **State**: new journal/inbox/checkpoint files under the sibling
  `<repo>-foundry/` directory (never the target checkout).
- **Workflows**: one new scheduled dagu workflow (reconciler) alongside the
  existing four; `dagu/` prompt/rubric files for the advisor evaluation.
- **Extension**: `extension/index.ts` session-start hook learns to announce
  the drained inbox and journal checkpoint (loader constraint: no `x://`
  regex literals).
- **Unchanged**: `internal/board` (read-only guarantee, allowlist table),
  all `FOUNDRY_GATE:`/`FOUNDRY:` message and exit-code contracts, merge
  boundary (humans still merge).

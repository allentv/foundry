# Proposal — add-run-journal-followups

## Why

`add-run-journal` shipped the write-ahead journal, watchdog, reconciler,
and shadow advisor, and explicitly deferred three follow-ups in its
design (recorded in `tasks.md`): **journal retention cleanup**, **TTL /
cadence tuning knobs**, and **evaluation surfacing as a GitHub
comment**. Without retention, journal logs, consumed inbox messages,
detached-spawn logs, and evaluation artifacts grow without bound in the
sibling state dir; without tuning knobs the watchdog's 2h/3-round
defaults are hard-coded guesses; without comment surfacing a run's
evaluation is invisible to the humans who act on it.

## What Changes

- **Retention (`foundry dispatch prune`)** — a registry-driven,
  credential-free maintenance verb that removes aged state from each
  target's sibling dir with hard keep-lists: never live inbox messages,
  never leases or worktrees, never post-checkpoint journal entries.
  Journal compaction only drops entries already covered by a checkpoint;
  a failed removal is reported, never hidden.
- **Tuning knobs** — `foundry dispatch watch` gains `-ttl` (progress
  TTL, default 2h) and `-round-cap` (NACK rounds, default 3) flags fed
  into `watchdog.Config`; the tick cadence stays the `schedule:` line in
  `dagu/watch.yaml` (documented as the cadence knob).
- **Evaluation comment** — `foundry dispatch evaluate -comment` surfaces
  the artifact as exactly one issue comment: run-marker idempotent,
  `@`-neutralized, clearly marked as non-gating; evaluation itself stays
  offline and read-only, and a failed comment is a loud non-zero line
  after the artifact is already written.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `openspec/specs/run-journal`: adds a retention requirement — what a
  prune pass may remove, what it must never touch, and its fail
  directions.
- `openspec/specs/run-watchdog`: adds a tuning requirement — the
  progress TTL and round cap are per-invocation flags with the current
  values as defaults, evaluated per pass with no other behavior change.
- `openspec/specs/run-advisor`: adds a surfacing requirement — one
  idempotent, non-gating GitHub comment per evaluation run, refused
  loudly when no credential is available.

## Impact

- Code: `internal/dispatch` (new `prune.go`, `watch.go` flags,
  `evaluate.go` flag), `internal/journal` (age-bounded compaction
  helper), tests in both packages.
- State: sibling `<repo>-foundry/` dirs only — prune deletes aged files
  there; targets are still never written to.
- Docs: `docs/operations.md` (retention + tuning + comment), README map
  unchanged.
- No new dependencies, no workflow `env:` contract changes, no changes
  to `dagu/*.yaml` besides documentation of the existing `schedule:`
  line as the cadence knob.

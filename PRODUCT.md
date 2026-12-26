# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

The solo maintainer, on a single machine: one user, localhost-only, no
authentication. The job is moving a personal backlog of multi-repo feature
work from accepted issue → triage → implement → review, either by typing
CLI commands (frequently through an AI coding harness) or by driving the
local board UI in a browser.

## Product Purpose

Turn accepted GitHub issues into gated, review-ready draft PRs across
multiple repositories with zero infrastructure — no queue, no database, no
project-management SaaS. dagu is the clock and state machine, omp is the
worker and reviewer, plain scripts decide everything that matters, and
GitHub carries the output.

Success means: an accepted issue reliably reaches a draft PR with gates
green, and the board shows the whole factory's state at a glance — without
any engine internals leaking into what a human reads.

## Positioning

A local-first software factory that operates on a checkout strictly from
the outside and needs no infrastructure to run. A neighboring product could
not copy the combination: no config, templates, or state ever written
inside a target repository; one git worktree per task with all factory
state in a sibling directory; omp as the in-session worker and reviewer
with a human-owned charter gate; and plain scripts instead of a platform.
GitHub is the only backend; a human merges, always.

## Operating Context

- Workflows: `issue → triage → implement → review`, plus `report`,
  `doctor`, `upgrade`, and the local dashboard — one Go binary,
  `allentv-foundry`, with `foundry dispatch …` for workflow steps.
- Orchestration: dagu YAML workflows and prompt files; omp runs every
  agent step (`provider: omp`, headless, charter gate via `--extension`);
  other harnesses are not supported.
- Interfaces: GitHub issues/labels/PRs via `gh`; git worktrees; the board
  UI at `http://127.0.0.1:7417` (bare `allentv-foundry` boots it from
  `~/.config/foundry/targets`).
- State locations: sibling `<repo>-foundry/` directories; gates and the
  target registry under `~/.config/foundry/` — never inside a target.
- Development: OpenSpec-driven changes, `mise run verify` as the gate,
  sandboxed e2e suite, committed `webui/dist/` embedded in the binary.

## Capabilities and Constraints

Confirmed functionality: CLI commands (`issue`, `triage`, `implement`,
`review`, `report`, `doctor`, `upgrade`, `dashboard`, `target add|remove`);
the board with screens for New task, Run, Review, Report, System, and the
target picker; deterministic gate checks; the in-session charter
extension; a dockerized sandbox suite.

Confirmed constraints (durable, preserve in all future work):

- Target repos are never written to — no config, templates, or state
  inside a checkout; state lives in sibling/`~/.config` locations.
- No new Go dependencies; stdlib only (webui dependencies are dev-only
  and never touch `go.mod`).
- Engine-invisible: factory vocabulary only — no engine names, run ids,
  step names, or log paths on any user-facing surface.
- Every UI mutation is one row of an action-verb allowlist that spawns
  the CLI; localhost-only with no authentication (an accepted trust
  model, recorded rather than hidden).
- No merge automation, ever — humans merge; draft PRs only.
- omp is the only supported harness; dagu owns orchestration.

Terminology is factory vocabulary: a *task* (not "issue") is the unit of
work, with *children* bound across repos via `owner/repo#N` references;
labels, columns, gates, leases, and receipts are the rest of the shared
vocabulary. No undecided product facts are recorded at this time.

## Brand Commitments

- The name is **foundry** (CLI: `allentv-foundry`).
- Voice: terse, engineering-contract — pinned messages and exit codes are
  part of the product, not just docs.
- The README colophon honestly discloses how the repository was built
  (omp harness + MiMo v2.6 Flash); that transparency is a commitment.
- No logo or illustrative brand assets exist; none are implied.

## Evidence on Hand

- `README.md` and the `openspec/specs/` behavior contracts.
- Seven UI screenshots in `docs/ui/*.webp` (board, new task, run, review,
  report, system states).
- Test fixtures and pinned sandbox outputs (`sandbox/expected/`) as
  executable evidence of behavior.
- Absent: user testimonials, usage metrics, press, case studies — do not
  fabricate any of these.

## Product Principles

1. The target checkout is sacred — foundry never writes inside it.
2. Zero infrastructure — local processes and GitHub are the entire
   runtime; no queue, no database, no SaaS dependency.
3. Engine-invisible — anything a human reads speaks factory vocabulary
   only.
4. Humans own policy and merges — automation proposes (draft PRs, labels,
   verdicts), never disposes.
5. Fail fast, refuse deterministically — pinned messages, exit codes, and
   synchronous refusals are contracts.

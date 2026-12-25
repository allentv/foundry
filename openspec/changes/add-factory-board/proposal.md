# Proposal

## Why

The factory's unit of value is a **feature task**, and a task may touch
several repos — but today the only state that exists is per-repo (issues,
`foundry/issue-<n>` branches, PRs). The maintainer wants one board of task
cards showing how far along the factory is, explicitly **decoupled from any
external project-management system** (no JIRA integration): the factory's
own GitHub state is the system of record.

## What Changes

- A **read-only task board**: `allentv-foundry dashboard [<repo>…]` serves
  `127.0.0.1` with six columns of **task cards**, where a task is the unit
  that moves: a factory tracking issue that binds child issues across
  repos, or — implicitly — a factory issue no tracking issue binds (a
  task of one).
- **Planning-approach agnostic**: which system produced the tasks —
  OpenSpec, Spec Kit, BMAD, or any custom process — is irrelevant to the
  factory; tasks are the implementation aspect and the only thing the
  board consumes. Planning artifacts themselves are never read.
- **Aggregated progress**: each card carries an `k/m` chip (children
  through to Done / total) and sits in a column derived from its children
  by a weakest-link rule with a parked override; multi-repo tasks read as
  one card, not scattered per-repo fragments.
- **Engine-invisible by rule**: the board never reads engine state and
  never shows engine names, run IDs, step names, or log paths — factory
  vocabulary only. Dagu remains an implementation detail of execution.
- **Progressive disclosure**: board tier = task number, title, column,
  progress chip; the drawer breaks a task into its bound issues with their
  individual columns, park reasons, and receipts — fetched on demand from
  GitHub.
- New disjoint package `internal/board` (two-stage projection: child column
  → task aggregation), `webui/` static bundle embedded via `go:embed`, and
  the `dashboard` command wired as the third package registry. Read-only:
  zero mutations — acting on cards is a later change.
- **Non-goal (explicit):** no correlation with or import from external PM
  systems and no reading of planning-tool artifacts (OpenSpec change dirs,
  Spec Kit specs, BMAD stories, …) — whatever the planning approach, it
  must reduce to factory tasks before the factory sees it; no cross-repo
  *execution* (the executor stays one repo per run — a multi-repo task
  fans out as one child issue per repo, each run independently; the board
  aggregates their results).

## Capabilities

### New Capabilities

- `factory-board`: task identity and discovery from factory GitHub state
  alone, child column derivation, task aggregation with progress,
  engine-invisible presentation, disclosure tiers, read-only guarantee, and
  the localhost `dashboard` command surface.

### Modified Capabilities

(none — same archive-order reasoning as `add-pdd-verification-concepts`:
`factory-cli`'s spec is not yet in `openspec/specs/`, so the command
requirement lives inside `factory-board`.)

## Impact

- **New**: `internal/board/` (binding parser, two-stage projection,
  collectors via `execx`, HTTP handlers, tests), `webui/`, `dashboard`
  wiring in `cmd/foundry/main.go`.
- **Touched lightly**: doctor (required `webui/index.html` + test), README
  (board section incl. task model), AGENTS.md (package note), release at
  `v0.3.0`.
- **Dependencies**: none added.
- **Recognition rule**: task bindings come only from markdown
  `owner/repo#N` references inside factory-tracked issues that resolve to
  factory-labeled issues in the configured targets — nothing external is
  read.

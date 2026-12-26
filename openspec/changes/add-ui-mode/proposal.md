# Proposal

## Why

Operating the factory means remembering nine CLI verbs, their flags, and
their preconditions; the UI today covers exactly two of them
(requeue/retriage). The user wants to work at a higher abstraction: start
foundry in UI mode by default and reach every operation through its own
screen, with the CLI demoted from "the thing you must remember" to "the
engine the screens drive."

## What Changes

- **BREAKING**: bare `allentv-foundry` (no arguments) starts UI mode —
  serves the dashboard on `127.0.0.1:7417` and prints the URL — instead
  of printing usage and exiting 0. `-h`/`help` keep printing usage; an
  unconfigured target list keeps the fail-fast usage error.
- **Generalized action-verb allowlist**: the board's two hard-coded
  action verbs become a table-driven allowlist (`verb → CLI entry point
  + per-verb deterministic refusal ladder`), defined once as standing
  spec, so future screens extend the table instead of renegotiating the
  read-only carve-out each time.
- **New screens, existing verbs only** — each spawns its CLI verb
  detached, exactly like requeue/retriage do today:
  - **New task**: form rendering the `templates/issue-task.md`
    sections → `issue`.
  - **Task run**: dry-run preview (`implement --dry`), inline confirm,
    then `implement`; triage likewise → `triage`.
  - **Review queue**: PRs awaiting `factory:review` → `review`.
  - **Report**: in-flight queue + review backlog + worktrees rendered
    from `report`.
  - **System health**: `doctor` checks with fix lines; `upgrade`.
- **Target registry**: `dashboard <repo>…` records its targets in
  `~/.config/foundry/targets` (one absolutized path per line — config
  lives outside every target); bare `foundry` boots from that registry.
- No screen ever runs a mutating `gh`/`git` in the server; no new Go
  dependencies; the ≥5 s poll, inline confirm, and synchronous refusal
  toast remain the only interaction contract.

## Capabilities

### New Capabilities

- `factory-ui`: the operator's screen surface — UI-mode default entry,
  target registry, one screen per allowlisted CLI verb, and the shared
  confirm → refusal-toast → poll interaction contract every mutating
  screen obeys.

### Modified Capabilities

- `factory-board`: the read-only guarantee's enumerated carve-out
  ("the two action verbs") becomes a generalized allowlist requirement
  (table-driven verbs, each with its own refusal ladder); the endpoint
  requirement grows from exactly two endpoints to one route serving the
  allowlist.
- `factory-cli`: bare-invocation behavior changes from "print usage,
  exit 0" to "start UI mode" (**BREAKING** to the argument-guards
  requirement); `dashboard` gains target-registry recording.

## Impact

- **Code**: `cmd/foundry/main.go` (bare dispatch), `internal/cli`
  (`dashboard` registry write, usage text), `internal/board` (verb
  allowlist table, new refusal ladders, new screens' endpoints),
  `webui/src` (nav shell + 5 screens, existing Radix/CSS-module
  patterns), tests across all three packages.
- **Specs**: `factory-board`, `factory-cli` deltas; new `factory-ui`.
  AGENTS.md's recorded "two action endpoints" carve-out wording and
  README's board/actions sections must be updated in the same change
  (message/exit-code contract rule).
- **Contracts**: bare-invocation exit code changes 0 → serving a
  server (documented BREAKING); dashboard usage-on-no-args behavior is
  unchanged; all pinned board wire shapes (202/refusal bodies) are
  reused, not altered.
- **Trust model**: unchanged — loopback, no auth; the allowlist keeps
  every new verb behind the same deterministic-refusal-before-spawn
  rule, so blast radius grows only by vetted CLI entry points.
- **Out of scope**: `onboard` verb + automatic `gates.conf` detection
  (separate change — it needs its own design for gate-candidate
  generation and confirmation), board-side target add/remove UI,
  auth/Origin allowlist, terminal-only workflows (verify/lint/debug)
  staying CLI-native.

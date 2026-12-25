# Proposal

## Why

The board closes the loop only *visually*: a child sits in `Parked` with
its park reason in the drawer, or a reporter answered a `needs-info`
question, and the maintainer must leave the browser — find the repo, recall
the command, run `foundry implement` / `foundry triage` from a terminal.
The factory already owns both pipelines; the dashboard is where the human
sees the need. Explore session (2026-12-26) settled the scope: two verbs,
dispatcher-mediated, no auth on a single-user machine.

## What Changes

- **Two action verbs on drawer children** — `requeue` (restart
  `implement` for a child) and `retriage` (re-grade an issue) — as
  `POST /api/board/actions/<verb>` on the existing localhost server.
  The server **spawns the `allentv-foundry` CLI itself, detached**, and
  never runs a mutating `gh`/`git` command: every mutation keeps flowing
  through the CLI/dispatcher boundary where gates, leases, back-pressure,
  and verdict-in-code already live.
- **Deterministic pre-flight refusals**: malformed/unknown verb or body
  → `400`/`404`; target not a configured repo → `409`; requeue at or
  above the stop-if review backlog → `409` naming back-pressure — each
  refusal spawns nothing. Accepted → `202 {started, command, log}`.
- **No new client protocol**: outcomes surface through the existing
  ≥5 s poll once the pipeline writes GitHub state — no job table, no
  push channel, no board persistence.
- **Drawer-only affordances with inline confirmation**: board-tier cards
  stay action-free (disclosure tiers unchanged); a child row's control
  requires an explicit confirm step before any request; refusals render
  as a toast with the reason.
- **Ask-first drawer**: a child awaiting human intervention (parked,
  `factory:needs-info`, `factory:needs-maintainer`) leads with a single
  plain-language ask — what the factory needs from the maintainer and
  which hand-back verb resumes it — with the raw evidence directly
  below. The web UI abstracts the pipeline; the user focuses on the task.
- **Ready next step for human-owned states**: `In review` children and
  back-pressure refusals offer the review work as a **link** (mutating
  nothing) — the third human task needs a pointer, not an action
  endpoint. The 409 body carries the backlog size and that link.
- Wire additions to the drawer payload: per-child `labels` and `prUrl`
  (both derived from state the collectors already fetch) so asks and
  links are real, not guessed.
- **No auth (recorded decision)**: single-user machine, loopback-only
  bind. Accepted tradeoff: any local process — including a drive-by
  webpage — can invoke the endpoints; revisit only if it bothers the
  maintainer (cheap future mitigation: Origin allowlist).
- **Spec delta on `factory-board` only**: the read-only guarantee is
  *narrowed by an enumerated carve-out* (collectors stay fail-closed
  read-only; the two spawned-CLI verbs are the sole mutations), plus
  endpoint and affordance requirements. No other capability changes.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `factory-board`: read-only guarantee gains the enumerated
  spawn-through-CLI carve-out; new requirements for the two action
  endpoints (validation, refusal codes, spawn semantics) and for
  drawer-only, inline-confirmed action affordances.

## Impact

- **New**: action routes + pre-flight + spawn seam in `internal/board`
  (injectable `SpawnFunc` beside the existing `CollectFunc`), drawer
  action controls + toasts in `webui/`, Go handler tests, browser tests.
- **Touched lightly**: server route table, README (actions + accepted
  trust model), AGENTS (board note).
- **Untouched**: `checkReadOnly` and the collector allowlist (tests keep
  passing as-is), `internal/cli`/`internal/dispatch` behavior, merge
  rules (humans still merge — no action can merge), label vocabulary,
  the board/task/column tiers of `/api/board` (children gain additive
  `labels`/`prUrl` fields for the drawer only), `go.mod`.
- **Deferred by decision**: task-level "requeue everything" fan-out;
  any auth/Origin check; label-nudging verbs; nothing beyond the two
  mutation verbs — every other improvement here is presentation or
  links.

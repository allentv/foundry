# Design

## Context

See proposal.md for why. The relevant surfaces:

- `webui/src/`: `App.tsx` (shell, nav, poll clock, screen switch),
  `action.ts` (shared POST/toast contract incl. `startedText`),
  `Toast.tsx`, `tokens.css`, `Screen.module.css` (shared screen CSS),
  and the screens — `Board.tsx`/`TaskCard.module.css`, `TaskDrawer.tsx`/
  `TaskDrawer.module.css`, `NewTaskScreen.tsx`, `FolderBrowser.tsx`,
  `RunScreen.tsx`, `ReviewScreen.tsx`, `ReportScreen.tsx`,
  `SystemScreen.tsx`, all under per-component `*.module.css`.
- Tests: vitest jsdom suite (`Board.test.tsx`, `TargetPicker.test.tsx`,
  `FolderBrowser.test.tsx`, …) plus `pnpm test:browser`; Go side:
  `internal/board/actions.go` + tests, `internal/cli/doctor.go`.
- The authoritative backlog is `docs/ui/critique-findings.md`: 128
  findings, each with a recorded fix and a 2026-12-26 decision where
  the fix had options. Per-run snapshots live in `.impeccable/critique/`.
- Constraints: no new Go or JS runtime dependencies; keep the
  confirm-refusal-poll contract, ≥5 s poll, and engine-invisible
  vocabulary (they are graded strengths); `webui/dist/` must be
  rebuilt and committed.

## Goals / Non-Goals

**Goals:**

- Every finding in the backlog flips to `fixed` (or an explicitly
  reasoned `wontfix` — none are planned) with a fix-phase log entry.
- Fix cross-screen roots first so per-screen work never patches the
  same symptom twice.
- Ship the P0 (`F112`) contract fix with a Go test that fails on the
  current 500 behavior.

**Non-Goals:**

- No visual redesign: refinement preserves the incumbent identity,
  copy decisions already recorded in the backlog, and the token system.
- No new endpoints, no new dependencies, no poll/push protocol change.
- No re-scoring or editing of the archived critique snapshots.

## Decisions

### D1: Fix order — roots, then P1s, then P2/P3, per the backlog log

Cross-screen roots (`action.ts startedText`, App clock live regions,
tokenless palette, ephemeral state, confirm-swap focus, sync exit-code)
land first because they touch `App.tsx`, `action.ts`, `tokens.css`,
`Screen.module.css` — files every per-screen fix also edits. Alternative
(per-screen vertical slices from the start) rejected: eight parallel
edits to `App.tsx`/`action.ts` would conflict.

### D2: Parallel per-screen slices after the roots

Once the roots land, the eight screens are disjoint file sets
(component + its CSS module + its tests), so they fan out as parallel
subagent tasks, each carrying its finding IDs verbatim from the
backlog (fix text + recorded decision included in the task prompt).
Shared files (`App.tsx`, `action.ts`, `tokens.css`,
`Screen.module.css`, `Toast.tsx`) stay owned by the root pass; a
screen needing a shared change requests the smallest addition through
the integration owner (single pass at the join).

### D3: State persistence via an App-level cache, not per-screen stores

F43/F103/F117 share one pattern: lift the durable slice to `App.tsx`
(or a module-level cache keyed by target) and pass it down —
New task draft (uncontrolled → controlled state lifted to App),
last report per target + generated-at stamp, last doctor result +
run stamp. Rationale: one mechanism, no new dependency, screens keep
their presentation role. sessionStorage was considered and rejected as
the primary store (survives reload, which is a different requirement
than tab-switch survival, and adds quota/parse error paths); it stays
unused.

### D4: Toast contract = plain message + destination, link for command/log

One `action.ts` change closes F22/F44/F73: `startedText` becomes
`"<Verb> started for <target> — <destination>"` with `command`/`log`
rendered as a small link/disclosure in `Toast.tsx`. Refusal toasts
keep their current reason-carrying shape (graded strength). The
drawer and Run/Review screens consume the shared helper instead of
re-typing it (also closes F30).

### D5: Sync exit-code contract in the exec seam (F112)

`internal/board` sync rows currently map non-zero exit → 500 and drop
stdout. Change: capture output as today; if the process ran and stdout
is non-empty, answer `200 {command, output}` regardless of exit code;
`500` only when nothing was captured (spawn/exec failure). The
existing capture seam (`internal/execx`) already distinguishes the
two, so no shared-surface change is needed beyond the handler's
interpretation. `report` shares the root — its handler and screen get
the same treatment.

### D6: Loading/empty/stale is a data-state check, not new plumbing

Screens keep their single `GET /api/board` poll; the fix is tri-state
handling (`null` = loading, error-without-data = failure, error-with-
data = stale-labeled) plus immediate refetch after a `202` (F27/F84),
not a new fetch layer.

### D7: Verification is the existing gates

`pnpm lint && pnpm fmt:check && pnpm test && pnpm test:browser` in
`webui/`, `pnpm build` + committed `dist/`, `mise run verify` (Go) for
the F112 change, and a browser smoke of the rendered screens. Existing
tests pinning `startedText`, focus, or empty-state copy are updated in
the same pass (they assert the old contract we are changing).

## Risks / Trade-offs

- [Parallel slices drift on shared styling] → tokens and shared CSS
  land in the root pass; slice prompts name the token names to use;
  integration pass greps for leftover literals.
- [Changing `startedText` breaks tests across screens] → the root pass
  updates every asserting test in the same edit batch; grep for the
  old literal before declaring the root done.
- [F112 changes an HTTP status code consumers may branch on] → the UI
  is the only consumer of these endpoints (localhost dashboard); Go
  tests and `sandbox/expected/` are updated in the same commit.
- [128 findings invite partial completion] → tasks.md mirrors the
  backlog IDs one-to-one; verification greps every ID to `Status`
  flip before close.
- [Aggressive a11y/focus edits regress keyboard flows] → component
  tests cover focus restore, Esc, and refusal-keeps-open per screen.

## Open Questions

None — all fix decisions with options were recorded in
`docs/ui/critique-findings.md` on 2026-12-26.

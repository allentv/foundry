# Design

## Context

The maintainer's unit of value is a **feature task** that may span repos;
the factory's per-repo primitives (issue, `foundry/issue-<n>` branch, PR)
exist per target, and external PM systems (JIRA) are explicitly out of
scope — factory GitHub state is the system of record, which is also what
makes the factory **planning-approach neutral**: OpenSpec, Spec Kit, BMAD,
or a custom process all reduce to the same factory tasks before any
foundry code runs, and neither the board nor the executor ever reads a
planning artifact. Precedent: the
`internal/cli` / `internal/dispatch` split, `init()` self-registration, the
`execx` seam (see `port-shell-to-go-binary` design). See proposal.md for
motivation; `specs/factory-board/` is the contract.

## Goals / Non-Goals

**Goals:**

- One `dashboard` → localhost kanban of **tasks** (not repos, not issues),
  aggregated across all configured targets, with `k/m` progress per card.
- Read-only, engine-invisible, git+GitHub-only derivation, zero new
  dependencies, no frontend build pipeline.
- Same verification posture: pure two-stage projection unit-tested from
  fixtures; collectors tested through `execx` incl. the read-only
  allowlist.

**Non-Goals:**

- Cross-repo *execution* — the executor stays one repo per run; a
  multi-repo task fans out as one child issue per repo, run independently;
  the board only aggregates outcomes.
- Any correlation with/import from external project-management systems,
  and any parsing of planning-tool artifacts (planning reduces to tasks
  before reaching foundry).
- Card actions/mutations (`board-actions` later), auth, non-localhost
  binding, history/persistence, engine-run visualization.

## Decisions

1. **Task identity is GitHub-native: tracking-issue bindings.** A task root
   is a factory-tracked issue whose body binds `owner/repo#N` references
   that resolve to factory-labeled issues *in the configured targets*;
   any unbound factory issue is an implicit task of one. *Why:* zero new
   storage, reuses the queue we already have, satisfies "no external PM"
   while still allowing one card per feature across repos. *Alternatives:*
   factory-side task files — rejected: second source of truth beside
   GitHub; label grouping — rejected: labels are per-repo and carry no
   title/home.
2. **Two-stage pure projection: `projectChildren(state) → child columns`,
   then `aggregateTasks(bindings, children) → cards`.** *Why:* both stages
   are pure functions testable without I/O; the precedence tables live in
   one place each; fan-in aggregation (one task, N repos) falls out
   naturally. *Alternative:* one fused pass — rejected: precedence and
   binding bugs become indistinguishable in tests.
3. **Third disjoint package `internal/board`, exporting its own `Commands`
   map that `cmd/foundry/main.go` consults.** *Why:* preserves the
   parallel-safe package pattern; keeps HTTP/UI concerns out of
   `internal/cli`.
4. **Projection reads only `git` + `gh` through `execx` — no engine calls
   at all.** *Why:* strongest engine-invisibility, board works with the
   engine stopped, one seam keeps it testable. Engine-derived hints, if
   ever wanted, sit behind the same interface and must still obey the
   vocabulary rule.
5. **Static `webui/` (index.html + vanilla JS + CSS) embedded with
   `go:embed`; `/api/board` serves JSON, the page polls it (≥5s).** *Why:*
   no npm in the release pipeline; one binary ships the UI. *Rejected:*
   SPA toolchain (build complexity), pure server-rendered (drawer needs JS
   anyway). *Update (maintainer):* future board changes use the pinned
   stack **React + TypeScript + pnpm + Vite + CSS Modules + native CSS +
   Radix UI primitives**, with the built output embedded in the Go binary
   (`//go:embed` over committed or CI-built `webui/dist/`) — the binding
   constraint is "one binary ships the UI". Dev-time tooling (pnpm, Vite)
   lives in `webui/` and never ships; CI must verify `dist/` freshness
   (`pnpm build && git diff --exit-code`) or build it before `go build`.
   This change keeps vanilla: the read-only board is too small to justify
   a build pipeline.
6. **One shared board: targets define the data pool, not page sections.**
   Cards from all configured targets land in the same six columns; the
   drawer shows each child's home repo. *Why:* the maintainer asked for
   "how far along is the factory", not per-repo status pages. (Earlier
   stacked-sections idea is superseded by this decision.)
7. **Collectors use `gh … --json` and `git for-each-ref`** — issue bodies
   (needed for bindings and receipts) and PR bodies in one batched call
   set per target per request; no background polling server-side.
8. **`dashboard` binds `127.0.0.1:7417` by default with `--port`; targets
   are explicit arguments** — matches the CLI's guard style; config-file
   discovery deferred until arguments annoy.
9. **Untrusted text (`textContent`/escaped only).** Titles, bodies, park
   comments are evidence, never markup — same trust rule as triage.

## Risks / Trade-offs

- [Binding false positives (a body mentioning unrelated issues)] → child
  recognition requires factory labels *and* configured targets; the parser
  is pure with fixture tests for external/unknown refs.
- [Label vocabulary drift between dispatcher and board] → constants table
  in `internal/board` with tests pinning every string; AGENTS.md notes they
  move together.
- [GitHub API rate/time on polling] → one batched `gh --json` set per
  target per request; client refresh ≥5s; no server-side loop.
- [Implicit tasks inflate the board in a busy repo] → the board only
  considers factory-labeled issues (spec'd), so unrelated work never
  appears.
- [Embedded asset missing from a source checkout] → `go:embed` fails the
  build; doctor lists `webui/index.html` with a restore fix.
- [Scope creep toward actions] → read-only is spec'd with an argv-allowlist
  test; mutations belong to `board-actions`.

## Migration Plan

1. `internal/board`: models, child precedence, binding parser, aggregation
   — all pure, all tested (no I/O).
2. Collectors through `execx` + read-only allowlist test.
3. HTTP handlers + embedded `webui/` + `dashboard` wiring; `httptest` on
   `/api/board`.
4. Doctor file, README (board + task model + no-external-PM note),
   AGENTS.md package note; full integration suite + live `curl` smoke.
5. Grouped commits, tag `v0.3.0`, CI assets, fresh-install check.

**Rollback:** purely additive — dropping the `dashboard` registry entry and
import reverts the surface; nothing else depends on it.

## Open Questions

- Should bindings also accept a dedicated `factory:task` label instead of
  body references? Deferrable: parser interface accepts either source later.
- Cross-repo execution (one run touching two checkouts) — belongs to a
  future executor change, not the board.
- Auto-refresh interval, empty-column cosmetics — cosmetic, no spec impact.

# Design

## Context

`factory-board` ships a strictly read-only dashboard: collectors behind a
fail-closed verb allowlist, `/api/board` derived state, a React drawer
(Radix dialog) showing each child's column and park reasons, ≥5 s poll,
Vitest browser tests. Explore (2026-12-26) settled the mutation model:
two dispatcher-mediated verbs, spawn-and-forget with pre-flight
refusals, inline confirm, loopback trust. Constraints that hold: humans
merge (no action may merge), label vocabulary and verdict code are
contract, no new Go dependencies, `internal/execx` is shared surface,
browser tests exist for exactly this kind of interaction. See
proposal.md for motivation; `specs/factory-board/` is the contract.

## Goals / Non-Goals

**Goals:**

- Restart `implement` (requeue) and `triage` (retriage) for one child
  from the drawer, with honest synchronous refusals and zero new
  runtime state in the board.
- Keep every mutation behind the existing CLI/dispatcher boundary —
  gates, leases, back-pressure, one-verdict rules unchanged.
- Test both layers where each is cheapest: `httptest` + injected spawn
  seam in Go; real-browser confirm/cancel/toast flows in Vitest browser
  mode.

**Non-Goals:**

- No merge/approve/label verbs (absolute rule; label nudges excluded as
  they fight verdict-in-code).
- No task-level "requeue everything" (deferred fan-out).
- No auth, no Origin check (single-user machine — recorded tradeoff).
- No queue/job table, no websocket/SSE, no board persistence — the poll
  is the protocol.
- No new CLI commands or dispatcher steps — both entry points exist.

## Decisions

1. **Spawn the foundry binary itself, detached, via a new injectable
   seam.** The server resolves its own executable (`os.Executable`) and
   starts `… implement <repo> <n>` / `… triage <repo> <n>` on a
   goroutine through an injectable `SpawnFunc` (production: a small
   `execx.Start` wrapper around the existing exec seam — the one shared-
   surface addition, made because the change *is* about process
   launching; recorded in AGENTS per its shared-surface rule). *Why:*
   the CLI re-runs every guard for real; the server never composes a
   `gh` invocation. *Rejected:* calling dispatch commands directly
   (skips `implement`'s own startup path and back-pressure), calling
   `gh` from the handler (breaks the read-only contract's intent).
2. **Pre-flight mirrors the CLI's deterministic refusals, read-only.**
   Unconfigured/malformed target: the server already resolves target
   slugs for collectors — reuse it. Back-pressure: one read-only
   `gh pr list --label factory:review --state open --json number`
   count vs the same stop-if default the CLI uses (3, overridable the
   same way). Both already sit inside the allowlisted read surface.
   *Rejected:* running `implement --dry` as a probe (slow, and dry-mode
   output is not a contract).
3. **No auth: loopback bind is the boundary.** Recorded tradeoff in the
   proposal; the cheap Origin-allowlist mitigation is documented here
   and deliberately not built. Spec scenarios use refusal codes, never
   an auth challenge.
4. **Inline confirm in the drawer row** (explore decision (b)): the row
   swaps to confirm/cancel; only confirm fires exactly one POST; cancel
   fires none. Toast renders `202 started — <command>` or the `409`
   reason. Board cards never gain controls (disclosure tiers hold).
5. **202 payload carries `command` and `log`** — the dagu run page / log
   path is where a slow pipeline's progress lives; the board shows only
   derived GitHub state. Response stays small; no run-id in the payload
   (engine-invisible rule: the *command* is factory vocabulary, the log
   location points at dagu's own file — the vocabulary rule governs the
   rendered board/JSON contract, so the payload keeps factory terms
   only: command, log path as an opaque string the toast labels "run
   log", no run ids or step names).
6. **Live smoke never fires an accepted action.** Verification proves
   refusal paths against a running server (unconfigured target → 409,
   unknown verb → 404) and the accepted path only through the injected
   seam (exact argv, detached) — spawning a real 30-minute agent run in
   a smoke test is unacceptable cost.
7. **Asks are state-keyed templates, never parsed prose or a model.**
   The drawer derives the ask line from what the payload already states:
   parked → "the factory stopped — address the reason, then Requeue";
   `factory:needs-info` → "answer the open question, then Re-triage";
   `factory:needs-maintainer` → "confirm/reproduce, then Re-triage". The
   raw comment/proof stays one disclosure below. *Rejected:* parsing the
   park comment's verdict text client-side (fragile), or an LLM
   distillation pass (cost, latency, fabrication risk).
8. **Wire payload grows two derived fields on children**: `labels`
   (queue/verdict labels the collector already fetched) and `prUrl`
   (the linked PR's URL when one exists). Both are additive; board-tier
   rules are unaffected (children render only in the drawer). The
   `In review` link and the back-pressure 409's
   `{backlog, reviewUrl}` use them — `reviewUrl` is the GitHub
   review-list URL for the target built server-side, no fetch needed.

## Risks / Trade-offs

- [Drive-by localhost POST (accepted)] → recorded; Origin allowlist is
  the named mitigation if it ever matters.
- [Cost runaway: repeated requeue clicks] → back-pressure pre-flight
  caps *starts* the same way the CLI does; concurrent duplicates are
  absorbed by claim resume/refuse; no board-side rate limit (single
  user, revisit with auth if ever needed).
- [Orphaned child if dashboard exits mid-run] → accepted: the spawned
  CLI keeps running detached; dagu state is on disk either way and the
  board re-derives on next start.
- [Pre-flight drift from the CLI's real checks] → both checks are
  one-liners over read-only `gh` whose CLI-side twins are pinned by
  specs; tests assert the same thresholds.
- [Engine vocabulary leaking through the 202 payload] → payload fields
  are `command`, `log`, `started` only; browser tests grep the rendered
  toast text.

## Migration Plan

1. Server: spawn seam + routes + pre-flights; `httptest` suite through
   the injected `SpawnFunc` (all refusal codes, zero-spawn assertions,
   202 shape, argv exactness).
2. Drawer: controls + inline confirm + toasts; browser tests (card
   action-free, cancel fires nothing, confirm fires one POST, 409 toast,
   poll cadence intact).
3. Docs: README actions section incl. the accepted trust model; AGENTS
   board note; `execx.Start` recorded as shared-surface change.
4. Full verification: Go suite, both web suites, freshness, doctor, and
   a live smoke that exercises only refusal paths.

**Rollback:** purely additive — routes and drawer controls disappear
with the commit; no existing contract relaxes (the read-only carve-out
is exactly as wide as the two routes).

## Open Questions

- Should the toast deep-link to the dagu run page (needs a URL shape
  decision; the log path is already carried)?
- `retriage` while a triage run is already in flight — dagu allows
  concurrent runs; accept (last write wins, verdict code is
  idempotent) or pre-flight? Deferred to implementation if a cheap
  check exists.
- Should the ask line link the underlying issue/comment as well as
  naming the verb? Cheap (needs issue URL — derivable from `id`), but
  adds link noise; decide against the rendered drawer.

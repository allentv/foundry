# MEMORY — session bootstrap for foundry

Fast context for starting a new AI agent session in this repo. The
authoritative layers live elsewhere — **read these first when they
overlap with anything below**:

| Layer | File | What it holds |
|---|---|---|
| Guidance/rules (auto-loaded) | `AGENTS.md` | hard rules, layout, process, verification gate |
| Architecture | `ARCHITECTURE.md` | component map, execution layers, lifecycle, run history, enforcement |
| Behavior contracts | `openspec/specs/`, `openspec/changes/` | what commands must do — source of truth, not the README |
| Human docs | `README.md` + `docs/` | product usage; board/operations/sandbox deep dives |

This file is hand-maintained session state: where the project stands,
how to get productive, and the pitfalls that already bit someone.

## What this is

A local-first software factory: dagu = scheduler, omp = worker, one Go
binary (`bin/foundry`) with three audiences — user CLI
(`allentv-foundry <cmd>`), workflow steps (`foundry dispatch <cmd>`), and
the read-only board (`allentv-foundry dashboard <repo>`; bare
`allentv-foundry` boots from the target registry) at
http://127.0.0.1:7417 (`webui/` React → `webui/dist` via `go:embed`).

## One-command gate

```sh
mise run verify    # fmt → vet → test → lint (golangci-lint v2.16.0)
```

Nothing is "done" until this is green. CI additionally rebuilds the
dashboard bundle and fails a stale committed `webui/dist/`.

## Current state (2026-12-29)

- **`add-run-journal`** — implemented (18/18 tasks), gate green,
  archived at `openspec/changes/archive/2026-12-29-add-run-journal/`,
  delta specs synced into main (`openspec validate --specs` 14/14).
  Pushed through `5652242`.
- **`add-run-journal-followups`** — `dispatch prune` retention, watch
  `-ttl`/`-round-cap` tuning, `evaluate -comment`; all 8/8 tasks,
  archived at `openspec/changes/archive/2026-12-29-add-run-journal-followups/`,
  delta requirements appended to the run-journal/run-watchdog/run-advisor
  main specs (`openspec validate --specs` 14/14), pushed in `c323d4f`.
- **`add-execution-graph`** — board `GET /api/board/events` (read-only
  journal projection), drawer stage graph + event timeline, board flow
  strip; 10/10 tasks, delta synced to new main spec `execution-graph`
  (`openspec validate --specs` 15/15), archived at
  `openspec/changes/archive/2026-12-29-add-execution-graph/`, pushed in
  `994192f`.
- **Active change:** `add-e2e-sandbox` (5/6 tasks) — blocked on a
  disposable GitHub repo supplied by a maintainer; artifacts-only until
  the user says "apply".
- **Archives:** 16, all green (`openspec validate --archived`).

## Run-history architecture (ships with add-run-journal)

- State lives in the **sibling** `<repo>-foundry/` dir — `journal/`
  (append-only JSONL + checkpoints + quarantine), `inbox/` (write-ahead
  message files), `evaluations/`, `logs/`. Never write into a target
  checkout (`internal/journal`).
- Dispatch verbs: `claim`, `gate`, `triage-decide`, `open-pr`,
  `review-decide`, `report`, `evaluate`, `watch`, `recover`, `prune` —
  the set is pinned by `TestCommandInventory` (adding one means editing
  its `want` map).
- `watch`: registry-driven (`~/.config/foundry/targets`), one pass per
  tick, one shared gh rate budget, credential preflight refuses with
  exit 2 before recording, per-target failures isolate with exit 1,
  watchdog escalations park through the fixed `factory:needs-human`
  label + comment path (episode-idempotent).
- `recover`: replacement-session entry point (lease resume → inbox
  drain → checkpoint + tail → reconcile).
- `evaluate`: shadow scorer against `dagu/rubrics/evaluate.md` — reads
  only, writes one artifact, **never gates**; `-comment` surfaces the
  score as one idempotent, `@`-neutralized, non-gating issue comment.
- `prune`: retention pass over sibling state (`-keep`, default 30d);
  compaction drops only checkpoint-covered journal entries, empty
  registry refuses (exit 2) before deleting anything.

## Session-start checklist

1. `git status && git log --oneline -5` — this file can be stale; the
   repo wins on any conflict.
2. `mise run verify` before claiming anything done.
3. Touched `webui/src/`? → `cd webui && pnpm install && pnpm build`,
   commit `webui/dist/` with the source change.
4. OpenSpec work? → read the change's `proposal/specs/design/tasks`
   before editing behavior; new work starts as a change, not a patch.
5. Committing a subset? → explicit path groups; `only()` takes file
   paths/globs (bare directories rejected), `take()` one path per call.

## Pitfalls that already bit someone

- `go.mod`: **stdlib only**, no new dependencies. No shell in the
  dispatcher; no direct `os/exec` in command packages — `internal/execx`
  is the seam tests swap.
- The board spawns only allowlisted verbs; command packages
  (`internal/cli`, `internal/dispatch`, `internal/board`) stay disjoint.
- Verdict vocabulary is one table: `approve` / `request_changes`
  (canonical) ↔ `factory-approved` / `factory-request-changes` (labels).
  Journal verdict event IDs are `verdict:<pr>:<GHSTATE>:<submittedAt>`
  with payload `{verdict, pr, sha}` — the watchdog parses exactly this.
- Extension loader breaks on `x://`-style regex literals — parse URL
  schemes as strings in `extension/index.ts`.
- Harness image cap: 8 screenshots per thread → `400` on every later
  turn, unrecoverable in-thread; verify UI programmatically instead.
- First-ever observation of an issue is a **baseline**: recorded, never
  spawned (a fresh install must not misread old state as transitions).

## Layout pointers

`AGENTS.md` § *Where things live* has the full map. Quick coordinates:
`dagu/` workflows + `dagu/rubrics/`, `openspec/`, `policy/CHARTER.md`
(protected paths), `extension/` (omp session-start hook), `webui/`,
`sandbox/` (offline e2e suite, needs docker), `internal/{board,cli,
dispatch,execx,journal,watchdog,advisor,registry}/`.

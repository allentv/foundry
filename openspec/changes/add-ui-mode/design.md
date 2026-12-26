# Design

## Context

The board server (`internal/board`) already implements the exact pattern
UI mode needs: a read-only collector surface plus
`POST /api/board/actions/<verb>` where the server's only mutation is
spawning the CLI detached through the `execx.Start` seam
(`SpawnFunc`, injectable for tests), with a deterministic refusal ladder
before every spawn and outcomes surfacing through the ≥5 s poll. Today
`actionVerbs` maps exactly two verbs (`requeue → implement`,
`retriage → triage`).

The CLI (`internal/cli`) self-registers nine verbs via `init()`;
bare invocation in `cmd/foundry/main.go` prints usage and exits 0. The
frontend (`webui/src`) is board + drawer only, with the confirm/toast
interaction contract already proven in `TaskDrawer`.

Spec constraints that shape this change: the read-only guarantee's
carve-out is enumerated in AGENTS.md and pinned by the factory-board
spec; messages/exit codes are contract (bare invocation is BREAKING);
no new Go dependencies; never write inside a target (the registry is
`~/.config/foundry/`); loopback, no auth (accepted trust model).

## Goals / Non-Goals

**Goals:**

- One remembered command (`allentv-foundry`) reaches the factory.
- Every allowlisted verb reachable from a screen, using the existing
  spawn/refusal/poll machinery — no second mutation path.
- The two-verb carve-out generalized **once**, as a table + spec, so
  future verbs don't renegotiate the hard rule each time.
- Terminal workflows untouched: CLI verbs keep their exact behavior.

**Non-Goals:**

- `onboard` verb / automatic gate detection (separate change — it
  needs its own design for candidate generation and human confirmation).
- Auth or Origin allowlist on the loopback server.
- Server-side target add/remove (registry is written by the CLI's
  `dashboard`, not by HTTP).
- Replacing dagu's UI, `verify`/lint/debug terminal workflows.

## Decisions

### D1 — Verb allowlist as one table, one spec sentence

`actionVerbs` grows from a map of two strings to a table of
`{verb, argvBuilder, refusalLadder}`; the HTTP route stays the single
`/api/board/actions/<verb>` prefix already registered. The spec delta
generalizes the read-only carve-out to "the allowlist" in one modified
requirement rather than adding a requirement per verb.

- *Alternative considered:* one spec requirement per verb — rejected:
  it re-serializes the hard-rule negotiation per screen and bloats the
  board spec.
- *Alternative:* a generic `exec` endpoint taking arbitrary argv —
  rejected outright: it converts the allowlist from "vetted entry
  points" into remote command execution, destroying the guarantee the
  refusal ladder exists for.

Each row owns its ladder: `requeue` keeps today's four-rung ladder;
`retriage`/`issue`/`implement`/`review` get unconfigured-target (409)
+ malformed body (400) rungs; `report`/`doctor`/`upgrade` are
read-only-ish but still spawn through the same ladder for uniformity
(target-configured 409 at minimum — they must not leak paths either).

### D2 — Bare invocation delegates to `dashboard` with registry targets

`main.go`'s `len(args) == 0` branch changes from `Usage(); return 0` to:
read `~/.config/foundry/targets` → if non-empty and every line is an
existing git checkout, run the same code path as
`dashboard <targets…>`; otherwise keep today's fail-fast (usage,
non-zero, no port bound). `dashboard <repo>…` records absolutized
targets on successful bind (truncate-and-write the registry).

- *Alternative:* `foundry ui` subcommand only — rejected: it doesn't
  satisfy "UI mode by default"; remembering `ui` is remembering.
- *Alternative:* registry-only, `dashboard` doesn't write it —
  rejected: a registry nothing populates is a dead letter; the
  recording point must be a command that has already validated the
  paths (dashboard's existing guards).
- Stale registry lines (deleted checkout) → **skip-with-warning** for
  that line, serve the rest; zero valid lines → fail fast. Skipping is
  preferred over refusing everything because a half-removed dev machine
  shouldn't brick the default command.
- Registry format: one absolutized path per line, plain text — same
  character as `gates.conf`. No JSON schema to version.

### D3 — New screens live in the existing drawer/board architecture

Five screens: **New task** (issue form rendering the four
`issue-task.md` sections), **Run** (`implement --dry` preview → inline
confirm → `implement`; triage analog), **Review** (list from the
existing `factory:review` query → `review`), **Report** (rendered
`report` output), **System** (`doctor` check rows with fix lines;
`upgrade`). Each mutating screen is the TaskDrawer pattern verbatim:
confirm → POST → toast → poll.

- Run's dry-run preview reuses `implement --dry` as a *screen state*,
  not a new server mode: the preview result is shown from the 202's log
  or a synchronous dry-run capture — decided at implementation: the
  dry-run runs **synchronously through the same verb with
  `"dry": true`** in the body, because a preview the user must fish out
  of a detached log is not a preview. Its refusal ladder runs first.
- *Alternative:* server renders `doctor`/`report` output directly
  (in-process) — rejected: output parsing belongs client-side over the
  same CLI spawn; keeps "the server never executes domain logic".

### D4 — Engine-invisibility extends to screens unchanged

Screens consume only `/api/board` + action responses; the only
arbitrary string surfaced is the opaque `202` `log` field (already
spec'd). New endpoints return factory vocabulary only. The
`factory-ui` spec carries this so it's testable per screen.

### D6 — Auto-open the browser on interactive bind

On a successful bind, open the system browser at the printed URL
(`xdg-open` / `open` / `cmd /c start`) — **attempted only when stdout
is a terminal**, spawned through `execx.Start` behind an injectable
package-level seam (same test pattern as `board.ServeHTTP`).

- *TTY gate* keeps tests, the sandbox's byte-exact output checks, CI,
  and redirected output untouched: non-interactive runs are
  byte-identical to today, so no expected-file churn.
- *Best-effort*: an absent or failing opener logs at most one line and
  never changes the exit path — the fail-fast registry rules (empty
  registry → usage, exit 1, no bind) are unaffected, and the URL is
  always printed regardless.
- Wired in `serveDashboard`'s bind callback, so `dashboard <repo>…`
  gets it too, not just bare mode.
- *Rejected*: always-open regardless of TTY (breaks hermetic output
  checks for no user benefit); `--no-open` flag (deferred — TTY
  gating already covers scripts and CI).

### D5 — Sequencing: server first, screens second, bare-start last

Implement in three mergeable slices, each green on `mise run verify`:
(1) allowlist table + registry write + bare-start (server/CLI side,
spec-visible), (2) nav shell + Report/System screens (read-mostly,
lowest risk), (3) New task + Run + Review (mutating screens on the
proven confirm path). Bare-start lands in slice 1 because it is the
BREAKING item — get it under tests earliest.

## Risks / Trade-offs

- **BREAKING bare invocation**: scripts that called bare `foundry`
  expecting usage exit 0 now bind a port. Mitigated by the fail-fast
  path when the registry is empty (the common case for a fresh
  install) and by `-h` behavior unchanged; called out in proposal and
  README update in the same change.
- **Trust surface grows with the table**: every new row is a new
  loopback-reachable spawn. Accepted model already documented; the
  mitigation is that rows are code-reviewed spec deltas, never config.
- **Verb proliferation**: if screens tempt ad-hoc verbs, the table
  bloats. Counterweight: D1's rule — a screen ships only with a table
  row; no row, no screen.
- **`implement`/`review` are long-running**: detached spawn + poll
  means the screen shows "started", not live progress — same
  experience as requeue today; the log location string is the bridge.
  Live streaming is explicitly not attempted.
- **Registry vs. multi-user**: registry is per-user config in
  `$HOME`; no cross-user concerns on the single-machine assumption.

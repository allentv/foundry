# Design

## Context

- The server resolves its target set once, at construction
  (`newServer(targets, CollectAll, spawnCLI)`), and every request
  reads that fixed slice; the registry at `~/.config/foundry/targets`
  is written only in the dashboard's bind callback.
- Every dashboard mutation is one row of the `verbRow` table in
  `internal/board/actions.go`: entry point, target shape
  (`shapeIssueRef`/`shapeRepo`/`shapeNone`), execution mode
  (`modeDetached`→202 / `modeSync`→200 + captured output), and a
  deterministic refusal ladder evaluated read-only before any spawn.
  Code and specs both pin "a filesystem path is never accepted from
  the client" (`targetShape` doc) — this change deliberately narrows
  that to one verb.
- Registry/slug helpers (`registryPath`, `recordTargets`,
  `readRegistry`, `checkoutDir`, `repoFromRemoteURL`) live in
  `internal/board`, which is disjoint from `internal/cli` — neither
  command package may import the other (AGENTS hard rule), yet
  `target add`/`remove` must live in `internal/cli`.
- See proposal.md for motivation; spec deltas carry the requirement
  text.

## Goals / Non-Goals

**Goals:**

- Add and remove configured targets from the New task screen with no
  restart, slug and validation auto-populated before confirm.
- Keep every mutation an allowlist row spawning only vetted CLI entry
  points; keep the stdlib-only dependency rule.
- Make the registry the durable, immediately-effective source of
  truth for the live target set.

**Non-Goals:**

- Authentication on the localhost API (pre-existing trust model,
  unchanged).
- Cloning or fetching remote repos — only existing local checkouts.
- A filesystem watcher (would need a non-stdlib dependency).
- Target management anywhere but the New task picker (System screen
  stays doctor/upgrade).
- Pagination/search in the folder browser beyond a safety cap.

## Decisions

### D1: Two sync allowlist rows, mutating through new CLI entry points

Rows `add-target` and `remove-target` use `modeSync`: the CLI run is
milliseconds (stat + `git ls-remote --get-url` + one file write) and
the `200` response carries the derived slug and any guard output the
screen shows immediately.

- *Alternative — server writes the registry directly*: rejected; AGENTS
  pins "every mutation the dashboard can perform is one row of the
  allowlist table … no table row, no spawn". The spec delta already
  amends mode-vs-mutability wording, so nothing else bends.
- *Alternative — detached rows*: spec-compatible, but the outcome
  would only surface through the ≥5 s poll with no slug echo, and
  activation would visibly lag confirmation.

`buildArgv` grows a `subcommand` companion for these two rows:
`{exe, "target", "add", <absPath>}` and
`{exe, "target", "remove", <matchedDir>}`. `execx.Capture`/`Start`
need a cwd: add uses `filepath.Dir(path)` (exists — the ladder
validated it), remove uses the matched target's own directory. The
`targetShape` vocabulary gains `shapePath` (add's body) while remove
reuses `shapeRepo` (slug → live `Dir` mapping already exists).

### D2: Registry as live source of truth, refreshed two ways

- **Primary:** after an accepted sync `add-target`/`remove-target`
  completes in-request, the handler re-resolves targets from the
  registry and swaps the server's snapshot — by the time `200`
  returns, the next poll serves the new set.
- **Backstop:** each board request stats the registry; an mtime/size
  change re-resolves (covers `target add` typed in a terminal while
  the UI runs). Re-resolution diffs against the last known line set,
  resolving only added lines; a line that fails the guards is skipped
  with the existing stale-line warning.
- The snapshot lives behind a `sync.RWMutex`; `handleBoard` reads it
  once per request. A torn/missing registry read keeps the previous
  snapshot rather than dropping targets.
- *Alternative — resolve everything every poll*: repeated
  subprocess work per target for no benefit. *Alternative —
  `fsnotify`*: new dependency, banned.

### D3: Registry helpers move to a new shared `internal/registry`

Path resolution, read, remove, and atomic write — plus the
slug-derivation helper both consumers need — move to a new
stdlib-only package `internal/registry`. `internal/cli` and
`internal/board` both import it; neither imports the other (AGENTS
disjointness). All registry writes become temp-file + `os.Rename` in
the same directory (atomic on POSIX) so a poll can never observe a
half-written file; this also hardens the existing bind-path write.

### D4: One read-only listing endpoint

`GET /api/board/fs?path=…` (under the existing `/api/board/` prefix;
no path argument starts at the server's `$HOME`):

- `os.ReadDir`, entries name-sorted with directories first, capped at
  500 with a `truncated` flag (silent wrongness is worse than a flag).
- `checkout` is marked by `.git` presence (dir or file — covers
  worktrees/submodules) with **zero** subprocesses; `slug` is derived
  only for marked entries via `git ls-remote --get-url origin` +
  the existing URL parser (read-only, no network — `--get-url` only
  prints the configured URL). No origin remote → `slug: null`, which
  the UI renders as the validation line "no origin remote".
- `400` for a malformed (non-absolute) path, `404` for missing or
  non-directory. Names reach the client as JSON strings and render as
  text (existing safe-rendering requirement covers them).
- *Alternative — inspect call per pick instead of per-entry slugs*:
  one more endpoint for marginal savings; the listing is on-demand
  navigation, not polled, and marked entries are rare in practice.

### D5: Addressing split and refusal ladders

- **add body:** `{"path": "<absolute path>"}` — the single wire
  exception to "the wire never carries a filesystem path" (localhost,
  never into collectors/gh/git; the path only becomes CLI argv).
- **remove body:** `{"repo": "owner/repo"}` — the server maps slug →
  live `Dir`; the wire never carries a path for remove.
- Ladders (all read-only, pre-spawn): `400` = body not an object with
  a string field (add: non-absolute path is also 400); `409` = add
  path not a directory / not a git checkout / no origin remote /
  **already configured** (line recorded under that absolutized path OR
  slug present in the live set — duplicate slugs would render the same
  GitHub state twice), remove: malformed/unknown slug or the
  **last target** (a board with zero targets cannot render; the next
  bare boot would fail fast).
- The CLI mirrors those conditions exactly (its own guards refuse the
  same cases), keeping the ladder = "re-check what the CLI would
  refuse on". Direct terminal use of `target remove` on the last line
  is allowed — explicit user intent at the shell; only the server
  refuses, because it must keep serving a renderable board.

### D6: UI flow lives in the New task target picker

- Picker shows configured targets (from the board payload's `targets`
  key) as chips, each with a remove control, plus an **"Add target…"**
  chip opening the folder browser modal: starts at the server's home,
  click-to-navigate, checkouts marked, click a checkout to select it.
- Selecting shows the auto-populated slug + validation state in the
  modal footer; **confirm** (inline, uniform contract) closes the
  modal and POSTs `add-target`. Cancel at any point sends nothing.
- Refusals render as the existing toast; success toasts and the next
  ≥5 s poll refreshes the chips (spec's confirm-refusal-poll contract
  is reused verbatim — no new interaction pattern).
- Remove: per-chip control → inline confirm → `remove-target` → same
  toast/poll path.

## Risks / Trade-offs

- [Concurrent registry read (poll) vs write (action or terminal CLI)]
  → atomic temp+rename writes; readers keep the previous snapshot on
  an empty/missing file; boot remains the final reconciler.
- [Path-on-wire and arbitrary-directory reads widen the localhost
  surface] → pre-existing model: the API already mutates via
  unauthenticated localhost POSTs; the listing is read-only, paths
  never reach collectors or `gh`/`git`, and names render as text.
- [mtime granularity could miss two writes in one tick] → the
  action-triggered refresh is primary and exact; mtime is only the
  backstop for terminal edits; a missed backstop self-heals at next
  boot.
- [Huge directories make the listing slow] → 500-entry cap with
  `truncated`; slugs derived only for checkout-marked entries; no
  subprocess for plain folders.
- [Usage pins churn] → `Usage()` grows two lines (shared surface —
  AGENTS record), `sandbox/expected/guards.txt` re-blessed.
- [Sync mutation inside an HTTP handler] → the work is bounded and
  local (no network); worst case the request waits on two git config
  reads — the same cost the boot path already pays.

## Migration Plan

None: the registry format is unchanged (one path per line), the wire
and board payload changes are additive, and old registries keep
working. Rollback is a plain revert; the registry remains valid.

## Open Questions

None deferred. (Picker pagination for pathological directories is
deferrable: the `truncated` flag keeps behavior correct until then.)

# AGENTS.md — foundry

Guidance for agents (and humans) working **on this repository**. This file is
the *guidance* layer only: what it says, the machine enforces elsewhere.
Behavioral contracts live in `openspec/`; exit codes, tests, and CI decide.

## What this repo is

A local-first software factory: dagu = clock/state machine, **omp = worker**
(the only supported harness), plain code = everything else. One Go binary,
three audiences:

```text
allentv-foundry <cmd>            user CLI          -> internal/cli
foundry dispatch <cmd>           workflow steps    -> internal/dispatch
allentv-foundry dashboard        read-only board   -> internal/board
```

Targets are operated from the outside: sibling `<repo>-foundry/` state,
never writes into a target checkout, draft PRs only — humans merge.

## Hard rules (violations are bugs, not style)

- **No new Go dependencies.** Stdlib only; `go.mod` stays as it is.
- **No new shell in the dispatcher.** The shell era is deleted on purpose;
  new commands are Go commands in `internal/dispatch` or `internal/cli`.
- **Command packages stay disjoint.** Register via `init()` → `register()`
  in your own package's files. Never add a shared registry or reach into
  the sibling package. The three are `internal/cli`, `internal/dispatch`,
  and `internal/board` (the read-only task board, `dashboard`).
  `internal/board`'s label/branch constants table and
  `internal/dispatch`'s hardcoded label/branch strings are one vocabulary —
  they move together (tests pin them).
- **The board spawns only allowlisted CLI entry points, nothing else.**
  Every mutation the dashboard can perform is one row of the
  action-verb allowlist table in `internal/board`, served behind
  `POST /api/board/actions/<verb>` (`requeue`, `retriage`, `triage`,
  `implement`, `issue`, `review`, `report`, `doctor`, `upgrade`,
  `add-target`, `remove-target`); each
  row names its CLI entry point, its mode (detached → `202 {started,
  command, log}`, sync → `200 {started, command, output}`), and its own
  deterministic refusal ladder (400/404/409) evaluated read-only before
  any spawn — no table row, no spawn — and the server never runs a
  mutating `gh`/`git` command itself. Screen/drawer controls require
  inline confirmation, and outcomes surface through the board's existing
  ≥5 s poll.
- **No direct `os/exec` in command packages.** All process execution goes
  through `internal/execx` (`ExecInherit`/`Capture`) — that seam is what
  makes the tests cheap. Tests swap it; production uses the default.
- **`internal/cli/base.go`, `internal/execx/`, `cmd/foundry/`** are shared
  surface: change them only when the change is *about* them, and say so.
- Recorded for `add-board-actions`: `internal/execx` now also provides
  `Start` (detached spawn) — the shared-surface addition of
  add-board-actions; `internal/board` gained the two action endpoints
  `POST /api/board/actions/{requeue,retriage}` (the enumerated
  spawn-through-CLI carve-out of the board's read-only guarantee).
- Recorded for `add-ui-mode`: bare `allentv-foundry` is UI mode
  (**BREAKING**: no args boots the dashboard from the target registry
  `~/.config/foundry/targets`, or fails fast with usage, exit 1, no
  port; `-h` unchanged); `dashboard <repo>…` records that registry on a
  successful bind; the action route grew the full allowlist table (sync
  verbs answer `200 {started, command, output}`); `internal/board`'s
  serving seam `ServeHTTP` is exported for `cmd/foundry`'s
  bare-invocation tests; `Usage()` (shared surface) documents both; the
  no-args dispatch in `cmd/foundry` (shared surface) is about this
  change.
- Recorded for `add-target-onboarding`: `internal/registry` is the new
  shared package — target-registry path/read/atomic-write, the target
  guards, and origin-slug derivation — imported by both `internal/cli`
  and `internal/board` (the command packages still never import each
  other); `Usage()` (shared surface) grew the `target add` /
  `target remove` lines.
- **Messages and exit codes are contract.** `FOUNDRY_GATE:` verdicts,
  `FOUNDRY:`/`FOUNDRY_TRIAGE:`/`FOUNDRY_REVIEW:` lines, `allentv-foundry:`
  errors, and exit codes (gate: 0/1/2) are pinned by specs and tests —
  change them only with the spec, in the same commit.
- **Fail directions are the contract**: gate fail-closed (misconfigured ⇒
  exit 2), handoff parks rather than pushes when unsure, lease refusal is a
  hard failure, charter gate fail-closes on a broken charter.
- **Never write into a target repository** (config, templates, state) —
  from code, tests, or docs examples. State is always sibling/`~/.config`.

## Style

- Rules in `.agents/rules/` (always-apply, reach task subagents too —
  e.g. the Go multi-value return shape).

## Where things live

- Behavior contracts: `openspec/specs/<capability>/spec.md` (synced main
  specs) and `openspec/changes/<change>/specs/` (open changes) — these,
  not the README, are the source of truth for what commands must do.
- Run history and reconciliation state live in the sibling
  `<repo>-foundry/` dir (`journal/`, `inbox/`, `evaluations/`, `logs/` —
  `internal/journal`): `foundry dispatch watch` reconciles every registry
  target once per tick (one shared gh rate budget, credential preflight
  refuses with exit 2 before recording), `foundry dispatch recover`
  rebuilds a session from checkpoint + inbox, `foundry dispatch evaluate`
  scores a run out-of-loop. The dispatch verb set is pinned by
  `TestCommandInventory` — adding a verb updates its `want` map.
- Workflows + their prompt files: `dagu/` (prompt paths must be **literal
  and DAG-dir-relative** — no `${params}`, no `..`; dagu rejects both).
- Workflow env contracts are frozen: `TARGET_REPO`, `ISSUE`, `PR`,
  `VERDICT`, `PROOF`, `REASONS`, `RECEIPT (optional, approve-path draft PR
  receipt)`, graded triage fields, `FOUNDRY_GATES_CONF`.
  Renaming one means editing workflow `env:` blocks *and* the spec together.
- Human-owned policy: `policy/CHARTER.md` (machine-read protected paths —
  keep the `## Protected paths` heading exactly).
- In-session enforcement: `extension/index.ts` (omp extension; note the
  loader breaks on `x://`-style regex literals — parse schemes as strings).
- **Frontend**: `webui/` is a Vite + React + TypeScript project built with
  pnpm (CSS Modules + native CSS, Radix UI primitives, no CSS framework).
  `mise install` provides node 22 and pnpm 12 — never npm/yarn. After
  touching `webui/src/`, run `pnpm install` / `pnpm build` in `webui/` and
  **commit the regenerated `webui/dist/`**: the binary embeds it
  (`go:embed`) and CI fails a stale dist (freshness check). Sources are
  linted and formatted with oxlint/oxfmt — `pnpm lint` (check:
  `pnpm fmt:check`, write: `pnpm fmt`) from `webui/` — scoped to `webui/`
  ONLY (`extension/index.ts` excluded); configs live at
  `webui/.oxlintrc.json` and `webui/.oxfmtrc.json`, and CI runs both
  checks before the build. Tests: `pnpm test` is the fast jsdom suite
  (no browser needed); `pnpm test:browser` is real chromium via Vitest
  browser mode (one-time `pnpm exec playwright install chromium`); CI
  runs both before the build. Frontend deps are dev-only and never touch
  `go.mod` — the *no new Go dependencies* hard rule is unchanged.

## Process

- Use OpenSpec: new work starts as a change under `openspec/changes/`
  (`openspec new change`, then proposal → specs → design → tasks, then
  apply). Do not implement behavior changes without a change unless it is
  trivial docs/CI.
- Keep commits in logical groups; imperative subjects, `type(scope): …`.
- **OpenSpec is this repository's development process, not a product
  requirement.** The factory itself is planning-approach agnostic: OpenSpec,
  Spec Kit, BMAD, or a custom process must all reduce to factory tasks
  (issues + bindings) before any foundry code sees them. Never bake
  planning-tool artifacts, formats, or vocabulary into product code — the
  board, executor, and dispatcher consume tasks only.

## Verify before you claim done

Project tools come from `.mise.toml`: `mise install` pins go 1.27,
golangci-lint 2.16.0, dagu 2.31.1, node 22, pnpm 12, and ripgrep 16.0.0.
With mise on the machine, one command is the whole gate — fmt → vet → test
→ lint, failing fast:

```sh
mise run verify
```

Every task (`build`, `fmt`, `vet`, `test`, `lint`, `verify`, `doctor`,
`dagu-dry`, `check-pins`, `sandbox`, `sandbox-build`) execs a raw
command from the blocks below; on a machine without mise, run those
blocks directly instead. golangci-lint is
pinned v2.16.0 — the same version CI pins — installable with
`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0`
(`go.mod` untouched):

```sh
gofmt -l .                  # empty
go vet ./...
go test -count=1 ./...       # no skips; real-git tests need git on PATH
golangci-lint run ./...      # v2.16.0 — the same pin as CI
go build -o bin/foundry ./cmd/foundry
./bin/foundry doctor
dagu dry dagu/triage.yaml    -- foundry=$PWD repo=$PWD issue=1
dagu dry dagu/implement.yaml -- foundry=$PWD repo=$PWD issue=1
dagu dry dagu/review.yaml    -- foundry=$PWD repo=$PWD pr=1
dagu dry dagu/report.yaml    -- foundry=$PWD repo=$PWD
```

The offline end-to-end suite (`sandbox` / `sandbox-build`) needs docker
— details in `sandbox/README.md`:

```sh
docker build -f sandbox/Dockerfile -t foundry-sandbox .
docker run --rm --network=none --user "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD:/foundry" -w /foundry foundry-sandbox ./sandbox/run.sh
```

CI runs `go vet`, `go test`, and pinned golangci-lint
(`golangci/golangci-lint-action@v9`, `version: v2.16.0`) on tag builds,
plus a lint workflow on every push and PR to `main`; both also rebuild
the dashboard bundle and fail if the committed `webui/dist/` is stale.
The docs site publishes to GitHub Pages only from
`.github/workflows/docs-deploy.yml`, triggered by `v*` tags (releases)
or a manual dispatch — never on plain `main` pushes (lint.yml only
validates the build). A green local run is the expected state before any
push. If a check fails because of a file
outside your change's package, re-scope your check before suspecting the
file.

## Not in this repo

- `.agents/skills/` holds the project-added skills (`go-toolchain-bump`,
  `selective-commits`, `vitepress-site` — repeatable procedures distilled
  from factory work; `vitepress-site` folds in the generic guidance of
  the TerminalSkills/skills `vitepress` skill, Apache-2.0). OpenSpec's
  skills stay machine-level in `~/.agents/skills/`; add another
  project skill only for a genuinely repo-specific or learned-here
  procedure, never a second copy of machine-level guidance.
- No target-repo setup files (`templates/` are *copied by users* or used
  via `gh issue create --body-file`, never installed;
  `templates/workflows/` holds session-start playbook templates for the
  daily workflows — issue-independent, never installed either).
- No merge automation, ever — humans merge.

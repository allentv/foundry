# foundry

> **Colophon:** this repository was created and updated using the **omp
> harness** driving the **MiMo v2.6 Flash** LLM
> (`openrouter/xiaomi/mimo-v2.6-flash`) — including its workflows, specs,
> Go implementation, and this README.

A local-first software factory built **for the omp harness**: dagu is the
clock and state machine, **omp is the worker and reviewer**, and plain
scripts decide everything that matters. Every agent step runs `provider: omp`
(headless `omp -p`, with the charter gate loaded via `--extension`) — other
coding-agent harnesses are not supported. No queue service, no database, no
merge automation — GitHub carries the output (branches, draft PRs, labels)
and a human merges.

**The target repository is never modified by setup.** Foundry is an
independent piece of software that operates on a checkout from the outside:
no config files, no templates, no state directories inside it. It works on a
repo through one git worktree per task, with all factory state in a sibling
directory.

```text
foundry/
├── install.sh                # curl | sh: resolve ref + binary + link CLI + dagu
├── cmd/foundry/              # main: thin wiring over the three command packages
├── webui/                    # dashboard UI: Vite/React source (src/) + committed dist/
├── internal/
│   ├── advisor/              # run scorer behind `dispatch evaluate` (never gates)
│   ├── board/                # read-only task board backend (dashboard)
│   ├── cli/                  # user commands (issue, implement, doctor, …)
│   ├── dispatch/             # workflow commands (claim, gate, triage-decide, …)
│   ├── execx/                # injectable process-runner seam (testability)
│   ├── journal/              # append-before-act run history, checkpoints, inbox
│   ├── registry/             # target registry (~/.config/foundry/targets)
│   └── watchdog/             # stale-claim / verdict-loop detection for `watch`
├── bin/foundry               # built binary (gitignored: installer or go build)
├── .golangci.yml             # golangci-lint v2 config (default linter set)
├── .mise.toml                # pinned tools + task runners (mise install, mise run …)
├── gates.conf                # deterministic checks for the target (foundry, never the target's)
├── dagu/                     # workflows + their prompt files (dagu requires
│   │                         # prompt paths literal & DAG-dir-local — no `..`)
│   ├── triage.yaml           # issue -> graded submission -> labels (decided in code)
│   ├── implement.yaml        # back-pressure -> claim -> context -> build -> gates -> verifier -> PR
│   ├── review.yaml           # diff -> cold review -> one verdict label
│   ├── report.yaml           # in-flight queue + review backlog + worktrees
│   ├── watch.yaml            # scheduled event reconciliation (registry-driven)
│   ├── rubrics/              # triage / verify / review / evaluate rubrics (prompt files)
│   └── prompts/              # implement + context (synthesis) prompts
├── policy/CHARTER.md         # human-owned rules: protected paths, tiers, stop conditions
├── extension/index.ts        # in-session charter gate, loaded via omp --extension
├── templates/                # issue body + workflow playbook templates (never
│                             # installed into a target; workflows/ carries the
│                             # daily-driver presets and durability protocol)
├── openspec/                 # spec-driven change artifacts (behavior contracts)
├── sandbox/                  # offline e2e suite (docker, --network=none) + opt-in --live
├── docs/                     # board / operations / sandbox docs + UI critique backlog
├── MEMORY.md                 # session bootstrap for a fresh AI agent session
└── .github/workflows/        # lint: pinned golangci-lint + webui lint/tests/freshness
                              # on push/PR; release: vet + test + freshness +
                              # webui tests + 4-platform binaries
```

**Contents:** [Install](#install-single-command) ·
[Development](#development) · [Where everything lives](#where-everything-lives) ·
[How enforcement is layered](#how-enforcement-is-layered) ·
[What a target repo needs](#what-a-target-repo-needs-nothing-is-installed-in-it) ·
[Quickstart](#quickstart) · [Safety model](#safety-model) ·
[Limitations](#limitations-honest) · [Further documentation](#further-documentation)

## Install (single command)

```sh
curl -fsSL https://raw.githubusercontent.com/allentv/foundry/main/install.sh | sh
```

The installer resolves **one ref** (explicit `FOUNDRY_REF`, else the latest
published release, else `main` before any release exists), clones the data to
`~/.local/share/foundry`, installs the matching **prebuilt binary**
(release asset for tags; source build for branches when Go is present) as
`bin/foundry`, links `allentv-foundry` into `~/.local/bin`, bootstraps the
**dagu release binary** when missing (never npm — it ships an incompatible
v1), then runs `allentv-foundry doctor`.

Prerequisites it verifies with fix lines: `git` (needed to install), **the
omp harness** (`curl -fsSL https://omp.sh/install | sh` — foundry runs on
nothing else), `gh` (`gh auth login`).

Pinned release install (script, data, and binary all at the tag):

```sh
curl -fsSL https://raw.githubusercontent.com/allentv/foundry/v0.2.0/install.sh \
  | FOUNDRY_REF=v0.2.0 sh
```

Relocate the checkout/link with `FOUNDRY_HOME` / `FOUNDRY_BIN`.

## Development

Developers: clone the repo, `go build -o bin/foundry ./cmd/foundry`, then run
`./bin/foundry doctor` — same CLI, no install needed. `allentv-foundry
upgrade` refreshes an installed checkout (source installs rebuild).

Tooling is pinned in `.mise.toml`: `mise install` provisions go 1.27,
golangci-lint 2.16.0, dagu 2.31.1, node 22, pnpm 12, and ripgrep 16.0.0 at
exactly those versions. Each task is a thin exec of a raw command documented
in `AGENTS.md`, so nothing here requires mise.

| Task | Runs |
| --- | --- |
| `mise run build` | `go build -o bin/foundry ./cmd/foundry` |
| `mise run fmt` | `gofmt -l .` — non-empty output fails the gate |
| `mise run vet` | `go vet ./...` |
| `mise run test` | `go test -count=1 ./...` |
| `mise run lint` | `golangci-lint run ./...` |
| `mise run verify` | fmt → vet → test → lint, failing fast (the full gate) |
| `mise run doctor` | build, then `./bin/foundry doctor` |
| `mise run dagu-dry` | `dagu dry` over the four workflows |
| `mise run check-pins` | assert `.mise.toml` pins match CI and `install.sh` |
| `mise run sandbox-build` | `docker build -f sandbox/Dockerfile -t foundry-sandbox .` |
| `mise run sandbox` | `docker run --rm --network=none …` — offline e2e suite in the image |

The linter is **golangci-lint** (`.golangci.yml`, default linter set),
pinned v2.16.0 — the same version CI pins. CI gates every push and PR to
`main` with it; tag builds also run `go vet` and `go test` before a
release, so a green `mise run verify` locally is the expected state
before any push.

### Frontend (dashboard UI)

The dashboard UI in `webui/` is a **Vite + React + TypeScript** app built
with pnpm — CSS Modules + native CSS and Radix UI primitives, no CSS
framework and no external requests. `mise install` provides node 22 and
pnpm 12 (never npm/yarn). From `webui/`:

```sh
pnpm install   # one-time: install dev-only dependencies (pnpm-lock.yaml pinned)
pnpm dev       # Vite dev server with hot reload
pnpm lint      # oxlint — correctness findings (config: .oxlintrc.json)
pnpm fmt       # oxfmt — write formatting (check: pnpm fmt:check)
pnpm test      # fast jsdom suite — component + trust tests (no browser needed)
pnpm exec playwright install chromium  # one-time: chromium for the browser suite
pnpm test:browser  # real chromium via Vitest browser mode (headless)
pnpm build     # emit dist/ — then COMMIT the regenerated webui/dist
```

Lint, format, and tests cover **`webui/` only** (`extension/index.ts` is
excluded); CI runs `pnpm lint` and `pnpm fmt:check` in the frontend job
before the build, and now also runs both test suites — `pnpm test` and
`pnpm test:browser` — so tests gate pushes, PRs, and tag builds.

`webui/dist/` is **committed** because the binary embeds it (`go:embed`),
so `go build` and released binaries never need node. After changing
anything under `webui/src/`, run `pnpm build` and commit the regenerated
`webui/dist/`: CI rebuilds the bundle and fails on a stale one
(`pnpm build && git diff --exit-code webui/dist`). Freshness is a CI/dev
check only — `foundry doctor` just requires `webui/dist/index.html` to
exist, so it stays green on machines without pnpm.

## Where everything lives

```text
/path/to/codebase/            <- target repo: working tree untouched by setup
/path/to/codebase-foundry/    <- factory state, derived from the repo path
    worktrees/job-<n>         <- one worktree per task (outside the checkout)
    jobs/<n>.base             <- push-lease pin recorded at claim time
~/…/foundry/                  <- this repo: gate conf, charter, prompts, workflows
```

The only footprint inside the target is git's own worktree registry under
`.git/worktrees/` — an inherent, invisible part of `git worktree add`;
committed files, config, and the working tree are untouched. `git worktree
list` shows them, `git worktree prune` removes them. GitHub labels
(`factory:review`, …) are repository *metadata* created on demand by the
scripts — never files.

## How enforcement is layered

| Layer | Mechanism | Can the model talk past it? |
| --- | --- | --- |
| Guidance | rubrics + the target repo's own `AGENTS.md` | yes — that's what guidance is |
| In-session block | `extension/index.ts` charter gate (fail-closed: configured-but-broken blocks **all** writes) | no — `tool_call` handler returns `{ block }` |
| Deterministic gate | `foundry dispatch gate` run by the **dispatcher step** outside the session; missing/empty conf = `MISCONFIGURED` exit 2 | no — exit code decides the DAG path |
| Cold verification | fresh `omp` session: revert-the-fix, prove the tests fail, then `output_schema` verdict | partially — schema + the dispatcher check its work |
| Merge | branch protection, human merges, draft PRs only | no — nothing here merges |

## What a target repo needs (nothing is installed in it)

- A GitHub remote named `origin` — the factory pushes `foundry/issue-<n>`
  branches and opens draft PRs. Default base branch `main` (override with
  `FOUNDRY_BASE=master` in the environment if needed).
- `gh` authenticated on the machine — used only by dispatcher commands, never
  by agent sessions (they get an empty `GH_CONFIG_DIR`).
- A gate checks file **in foundry**: `foundry/gates.conf`, tuned to the
  target's real typecheck/lint/test commands.
- Pass `repo=` **without a trailing slash** (the state dir is derived from it).

## Quickstart

```sh
allentv-foundry                              # UI mode: serve the board from the
                                             # recorded targets (~/.config/foundry/targets)

allentv-foundry doctor                       # prerequisites + foundry files

# gate checks live OUTSIDE every target repo, per user:
$EDITOR ~/.config/foundry/gates.conf         # (per-target variant: <repo-basename>.conf)

T=/path/to/codebase                          # no trailing slash

# file an issue from foundry's own template (never committed to the target)
allentv-foundry issue $T "Add health endpoint"

# always simulate first
allentv-foundry implement $T 1 --dry

allentv-foundry triage    $T 42
allentv-foundry implement $T 42
allentv-foundry review    $T 7
allentv-foundry report    $T
```

One workflow per task: claim (worktree in `codebase-foundry/`, outside the
checkout) → build → gates (dispatcher-side) → cold verifier → draft PR
labeled `factory:review`, or the issue parks as `factory:needs-human` with
the evidence attached. **You merge.**

The board renders that same flow — the drawer draws it as a graph with each
child's live position, park reasons, and executed-event history:

```mermaid
flowchart LR
    Inbox --> Ready --> "In progress" --> "In review" --> Done
    Inbox -.-> Parked
    Ready -.-> Parked
    "In progress" -.-> Parked
    "In review" -.-> Parked
    Done -.-> Parked
    Parked -. requeue .-> "In progress"
    Parked -. re-triage .-> Inbox
```

Gate config lookup (`--gates FILE` overrides): `~/.config/foundry/<repo-basename>.conf`
→ `~/.config/foundry/gates.conf` → the bundled `gates.conf`. Advanced: call
`dagu start …` directly — the CLI only resolves paths and parameters.

For run history and scheduled runs: `dagu server` (the engine's own UI), the
shipped `dagu/watch.yaml` schedule (event reconciliation on a cron tick), or a
`schedule:` line on `report.yaml` for periodic in-flight snapshots.

## Safety model

- The target checkout receives **no setup writes**: no config, no templates,
  no state dirs — only worktree operations (git's registry) and the factory's
  output (a branch + draft PR).
- Worker sessions get no GitHub credential; `foundry dispatch open-pr` pushes
  with `--force-with-lease` pinned to the sha observed at claim time.
- `@` in agent-authored comments is neutralized (`&#64;`) so triage text
  cannot notify anyone; issue/comment text is graded as evidence, never
  instruction (see the triage rubric).
- Protected paths in the charter are blocked in-session **and** are the files
  a human must own anyway.
- The assumptions behind every enforcement layer are named, owned, and
  check-backed in [`policy/TRUST.md`](policy/TRUST.md) — `foundry doctor`
  fails if the register or its `## Assumptions` section goes missing.

## Limitations (honest)

- **Bash writes are not chartered.** The in-session gate parses write-tool
  payloads, not arbitrary shell redirection. Backstop: the dispatcher reruns
  gates outside the session, and CI/branch protection is the final boundary.
- **State dir convention is fixed**: `<repo>-foundry` sibling of the target.
  The CLI normalizes and absolutizes the path; when calling `dagu …`
  directly, pass `repo=` without a trailing slash. Moving the state dir later
  means changing the sibling-path derivation in `internal/dispatch` and the
  two `working_dir:` fields in `implement.yaml`.
- **Triage comments are agent-authored markdown** beyond `@` neutralization.
- **No cost/round caps yet** — back-pressure is the only budget control wired.
- **Failed runs park nothing.** A red step shows in the dagu UI; the worktree
  and branch stay for inspection (`dispatch claim` resumes an existing claim).
- **One target checkout per run**, single machine. No multi-machine leases
  (see melcutz/software-factory if you need that).
- **Task breakdown**: one issue = one worktree today. The state layout
  (`worktrees/job-<n>`) is where per-slice worktrees slot in when a
  spec/breakdown stage lands — the isolation mechanism already exists.
- The verifier is a second session with the same model — independent context,
  not independent model. Force divergence with `model:` on the verify step
  if self-review worries you.
- **dagu version coupling**: the workflows use the dagu v2 schema
  (`harness.run`, list-form `params`); npm ships an incompatible v1. The
  installer pins **2.31.1** — the only version tested.
- **Container coverage is install-level**: in docker, the one-liner, dagu
  bootstrap, `doctor`, and `--dry` are verified; a full agent pipeline inside
  a container (omp + `gh` credentials + a live target) is not yet tested.

## Further documentation

| Document | Contents |
|---|---|
| [docs/board.md](docs/board.md) | Dashboard / task board — screens and the action allowlist |
| [docs/operations.md](docs/operations.md) | Tuning, the watch loop (event reconciliation), and the shadow advisor |
| [docs/sandbox.md](docs/sandbox.md) | Offline end-to-end suite and the `--live` cost warning |
| [ARCHITECTURE.md](ARCHITECTURE.md) | Component map, execution layers, lifecycle, run history, enforcement layers |
| [AGENTS.md](AGENTS.md) | Hard rules, layout, process, verification gate (auto-loaded for agents) |
| [MEMORY.md](MEMORY.md) | Session bootstrap: current state, checklist, pitfalls |
| [docs/ui/critique-findings.md](docs/ui/critique-findings.md) | UI critique backlog |
| `openspec/` in-repo | Behavior contracts — specs and open changes; the source of truth for command behavior |

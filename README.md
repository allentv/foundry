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
├── cmd/foundry/              # main: thin wiring over the two command packages
├── webui/                    # dashboard UI: Vite/React source (src/) + committed dist/
├── internal/
│   ├── cli/                  # user commands (issue, implement, doctor, …)
│   ├── dispatch/             # workflow commands (claim, gate, triage-decide, …)
│   └── execx/                # injectable process-runner seam (testability)
├── bin/foundry               # built binary (gitignored: installer or go build)
├── .golangci.yml             # golangci-lint v2 config (default linter set)
├── .mise.toml                # pinned tools + task runners (mise install, mise run …)
├── gates.conf                # deterministic checks for the target (foundry, never the target's)
├── dagu/                     # workflows + their prompt files (dagu requires
│   │                         # prompt paths literal & DAG-dir-local — no `..`)
│   ├── triage.yaml           # issue -> graded submission -> labels (decided in code)
│   ├── implement.yaml        # back-pressure -> claim -> build -> gates -> verifier -> draft PR
│   ├── review.yaml           # diff -> cold review -> one verdict label
│   ├── report.yaml           # in-flight queue + review backlog + worktrees
│   ├── rubrics/              # triage / verify / review rubrics (prompt files)
│   └── prompts/              # implement prompt
├── policy/CHARTER.md         # human-owned rules: protected paths, tiers, stop conditions
├── extension/index.ts        # in-session charter gate, loaded via omp --extension
├── templates/                # issue body + workflow playbook templates (never
│                             # installed into a target; workflows/ carries the
│                             # daily-driver presets and durability protocol)
├── openspec/                 # spec-driven change artifacts
└── .github/workflows/        # lint: pinned golangci-lint + webui freshness on push/PR;
                              # release: vet + test + freshness + 4-platform binaries
```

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

Gate config lookup (`--gates FILE` overrides): `~/.config/foundry/<repo-basename>.conf`
→ `~/.config/foundry/gates.conf` → the bundled `gates.conf`. Advanced: call
`dagu start …` directly — the CLI only resolves paths and parameters.

For run history and scheduled runs: `dagu server` (the engine's own UI), and
a `schedule:` line on `report.yaml` for periodic in-flight snapshots.

## Dashboard / task board

```sh
allentv-foundry dashboard $T             # one target
allentv-foundry dashboard $T $T2         # several targets: one shared board
```

`dashboard` serves a **read-only task board** at `http://127.0.0.1:7417`
and prints the URL — `--port` changes it. With no repo arguments it prints
usage and exits 1 without binding a port.

On a successful start it also records the targets (absolutized, one path
per line) in the **target registry** at `~/.config/foundry/targets` —
config outside every target. The registry is what makes bare
`allentv-foundry` **UI mode**: no arguments boots this same board and
prints the URL (**BREAKING**: previously bare invocation printed usage
and exited 0). A registry that is missing, empty, or names no existing
checkout keeps the fail-fast — usage, non-zero exit, no port bound — and
stale lines (a deleted checkout) are skipped with a warning instead of
bricking the default command. `-h`/`help` still print usage and exit 0.
On a terminal the server also **opens your browser** at the printed URL;
redirected output (scripts, CI, tests) only prints — byte-identical to a
print-only start.

### Screens

The board is the landing screen; the nav reaches one screen per
allowlisted verb (`docs/ui/` holds the images):

| Screen | What it shows |
| --- | --- |
| Board | six columns, task cards with `k/m` chips, the drawer |
| New task | the four `issue-task.md` sections; the target picker browses local checkouts (folder browser, slug preview) to add or remove targets without a restart |
| Run | dry-run preview of a task's plan, then an explicit confirm |
| Reviews | PRs awaiting `factory:review`, one confirm away from `review` |
| Report | `report` output for one target, rendered as text |
| System | `doctor` check rows with fix lines; `upgrade` behind confirm |

![Board](docs/ui/board.webp)

![New task](docs/ui/new-task.webp)

![Run](docs/ui/run.webp)

![Review](docs/ui/review.webp)

![Report](docs/ui/report.webp)

![System before checks](docs/ui/system.webp)

![System with live doctor output](docs/ui/system-checks.webp)

The unit on the board is a **task**, not an issue: a factory tracking issue
that binds child issues across repos via `owner/repo#N` references in its
body or, when nothing binds it, a factory-labeled issue standing alone as a
task of one. Each card aggregates its children behind a single `k/m`
progress chip (children through to Done / total) and sits in one of six
columns:

```text
Parked  Inbox  Ready  In progress  In review  Done
```

A task sits in the column of its **weakest child**, with Parked overriding
everything else; a task is Done only when every child is done, and the Done
column is capped at the 20 most recently completed tasks.

**No external PM system.** The board reads only the configured targets'
GitHub state — issues, PRs, branches. No JIRA or other external
project-management system is consulted, and planning tools (OpenSpec, Spec
Kit, BMAD, custom) are irrelevant to the factory: whatever the approach,
plans must reduce to factory tasks (issues + bindings) first, and planning
artifacts themselves are never read.

**Read-only, engine-invisible.** The board's own reads mutate nothing:
collectors are restricted to read commands of `gh` and `git` — no label
edits, no comments, no PR operations. The one carve-out is the
**action-verb allowlist** below. The board and its JSON carry no
workflow-engine vocabulary anywhere: no engine names, run ids, step
names, or log paths — factory vocabulary only, rendered from git and
GitHub alone.

### Actions

Each child row in the drawer offers two verbs, each behind an inline
confirm step (the row swaps to confirm/cancel; cancel fires nothing):

- **Requeue** — restarts `implement` for that child.
- **Retriage** — re-runs `triage` for that child.

Every mutation the board can perform is one row of a single
**action-verb allowlist table** behind
`POST /api/board/actions/<verb>`: `requeue`, `retriage`, `triage`,
`implement` (with a synchronous `dry` preview), `issue`, `review`,
`report`, `doctor`, `upgrade`, `add-target`, and `remove-target`.
Each row names its CLI entry point,
its mode — detached verbs answer `202 {started, command, log}`, sync
verbs answer `200 {started, command,
output}` with the captured output (`report`, `doctor`, dry-run run for
their output; `add-target` and `remove-target` are fast config
mutations run synchronously so the picker gets the derived slug or
refusal immediately) — and its own deterministic refusal
ladder. No table row, no spawn: an unknown verb is a 404, and a
malformed body (400), malformed or unconfigured target (409), or
back-pressure (409) refuses synchronously, spawning nothing.

The dashboard server spawns the `allentv-foundry` CLI itself and never
runs a mutating `gh`/`git` command, so every mutation keeps
flowing through the CLI's gates, leases, and back-pressure. Refusals come
back synchronously as a toast with the reason: a requeue at or above the
review backlog refuses with the backlog size and a link to the review
list, and an unconfigured target refuses likewise — nothing spawns on a
refusal. Targets are addressed as `owner/repo#N` (or `owner/repo` for
repo-scoped verbs) and mapped to a configured checkout server-side —
with exactly one wire exception: `add-target`'s body carries the local
checkout's absolute path (localhost only, never into collectors or
`gh`/`git`); `remove-target` stays slug-addressed. An accepted add or
remove rewrites the target registry and the running board serves the
new set on its next poll — no restart — so the New task picker can
onboard or drop a repo mid-session.

**Ask-first drawer.** Parked, `factory:needs-info`, and
`factory:needs-maintainer` children lead with a plain-language ask — what
the factory needs from you and which verb resumes it — with the raw
evidence directly below. `In review` children offer a link to the
review work instead of a restart.

**Accepted trust model: loopback only, no authentication.** The
dashboard binds `127.0.0.1` and applies no authentication whatsoever:
any process on the machine — including a webpage open in your browser —
can invoke the action endpoints. This is a deliberate tradeoff for the
single-user-machine assumption, recorded rather than hidden; the cheap
future mitigation, if it ever bothers you, is an Origin allowlist.

Outcomes appear through the existing ≥5 s poll once the pipeline writes
GitHub state — no job table, no push channel. No action merges or
approves: humans still merge, always.

## Sandbox (end-to-end)

`sandbox/` is a containerized suite that asserts foundry's entire
credential-free surface in one command: every CLI guard, `dagu dry` ×4,
`doctor`, a dashboard live smoke covering only the action refusal paths
(unknown verb 404, unconfigured target 409, malformed body 400, GET
405, read route 200), and the frontend build with `webui/dist`
freshness — all diffed against expected outputs with one normalization
table (timestamps, run-ids, log paths, shas, durations, absolute
paths), so only real divergences fail the run.

**Offline by default.** The suite runs with `docker run --network=none`,
and the runner itself asserts that zero credential env vars are present
and the network is unreachable, exiting non-zero otherwise — a curious
clone cannot spend anything by accident.

With mise on the machine:

```sh
mise run sandbox-build
mise run sandbox
```

No mise needed — the raw fallback (`docker` with build/run support is
the only requirement):

```sh
docker build -f sandbox/Dockerfile -t foundry-sandbox .
docker run --rm --network=none --user "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD:/foundry" -w /foundry foundry-sandbox ./sandbox/run.sh
```

Expected outputs are refreshed only explicitly: `./sandbox/run.sh
--bless` re-records them; nothing is ever re-blessed silently.

### Cost warning: `--live`

`./sandbox/run.sh --live` is a double opt-in — the flag **and** a
target repo must both be present — and it costs real money. The target
resolves from `SANDBOX_REPO=owner/name` in the environment, or from the
committed `sandbox/live.env` (repo name only: that one line is the only
thing ever read from the file — credentials never come from files).
`GH_TOKEN` (and any omp credentials) are passed at run time (`-e
GH_TOKEN …` from your shell), never baked into the image or the script.
Before anything runs, the runner prints the plan it is about to
execute, including that `implement` launches paid omp sessions, and
pauses for confirmation (`SANDBOX_ASSUME_YES=1` skips the pause for
scripted use). It then files a real issue on the maintainer's
disposable repo, runs the full pipeline (issue → triage → implement →
review), asserts the labels, verdict, and draft PR, and on success
cleans up the issues and branches it created — on failure it leaves
everything in place and prints what to inspect. The harness never
creates or deletes GitHub repositories; the disposable repo is owned
and deleted by the human.

## Tuning

- **Protected paths / tiers / stop conditions** → `policy/CHARTER.md`. The
  extension re-reads it on mtime change; a broken charter fail-closes.
- **What "done" means** → `gates.conf` (or the `gates=` param) — the one
  knob per target, and it lives in foundry.
- **How the model is judged** → `dagu/rubrics/*.md` + the `output_schema`
  enums in the workflow (schema = the contract, rubric = the criteria).
- **Back-pressure** → `stop_if` param on `implement.yaml` (default 3 PRs
  awaiting review).
- **Model per role** → `model:` on any step; use a different model on
  `verify` so review isn't same-model self-review.

## Watch loop (event reconciliation)

`foundry dispatch watch` reconciles live GitHub state against the
sibling-dir journal for **every target in the registry**
(`~/.config/foundry/targets`) — no repo parameter, one pass per tick.

What one pass does, per target:

1. Fetches the live level with read-only `gh` queries (`list`/`view`/
   `api user` only — the command itself performs **no GitHub writes**).
2. Diffs it against the journal (level-based: a pass that missed events
   converges) and **writes ahead** each new event as an inbox message
   keyed by its source event ID, then dispatches the follow-up CLI
   entry point: PR comment → `review`, issue comment or issue
   verdict-label transition → `triage`, `CHANGES_REQUESTED` review →
   `implement`. Approvals are queued for the agent but spawn nothing.

**Coverage.** Factory claim PRs (branch `foundry/issue-N`) and
factory-labeled issues; other PRs/issues are counted and ignored. The
factory's own comments and bot authors are filtered, so its own voice
never re-triggers a follow-up. The first observation of a
never-journaled issue records a **baseline without spawning** — a fresh
install can't misread pre-existing state as a transition.

**Cadence.** `dagu/watch.yaml` runs one pass every 10 minutes (one
pass = one rate-bounded tick; the command exits when the pass is done —
no tight loops), or by hand.

**Rate budget.** Every gh query draws from one shared token bucket for
the whole run (`-rate` / `-burst`, default 1 query/s, burst 5); a
403/rate-limit answer backs off the *shared* limiter, so parallel
workers never exceed one budget.

**Per-target isolation.** Targets run on a bounded worker pool
(`-workers`, default 4), shard-by-repo with strictly sequential passes
inside each shard (one writer per journal/inbox file per tick). A
failing target prints `FOUNDRY: watch: target=<t> failed at <phase>:
…` and makes the run exit 1 while the other targets still reconcile; a
panicking shard is recovered into the same diagnosable line.

**Watchdog.** After the pool, one sequential local pass evaluates every
target's claims — progress TTL (2h default; journal write, worktree
commit, or lease touch count as progress) and the NACK-loop round cap
(3 identical verdicts with no push between) — and applies escalations
through the handoff's fixed park path: `factory:needs-human` label,
one evidence comment, one journal entry, idempotent per episode across
repeated passes. A target-level evaluation failure prints a
`FOUNDRY:` line and fails the tick.

**Refusals.** No registered targets, or no usable GitHub credential
(`gh api user` fails): exit 2 with `FOUNDRY: watch refused: …` naming
the missing prerequisite, **recorded nothing** — the credential
preflight runs before any state is written.

```sh
# one pass over every registered target (read-only queries + local state)
./bin/foundry dispatch watch

# bound this tick's pool and shared GitHub budget
./bin/foundry dispatch watch -workers 2 -rate 0.5 -burst 10

# schedule it in dagu; always dry-run the workflow first
dagu dry dagu/watch.yaml -- foundry=$PWD

# no registry: exit 2, names the registry, records nothing
XDG_CONFIG_HOME=$(mktemp -d) ./bin/foundry dispatch watch
```

## Run advisor (shadow evaluation)

`foundry dispatch evaluate` scores a completed run **after the fact**
against `dagu/rubrics/evaluate.md` — a deterministic, rule-based rubric
(criteria, weights, and score bands; **no model-provider calls anywhere in
the scoring**), so evaluation is fully offline and the same journal always
produces the same score.

What it scores, all from evidence already on disk: the issue's journal and
checkpoint, recorded `gate` results, verdict labels, and read-only `gh`
label views. The artifact states the rubric path, the overall score,
verdict rounds, rework observed, gate failures (with exit codes),
wall-clock span of the recorded entries, and the cost footprint when the
journal recorded cost fields (`not recorded` otherwise — never
fabricated) — with every finding keyed to journal seq numbers, verdict
labels, or gate exit codes.

**It never gates.** The advisor is strictly out of the control loop: it
writes no labels, no comments, no inbox or journal entries, and nothing in
triage/implement/review/gate/handoff consults its output — a low score
changes nothing about the run. Output is **local-only**: one markdown
artifact per run under the sibling state dir
(`<repo>-foundry/evaluations/<issue>/<run>.md`) — never inside the target
checkout, never posted to GitHub.

```sh
export FOUNDRY_ROOT=/path/to/foundry   # the checkout holding dagu/rubrics/evaluate.md
T=/path/to/codebase                    # target repo; state lives in $T-foundry

# score a completed run (journal + checkpoint read locally; gh labels read-only)
TARGET_REPO=$T ISSUE=42 "$FOUNDRY_ROOT/bin/foundry" dispatch evaluate
# -> FOUNDRY_EVALUATE: issue=42 run=20261229T045817Z-s0007 score=73 rounds=2 gate_failures=1 artifact=…

# missing prerequisites refuse loudly and write nothing (exit 1):
"$FOUNDRY_ROOT/bin/foundry" dispatch evaluate
# -> FOUNDRY: environment variable not set: TARGET_REPO
```

Run IDs are `<UTC timestamp>-s<last journal seq>` (e.g.
`20261229T045817Z-s0007`); a same-second collision gets a `-2`, `-3`, …
suffix, so evaluating the same issue twice always produces two distinct
artifacts in `<repo>-foundry/evaluations/<issue>/` — nothing is ever
overwritten. With `gh` unavailable the evaluation still completes from
journal evidence alone and says the labels were unavailable (offline
floor).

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

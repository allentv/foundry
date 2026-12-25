# ARCHITECTURE — foundry

Foundry is a local-first software factory built for the omp harness: **dagu is
the clock and state machine**, **omp is the worker and reviewer**, and plain
code decides everything that matters. One Go binary, no queue service, no
database, no merge automation — GitHub carries the output (labels, branches,
draft PRs) and a human merges. The target repository is operated entirely from
the outside: no config, templates, or state are ever written into its checkout.

Three audiences share the same binary, kept apart by three disjoint command
registries:

```text
allentv-foundry <cmd>            user CLI          -> internal/cli
foundry dispatch <cmd>           workflow steps    -> internal/dispatch
allentv-foundry dashboard        read-only board   -> internal/board
```

## Component map

```mermaid
graph TD
    U["User / shell"] -->|"allentv-foundry subcommand"| MAIN["cmd/foundry main"]
    MAIN -->|"cli.Commands"| CLI["internal/cli"]
    MAIN -->|"dispatch.Commands"| DISP["internal/dispatch"]
    MAIN -->|"board.Commands"| BOARD["internal/board"]
    CLI -->|"dagu start or dry via execx"| DAGU["dagu workflows in dagu/"]
    DAGU -->|"foundry dispatch step"| MAIN
    DAGU -->|"harness.run provider omp"| OMP["omp sessions with extension/index.ts"]
    CLI --> EX["internal/execx ExecInherit and Capture"]
    DISP --> EX
    BOARD --> EX
    EX --> GH["gh CLI"]
    EX --> GIT["git"]
    BOARD --> API["/api/board JSON"]
    API --> UI["webui embedded single-page UI"]
```

- **`cmd/foundry/main.go`** is thin wiring: `dispatch` subcommands hit
  `dispatch.Commands` first, everything else is looked up in `cli.Commands`,
  and a miss falls through to the third registry, `board.Commands`. Unknown
  commands print usage and exit 1.
- **Disjoint registration.** Each command package owns its inventory:
  files call `register()` from `init()` in their own package. There is no
  shared registry, and packages never reach into a sibling. Adding a command
  means a new file with an `init()` — never an edit to `main.go` or a sibling.
- **`internal/execx` is the process seam.** Every `gh`, `git`, `dagu`, and
  `sh` invocation in a command package goes through the package-level
  function variables `ExecInherit` (stdio attached, returns an exit code) and
  `Capture` (captures stdout, returns an error with the stderr tail). Direct
  `os/exec` in command packages is forbidden; tests swap the variables for
  recorders/fakes, which is why the test suite needs no PATH stubbing.
  `execx.RequireEnv` / `EnvOr` provide the dispatch commands' env contract
  with `FOUNDRY:`-prefixed failures.
- **`webui/`** is the embedded board UI (`go:embed` of `index.html`), served
  by `internal/board` — it has no build step of its own.

## Execution layers

```text
dagu (yaml)   ->  the clock and state machine: ordering, timeouts,
                  back-pressure, output_schema contracts, run history
    |
    v
omp sessions  ->  the worker and reviewer: build, triage grading, cold
                  verify, cold review (provider: omp, headless)
    |
    v
plain code    ->  dispatch commands + the extension: verdicts, labels,
                  pushes, gates — anything that must not be model-decided
```

Everything operates **from outside the target checkout**:

- Factory state lives in a sibling directory `<repo>-foundry/`:
  `worktrees/job-<n>` (one git worktree per task) and `jobs/<n>.base` (the
  base sha recorded at claim time, later used as the push-lease pin). The
  only footprint inside the target is git's own `.git/worktrees/` registry.
- Agent sessions get **no GitHub credential**: workflows set `GH_TOKEN=` and
  `GITHUB_TOKEN=` empty and point `GH_CONFIG_DIR` at the foundry checkout's
  empty `.gh-empty/`. Only dispatcher commands push or touch GitHub.
- Output is a branch `foundry/issue-<n>` and a **draft PR**; no code path in
  this repo ever merges or opens a non-draft PR.
- Workflow env contracts are frozen: `TARGET_REPO`, `ISSUE`, `PR`, `VERDICT`,
  `PROOF`, `REASONS`, `RECEIPT` (optional, approve path), the graded triage
  fields (`WHAT_NOW`, `WHAT_NEXT`, `WHERE_START`, `REPRODUCTION`,
  `CONFIDENCE`, `PRIORITY`, `QUESTIONS`, `SUMMARY`), and
  `FOUNDRY_GATES_CONF`. Renaming one means editing the workflow `env:` blocks
  and the spec together.

The CLI never talks to a target directly: `triage` / `implement` / `review` /
`report` all funnel through `runWorkflow` in `internal/cli/cli.go`, which
guards arguments, validates the target (directory, then git checkout),
resolves the gates conf (implement only), and execs
`dagu start|dry <dagu/<cmd>.yaml> -- foundry=… repo=… issue=…` through execx.
`--dry` swaps `start` for `dry` — the only difference.

## The implement lifecycle (core flow)

```mermaid
sequenceDiagram
    actor U as User
    participant CLI as foundry CLI and dispatch
    participant DAGU as dagu
    participant OMP as omp session
    participant GH as GitHub
    participant ST as sibling foundry state

    U->>CLI: issue /path/to/repo add-health-endpoint
    CLI->>GH: gh issue create with foundry's template body

    U->>CLI: triage /path/to/repo 42
    CLI->>DAGU: dagu start dagu/triage.yaml
    DAGU->>GH: gh issue view 42
    DAGU->>OMP: grade step, rubric triage.md, output_schema
    OMP-->>DAGU: graded facts, never a verdict
    DAGU->>CLI: foundry dispatch triage-decide
    CLI->>GH: exactly one verdict label plus one report comment

    U->>CLI: implement /path/to/repo 42
    CLI->>DAGU: dagu start dagu/implement.yaml
    DAGU->>GH: back-pressure check, gh pr list factory:review
    DAGU->>CLI: foundry dispatch claim
    CLI->>ST: git worktree add plus jobs/42.base lease pin
    DAGU->>GH: gh issue view 42 for issue JSON
    DAGU->>OMP: build step, prompt implement.md, charter extension
    OMP->>ST: edit, test, commit inside the worktree only
    DAGU->>CLI: foundry dispatch gate
    CLI-->>DAGU: FOUNDRY_GATE PASS 0, FAIL 1, MISCONFIGURED 2
    DAGU->>OMP: cold verify step, rubric verify.md, output_schema
    OMP-->>DAGU: verdict, proof, reasons, receipt
    DAGU->>CLI: foundry dispatch open-pr
    alt verdict approve and worktree clean
        CLI->>GH: git push force-with-lease then gh pr create draft
        CLI->>GH: label factory:review, receipt in the PR body
    else any other verdict or dirty worktree
        CLI->>GH: label factory:needs-human plus evidence comment
    end

    U->>CLI: review /path/to/repo 7
    CLI->>DAGU: dagu start dagu/review.yaml
    DAGU->>GH: gh pr diff 7
    DAGU->>OMP: cold judge, rubric review.md, output_schema
    OMP-->>DAGU: verdict, summary, findings
    DAGU->>CLI: foundry dispatch review-decide
    CLI->>GH: exactly one verdict label plus one report comment

    U->>GH: human merges the draft PR
    U->>CLI: report /path/to/repo
    CLI->>DAGU: dagu start dagu/report.yaml
    DAGU->>CLI: foundry dispatch report, queue plus backlog plus worktrees
```

The steps behind that flow, in order:

1. **issue** (`internal/cli/issue.go`) — files the issue with
   `gh issue create --body-file templates/issue-task.md`; the target is only
   ever the working directory for `gh`. The template is never installed into
   the target.
2. **triage** — `dagu/triage.yaml`: fetch → `grade` (a cold omp session
   returns graded facts through an `output_schema` — enums, not free text) →
   `foundry dispatch triage-decide`. The **verdict is fixed code**, not model
   output: any sufficiency gap → `factory:needs-info`; unconfirmed
   reproduction → `factory:needs-maintainer`; else `factory:ready`. Exactly
   one verdict label survives a retriage, priority is added only when the
   issue carries none, and one report comment goes out with every `@`
   neutralized so triage text cannot notify anyone (spec:
   `openspec/specs/triage-verdicts`).
3. **claim** (`internal/dispatch/claim.go`) — fetches the base ref, creates
   the worktree at `<repo>-foundry/worktrees/job-<n>` on branch
   `foundry/issue-<n>`, and records the base sha in
   `<repo>-foundry/jobs/<n>.base`. An existing claim resumes when the
   worktree is intact and refuses when the branch exists without it; a
   non-repo target is rejected (spec: `work-claims`).
4. **build** — an omp session in the worktree: `dagu/prompts/implement.md`
   on stdin (the fetched issue JSON), the charter extension loaded, empty
   credentials. The prompt forbids `git push`/`gh` (the dispatcher pushes)
   and requires writing the failing test first and running the gate exactly
   as the dispatcher will.
5. **gates** (`internal/dispatch/gate.go`, driven by `FOUNDRY_GATES_CONF`)
   — reads `gates.conf` (`name=shell command` lines) *before*
   running anything, executes each check in the worktree, and prints exactly
   one verdict line: `FOUNDRY_GATE: PASS|FAIL|MISCONFIGURED`. Exit codes are
   contract: **0 pass, 1 fail, 2 misconfigured — fail-closed** (a missing,
   empty, or malformed conf can never produce a green run). Because this
   step runs *outside* the agent session, it is the backstop for anything
   the in-session gate cannot see (spec: `gate-checks`).
6. **verify** — a second, cold omp session (`dagu/rubrics/verify.md`): scope
   check, run the gates, mutation pass (plant one defect per new/changed
   test, cap 5, restore clean), then revert-the-fix and prove the tests fail
   for the reported reason. It returns `verdict`, `proof`, `reasons`, and
   `receipt` through `output_schema` — the **requirements receipt** carrying
   the issue's stated requirements with per-requirement statuses (spec:
   `test-proofing`).
7. **open-pr** (`internal/dispatch/openpr.go`) — converts the verdict into
   GitHub state through fixed code paths: approve + clean worktree ⇒ push
   `--force-with-lease=refs/heads/foundry/issue-<n>:<claim sha>` and open a
   **draft PR** labeled `factory:review`, with the receipt rendered in the
   PR body when present; any other verdict or a dirty worktree ⇒ park as
   `factory:needs-human` with the evidence attached, push nothing, exit 0.
   A **refused lease is a hard failure** — no parking, no PR, the run stays
   red (spec: `work-handoff`).
8. **review** — `dagu/review.yaml`: fetch the diff → cold omp judge with
   `dagu/rubrics/review.md` → `foundry dispatch review-decide` clears every
   prior verdict label and applies exactly one (`factory-approved` or
   `factory-request-changes`) plus one report comment. Labels are
   recommendations; nothing here approves or merges in GitHub's sense.
9. **report** (`internal/dispatch/report.go`) — prints the in-flight queue
   (open issues per queue label), the PR backlog per review label, and
   `git worktree list`.

Back-pressure sits ahead of everything in `dagu/implement.yaml`: the run
refuses to start while ≥ `stop_if` (default 3) PRs labeled `factory:review`
await a human — pending judgment, not agent throughput, is the binding
constraint.

## Board data flow

```mermaid
graph TD
    T["configured targets<br/>local checkouts"] --> C["collectors<br/>gh issue list, gh pr list, git branch state"]
    C -->|"read-only verb allowlist<br/>through execx"| SRC["GitHub and local git"]
    C --> S["TargetState per target"]
    S --> B["ParseBindings<br/>owner and repo issue references in root bodies"]
    B --> P["projectChild<br/>fixed column precedence per child"]
    P --> AG["Aggregate<br/>task column is its weakest child<br/>Done capped at 20"]
    AG --> API["GET /api/board JSON"]
    API --> UI["embedded webui<br/>six columns plus drawer"]
```

`allentv-foundry dashboard <repo>… [--port N]` resolves every target (same
guards as the CLI, plus origin-remote → `owner/repo` resolution) **before**
binding `127.0.0.1:7417`, then serves one shared board until interrupted.

- **Collectors** (`internal/board/collect.go`) pull one batched `gh issue
  list` + `gh pr list` (with `--json`) per target per request, plus local
  branch names and the latest comments of `factory:needs-human` issues (the
  drawer's park reasons). Every invocation passes `checkReadOnly` first — a
  fail-closed allowlist admitting only read-only `gh` (`issue|pr|label
  list|view`, `gh api` with GET/HEAD) and read-only `git` verbs; anything
  else, including `gh issue edit`, `gh pr create`, `gh api graphql`, and
  `git push`, is rejected before it can reach a runner.
- **Bindings** (`bindings.go`) reduce GitHub state to tasks: a root issue's
  body may reference children as `owner/repo#N`; only roots' bodies bind (no
  nesting), references must resolve to factory-labeled issues in configured
  targets, and any unclaimed factory issue is a task of one. Children always
  include the root itself.
- **Projection** (`project.go`) places each child in exactly one column by
  fixed precedence: linked claim PR merged → Done; `factory:needs-human` →
  Parked; open linked PR with `factory:review` → In review; claim branch for
  an open issue → In progress; `factory:ready` → Ready; else Inbox.
- **Aggregation** (`aggregate.go`) gives each task its weakest child's
  column under the blocking order Parked < Inbox < Ready < In progress <
  In review < Done (Parked overrides everything), a `k/m` progress chip, and
  caps Done at the 20 most recently completed tasks.
- **Serving** (`server.go`) exposes exactly two routes: `/api/board` (a
  pinned wire shape — columns in display order, tasks sorted deterministically)
  and `/` / `/index.html` (the embedded UI); everything else is a 404. There
  is no mutating endpoint.

Two invariants shape the whole package (spec: `factory-board`): the board is
**planning-approach agnostic** — it reads tasks (issues + bindings) only,
never planning artifacts, whatever the target's process — and it is
**engine-invisible** — no dagu run ids, step names, or log paths appear in
the HTML or the JSON; factory vocabulary only, rendered from git and GitHub
alone. No external PM system is consulted.

## Policy and verification

| Layer | Where | Fail direction |
| --- | --- | --- |
| Guidance | `dagu/rubrics/*.md` + the target's own `AGENTS.md` | ignorable by design — that's guidance |
| In-session block | `extension/index.ts` charter gate, loaded via `omp --extension` | charter set but broken ⇒ **every** write blocked; charter unset ⇒ inert |
| Deterministic gate | `foundry dispatch gate`, a dispatcher step outside the session | missing/empty/malformed conf ⇒ `MISCONFIGURED`, exit 2, fail-closed |
| Cold verification | fresh omp session, `output_schema` verdict | dispatcher checks the schema verdict; revert-and-prove is in the rubric |
| Merge | branch protection + a human | nothing here merges; draft PRs only |

- **`policy/CHARTER.md`** is human-owned intent: the machine-read
  `## Protected paths` section (path prefixes relative to the target root),
  autonomy tiers, and stop conditions. The extension re-reads it on mtime
  change so tuning applies mid-session. Its known gap is named honestly:
  bash redirection is not chartered (the gate parses write-tool payloads),
  and the dispatcher-side gate is the backstop.
- **`policy/TRUST.md`** is the trust register: every assumption the five
  enforcement layers rest on, each with an owner and its backing check or
  layer, under a required `## Assumptions` heading.
- **`foundry doctor`** is the prerequisite gate, run by the installer and
  the first command anyone should run: omp / dagu / gh on PATH, `gh auth
  status`, the required checkout files (`policy/*`, `gates.conf`,
  `extension/index.ts`, the four DAGs, rubrics, prompt, `webui/index.html`,
  `bin/foundry`), the charter heading, the register heading, and any
  `FOUNDRY_CHARTER` value — every failure prints a fix line.
- **Behavioral contracts** live in `openspec/specs/`, one per component:
  `factory-cli`, `gate-checks`, `triage-verdicts`, `work-claims`,
  `work-handoff`, `test-proofing`, `trust-register`, `factory-board`. Exit
  codes, `FOUNDRY_GATE:`/`FOUNDRY:`/`FOUNDRY_TRIAGE:`/`FOUNDRY_REVIEW:`
  lines, and the label/branch vocabulary are contract — they change only
  with the spec, in the same commit. The board's label/branch constants and
  dispatch's hardcoded strings are one vocabulary and move together (tests
  pin them).

Gates conf lookup order (`--gates` overrides everything):
`~/.config/foundry/<repo-basename>.conf` → `~/.config/foundry/gates.conf` →
the foundry checkout's bundled `gates.conf`. All defaults live outside the
target, always.

## Distribution

- **`install.sh`** resolves **one ref** (`FOUNDRY_REF`, else the latest
  published release, else `main` before any release exists), clones the data
  (workflows, prompts, policy) at that ref into `~/.local/share/foundry`,
  installs the matching **binary** into `<checkout>/bin/foundry` (release
  asset for tags; source build for branches when Go is present), links
  `allentv-foundry` into `~/.local/bin`, bootstraps the **dagu release
  binary** when missing (v2.31.1, never npm — npm ships an incompatible v1),
  then runs `allentv-foundry doctor` and reports what still needs fixing.
- **`.github/workflows/release.yml`** runs on `v*` tags: a `verify` job
  (`go vet ./...`, `go test ./...`, pinned golangci-lint) gates a `build`
  matrix producing `CGO_ENABLED=0` tarballs for linux/darwin ×
  amd64/arm64, then a `release` job creates the GitHub release with those
  assets — the same assets `install.sh` fetches for tagged refs.
- **`.github/workflows/lint.yml`** runs the same pinned golangci-lint on
  every push and PR to `main`; `.golangci.yml` (v2, default linter set)
  is the shared config, and `.mise.toml`'s `check-pins` task asserts the
  mise, CI, and `install.sh` version pins agree.
- **`allentv-foundry upgrade`** refreshes an installed checkout (source
  installs rebuild); developers skip the install entirely
  (`go build -o bin/foundry ./cmd/foundry`).

## Where to change what

| Change | Home |
| --- | --- |
| A user command | new file in `internal/cli` with `init() → register()` |
| A workflow step | new file in `internal/dispatch` + the DAG step calling it |
| Board behavior | `internal/board` (projection is pure; collectors are I/O) |
| What "done" means per target | `gates.conf` (foundry-side, never the target's) |
| Protected paths / tiers / stop conditions | `policy/CHARTER.md` |
| How the model is judged | `dagu/rubrics/*.md` + `output_schema` enums |
| Workflow ordering, timeouts, back-pressure | `dagu/*.yaml` |
| Behavior contract | `openspec/` change first, spec + code in the same commit |

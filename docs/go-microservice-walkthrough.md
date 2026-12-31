# Shipping a feature in a Go microservice with foundry

This walkthrough follows one feature through the factory, from issue to
merged PR: a health endpoint in a Go microservice. The service —
`acme/ledgersvc` — is **hypothetical**; every transcript below was captured
for real on this machine, using the foundry checkout itself (or a local
scratch fixture named `ledgersvc`, see below) as the target, because a
fictional repo cannot be scripted. Steps that write to GitHub are marked
illustrative and have no fabricated output.

Two honest constraints frame everything that follows:

- **The factory operates on repos it does not own.** Targets are
  GitHub-hosted repositories with an `origin` remote and an authenticated
  `gh` on the machine. Foundry pushes branches and draft PRs; it never
  writes config, templates, or state into the target checkout, and it never
  merges — a human does.
- **Transcripts are from a developer checkout.** The binary is built
  locally as `./bin/foundry`; an installed binary carries the name
  `allentv-foundry` and behaves identically (same CLI, `doctor` first).
  Lines that vary per run — dagu timestamps, run ids, log paths, git
  describe output, absolute paths — are noted where they appear.

## One-time setup

The installer is a single command (quoted from `README.md`; the installer
itself is not run in this walkthrough):

> _Illustrative block — quoted from README.md Install, not executed during
> this walkthrough's preparation._

```sh
$ curl -fsSL https://raw.githubusercontent.com/allentv/foundry/main/install.sh | sh
```

It resolves one ref, installs the binary as `bin/foundry`, links
`allentv-foundry` into `~/.local/bin`, bootstraps the dagu v2 release
binary (never npm — npm ships an incompatible v1), and runs
`allentv-foundry doctor`. Developers skip the install and build from a
clone:

```text
$ go build -o bin/foundry ./cmd/foundry
```

(version output carries the checkout's git describe — volatile):

```text
$ ./bin/foundry version
foundry v0.3.0-21-g2d3a6a4
```

`help` is the authoritative command list (captured verbatim; note every
command this guide uses exists here):

```text
$ ./bin/foundry help
allentv-foundry — local-first software factory (dagu + omp)

Usage:
  allentv-foundry doctor                       check prerequisites and foundry files
  allentv-foundry issue     <repo> <title>     file an issue from foundry's template
  allentv-foundry triage    <repo> <issue>     grade + label one issue
  allentv-foundry implement <repo> <issue>     claim -> build -> gates -> verify -> draft PR
  allentv-foundry review    <repo> <pr>        cold review of one pull request
  allentv-foundry report    <repo>             in-flight queue, review backlog, worktrees
  allentv-foundry dashboard <repo>...          read-only task board at http://127.0.0.1:7417
  allentv-foundry upgrade                      update the foundry checkout
  allentv-foundry help | version

Options:
  --dry              simulate with `dagu dry` instead of running
  --gates FILE       gate checks conf for implement (default lookup, outside the
                     target repo: ~/.config/foundry/<repo-basename>.conf, then
                     ~/.config/foundry/gates.conf, then the bundled default)
  --stop-if N        implement: refuse to start while N PRs await review (default 3)
  --base NAME        base branch for claims (default main; sets FOUNDRY_BASE)

The target repository is never modified by setup: state lives in a sibling
<repo>-foundry/ directory; the factory only pushes branches and draft PRs.
```

`doctor` is the prerequisite gate — prerequisites, required files, and the
machine-read policy headings, each failure with a fix line (paths and the
`FOUNDRY_CHARTER` note are machine-specific; everything else is stable):

```text
$ ./bin/foundry doctor
ok   : omp on PATH (/home/allen/.local/bin/omp)
ok   : dagu on PATH (/home/allen/.local/bin/dagu)
ok   : gh on PATH
ok   : gh authenticated
ok   : exists: policy/CHARTER.md
ok   : exists: policy/TRUST.md
ok   : exists: gates.conf
ok   : exists: extension/index.ts
ok   : exists: dagu/triage.yaml
ok   : exists: dagu/implement.yaml
ok   : exists: dagu/review.yaml
ok   : exists: dagu/report.yaml
ok   : exists: dagu/rubrics/triage.md
ok   : exists: dagu/rubrics/verify.md
ok   : exists: dagu/rubrics/review.md
ok   : exists: dagu/prompts/implement.md
ok   : exists: webui/dist/index.html
ok   : exists: bin/foundry
ok   : charter has '## Protected paths'
ok   : register has '## Assumptions'
note : FOUNDRY_CHARTER unset (charter gate inert outside workflows)

doctor: all checks passed

checkout: /home/allen/workspace/github/foundry
config  : /home/allen/.config/foundry/gates.conf (per-target: <repo-basename>.conf)
state   : <repo>-foundry/ next to each target checkout
```

Two per-target knobs live **outside** every target repo:

- **Gate config lookup** (`--gates FILE` overrides everything):
  `~/.config/foundry/ledgersvc.conf` → `~/.config/foundry/gates.conf` →
  the foundry checkout's bundled `gates.conf`. The bundled default shows
  the shape — `name=shell command` lines run from the worktree root:

  ```text
  typecheck=npm run typecheck
  lint=npm run lint
  test=npm test
  ```

  For `acme/ledgersvc` you would point these at the real
  `go build ./...`, `go vet ./...`, `go test ./...` commands — that file
  is "what done means" per target, and it lives in foundry.
- **Sibling state directory**: `<repo>-foundry/` next to the target
  checkout holds `worktrees/job-<n>` (one git worktree per task) and
  `jobs/<n>.base` (the push-lease pin recorded at claim time). The only
  footprint inside the target is git's own `.git/worktrees/` registry.

## The lifecycle

Below, `$T` is the target checkout — for captured transcripts it is the
foundry checkout itself or the scratch fixture:

```text
S=$HOME/.local/share/foundry-walkthrough-scratch   # scratch fixture, removed after capture
```

The fixture is a one-commit git repo (`main.go`, message `initial import`)
cloned from a local bare repository used as `origin` — so claim/worktree
demos run without touching the network.

### 0. File the issue

`issue` files the task from foundry's bundled template; the target is only
ever the working directory for `gh`, and the template is never installed
into the target:

> _Illustrative output — this step writes to GitHub and is not run in this
> doc's preparation._

```text
$ allentv-foundry issue $T "Add GET /healthz endpoint"
```

### 1. Triage — graded facts, verdict in code

Always simulate first. `--dry` swaps dagu's `start` for `dry`: the whole
workflow is walked, no step executes. Captured (timestamps, run id, and
log path are volatile per run; the `WARN` lines are expected in dry mode —
no step ran, so the `decide` step's upstream outputs are empty):

```text
$ ./bin/foundry triage $PWD 1 --dry; echo "exit=$?"
time=2026-12-26T00:12:15.440+11:00 level=INFO msg="Step started" dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=fetch
time=2026-12-26T00:12:15.508+11:00 level=INFO msg="Step started" dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=grade
time=2026-12-26T00:12:15.509+11:00 level=INFO msg="Step started" dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.510+11:00 level=WARN msg="${steps.grade.outputs.what_now} was left unchanged because steps.grade.outputs.what_now had no value when env.WHAT_NOW was evaluated. unknown steps.grade.outputs.what_now binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.511+11:00 level=WARN msg="${steps.grade.outputs.what_next} was left unchanged because steps.grade.outputs.what_next had no value when env.WHAT_NEXT was evaluated. unknown steps.grade.outputs.what_next binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.511+11:00 level=WARN msg="${steps.grade.outputs.where_start} was left unchanged because steps.grade.outputs.where_start had no value when env.WHERE_START was evaluated. unknown steps.grade.outputs.where_start binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.512+11:00 level=WARN msg="${steps.grade.outputs.reproduction} was left unchanged because steps.grade.outputs.reproduction had no value when env.REPRODUCTION was evaluated. unknown steps.grade.outputs.reproduction binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.513+11:00 level=WARN msg="${steps.grade.outputs.confidence} was left unchanged because steps.grade.outputs.confidence had no value when env.CONFIDENCE was evaluated. unknown steps.grade.outputs.confidence binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.514+11:00 level=WARN msg="${steps.grade.outputs.priority} was left unchanged because steps.grade.outputs.priority had no value when env.PRIORITY was evaluated. unknown steps.grade.outputs.priority binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.514+11:00 level=WARN msg="${steps.grade.outputs.questions} was left unchanged because steps.grade.outputs.questions had no value when env.QUESTIONS was evaluated. unknown steps.grade.outputs.questions binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.515+11:00 level=WARN msg="${steps.grade.outputs.summary} was left unchanged because steps.grade.outputs.summary had no value when env.SUMMARY was evaluated. unknown steps.grade.outputs.summary binding." dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr step=decide
time=2026-12-26T00:12:15.516+11:00 level=INFO msg="Dry-run completed" dag=triage run-id=035KpPyQ1VqG9BbVYQ6qLr params="[foundry=/home/allen/workspace/github/foundry repo=/home/allen/workspace/github/foundry issue=1]"
Succeeded - 2026-12-26T00:12:15.440+11:00

dag: triage (76ms)
├─log: /home/allen/.local/share/dagu/logs/triage/dag-run_20261225_131215Z_035KpPyQ1VqG9BbVYQ6qLr/dag-run_20261226.001215.439.035KpPyQ.log
│
├─fetch [succeeded]
│ 
├─grade [succeeded]
│ 
└─decide [succeeded]
  └─${params.foundry}/bin/foundry dispatch triage-decide

Result: Succeeded

exit=0
```

What the three steps do (`dagu/triage.yaml`):

1. **fetch** — `gh issue view <n> --json title,body,labels`.
2. **grade** — a cold omp session (rubric `dagu/rubrics/triage.md`, no
   GitHub credential, charter extension loaded) returns **graded facts**
   through an `output_schema`: `what_now`, `what_next`, `where_start`
   (`answered|partial|missing`), `reproduction`
   (`confirmed|not_confirmed|not_attempted`), `confidence`, `priority`,
   `questions`, `summary`. Enums, not free text — and never a verdict.
3. **decide** — `foundry dispatch triage-decide` maps the grades to a
   verdict in **fixed code**: any sufficiency field `partial`/`missing` →
   `factory:needs-info`; else reproduction not `confirmed` →
   `factory:needs-maintainer`; else `factory:ready`. Exactly one verdict
   label survives a retriage, `priority:<level>` is added only when the
   issue carries none, and one report comment goes out with every `@`
   written as `&#64;` so triage text cannot notify anyone. The decision
   echoes as one line:

   ```text
   FOUNDRY_TRIAGE: verdict=… reproduction=… confidence=… priority=…
   ```

The real run (labels + comment — a GitHub write) is the same command
without `--dry`:

> _Illustrative output — this step writes to GitHub and is not run in this
> doc's preparation._

```text
$ allentv-foundry triage $T 42
```

### 2. Implement — claim → build → gates → verify → draft PR

Again, simulate first (captured; same volatile-line and dry-mode-WARN
notes as triage):

```text
$ ./bin/foundry implement $PWD 1 --dry; echo "exit=$?"
time=2026-12-26T00:12:15.433+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=backpressure
time=2026-12-26T00:12:15.506+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=claim
time=2026-12-26T00:12:15.507+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=fetch
time=2026-12-26T00:12:15.508+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=build
time=2026-12-26T00:12:15.509+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=gates
time=2026-12-26T00:12:15.511+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=verify
time=2026-12-26T00:12:15.513+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=decide
time=2026-12-26T00:12:15.514+11:00 level=WARN msg="${steps.verify.outputs.verdict} was left unchanged because steps.verify.outputs.verdict had no value when env.VERDICT was evaluated. unknown steps.verify.outputs.verdict binding." dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=decide
time=2026-12-26T00:12:15.515+11:00 level=WARN msg="${steps.verify.outputs.proof} was left unchanged because steps.verify.outputs.proof had no value when env.PROOF was evaluated. unknown steps.verify.outputs.proof binding." dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=decide
time=2026-12-26T00:12:15.516+11:00 level=WARN msg="${steps.verify.outputs.reasons} was left unchanged because steps.verify.outputs.reasons had no value when env.REASONS was evaluated. unknown steps.verify.outputs.reasons binding." dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=decide
time=2026-12-26T00:12:15.516+11:00 level=WARN msg="${steps.verify.outputs.receipt} was left unchanged because steps.verify.outputs.receipt had no value when env.RECEIPT was evaluated. unknown steps.verify.outputs.receipt binding." dag=implement run-id=035KpPyPLPBzNuDnjIyHzD step=decide
time=2026-12-26T00:12:15.517+11:00 level=INFO msg="Dry-run completed" dag=implement run-id=035KpPyPLPBzNuDnjIyHzD params="[foundry=/home/allen/workspace/github/foundry repo=/home/allen/workspace/github/foundry issue=1 gates=/home/allen/workspace/github/foundry/gates.conf stop_if=3]"
Succeeded - 2026-12-26T00:12:15.433+11:00

dag: implement (84ms)
├─log: /home/allen/.local/share/dagu/logs/implement/dag-run_20261225_131215Z_035KpPyPLPBzNuDnjIyHzD/dag-run_20261226.001215.432.035KpPyP.log
│
├─backpressure [succeeded]
│ 
├─claim [succeeded]
│ └─${params.foundry}/bin/foundry dispatch claim
│ 
├─fetch [succeeded]
│ 
├─build [succeeded]
│ 
├─gates [succeeded]
│ 
├─verify [succeeded]
│ 
└─decide [succeeded]
  └─${params.foundry}/bin/foundry dispatch open-pr

Result: Succeeded

exit=0
```

The same workflow at the dagu level (`--dry` is the only difference — the
CLI just execs `dagu dry` instead of `dagu start`; captured per AGENTS.md's
verify block, same volatile lines):

```text
$ dagu dry dagu/implement.yaml -- foundry=$PWD repo=$PWD issue=1; echo "exit=$?"
time=2026-12-26T00:12:08.516+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=backpressure
time=2026-12-26T00:12:08.551+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=claim
time=2026-12-26T00:12:08.552+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=fetch
time=2026-12-26T00:12:08.553+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=build
time=2026-12-26T00:12:08.554+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=gates
time=2026-12-26T00:12:08.555+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=verify
time=2026-12-26T00:12:08.556+11:00 level=INFO msg="Step started" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=decide
time=2026-12-26T00:12:08.557+11:00 level=WARN msg="${steps.verify.outputs.verdict} was left unchanged because steps.verify.outputs.verdict had no value when env.VERDICT was evaluated. unknown steps.verify.outputs.verdict binding." dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=decide
time=2026-12-26T00:12:08.557+11:00 level=WARN msg="${steps.verify.outputs.proof} was left unchanged because steps.verify.outputs.proof had no value when env.PROOF was evaluated. unknown steps.verify.outputs.proof binding." dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=decide
time=2026-12-26T00:12:08.558+11:00 level=WARN msg="${steps.verify.outputs.reasons} was left unchanged because steps.verify.outputs.reasons had no value when env.REASONS was evaluated. unknown steps.verify.outputs.reasons binding." dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=decide
time=2026-12-26T00:12:08.559+11:00 level=WARN msg="${steps.verify.outputs.receipt} was left unchanged because steps.verify.outputs.receipt had no value when env.RECEIPT was evaluated. unknown steps.verify.outputs.receipt binding." dag=implement run-id=035KpPnX4ZHTOyLShhwi97 step=decide
time=2026-12-26T00:12:08.559+11:00 level=INFO msg="Dry-run completed" dag=implement run-id=035KpPnX4ZHTOyLShhwi97 params="[foundry=/home/allen/workspace/github/foundry repo=/home/allen/workspace/github/foundry issue=1 gates=/home/allen/workspace/github/foundry/gates.conf stop_if=3]"
Succeeded - 2026-12-26T00:12:08.516+11:00

dag: implement (43ms)
├─log: /home/allen/.local/share/dagu/logs/implement/dag-run_20261225_131208Z_035KpPnX4ZHTOyLShhwi97/dag-run_20261226.001208.515.035KpPnX.log
│
├─backpressure [succeeded]
│ 
├─claim [succeeded]
│ └─${params.foundry}/bin/foundry dispatch claim
│ 
├─fetch [succeeded]
│ 
├─build [succeeded]
│ 
├─gates [succeeded]
│ 
├─verify [succeeded]
│ 
└─decide [succeeded]
  └─${params.foundry}/bin/foundry dispatch open-pr

Result: Succeeded

exit=0
```

Here is what those steps do in a real run.

**backpressure** — refuses to start while ≥ `stop_if` (default 3) open PRs
labeled `factory:review` await a human. Pending judgment, not agent
throughput, is the binding constraint. The refusal message (source quote
from `dagu/implement.yaml`, not executed here):

```text
FOUNDRY: back-pressure — $n PRs await review (stop_if=$STOP_IF); refusing to start.
```

**claim** (`foundry dispatch claim`) turns the issued task into an isolated
worktree, entirely outside the target checkout. Captured against the
scratch fixture — the fetch reads the local bare repo, no network:

```text
$ TARGET_REPO="$S/ledgersvc" ISSUE=1 ./bin/foundry dispatch claim; echo "exit=$?"
From /home/allen/.local/share/foundry-walkthrough-scratch/seed
 * branch            main       -> FETCH_HEAD
Preparing worktree (new branch 'foundry/issue-1')
HEAD is now at b4a1021 initial import
FOUNDRY: claimed #1 at b4a102195e134b819c15038daa09532db0d340b0 -> /home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1
exit=0
```

(The base sha and paths are fixture-specific.) Re-running resumes the
claim without touching anything:

```text
$ TARGET_REPO="$S/ledgersvc" ISSUE=1 ./bin/foundry dispatch claim; echo "exit=$?"
FOUNDRY: resumed claim foundry/issue-1 (worktree /home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1)
exit=0
```

The target's working tree is untouched and all state is in the sibling
directory:

```text
$ git -C "$S/ledgersvc" status --porcelain
$ find "$S/ledgersvc-foundry" -maxdepth 3 | sort
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/jobs
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/jobs/1.base
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1/.git
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1/main.go
$ cat "$S/ledgersvc-foundry/jobs/1.base"
b4a102195e134b819c15038daa09532db0d340b0
$ git -C "$S/ledgersvc" worktree list
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc                         b4a1021 [main]
/home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1 b4a1021 [foundry/issue-1]
```

`jobs/1.base` is the lease pin: the push later uses
`--force-with-lease=refs/heads/foundry/issue-1:<that sha>`, so a branch
that moved under the factory is never clobbered.

**build** — an omp session inside the worktree (dagu step `build`,
1800 s timeout): `dagu/prompts/implement.md` on stdin with the fetched
issue JSON, the charter extension loaded, and **empty GitHub
credentials** (`GH_TOKEN=`, `GITHUB_TOKEN=` empty, `GH_CONFIG_DIR` pointed
at foundry's empty `.gh-empty/`). The prompt forbids `git push`/`gh` —
only the dispatcher may touch GitHub — and requires writing the failing
test first and running the gate exactly as the dispatcher will.

**gates** (`foundry dispatch gate`) — runs *outside* the session, in the
worktree, on every check in the resolved conf, and prints exactly one
verdict line. The three exit codes are contract (spec
`openspec/specs/gate-checks`). All green:

```text
$ FOUNDRY_GATES_CONF="$S/gates-pass.conf" ./bin/foundry dispatch gate; echo "exit=$?"
gate: unit OK
gate: lint OK
FOUNDRY_GATE: PASS checks=2
exit=0
```

A failing check:

```text
$ FOUNDRY_GATES_CONF="$S/gates-fail.conf" ./bin/foundry dispatch gate; echo "exit=$?"
gate: unit OK
gate: lint FAIL
FOUNDRY_GATE: FAIL failed=1 checks=2
exit=1
```

An unusable conf — **fail-closed**, never a silent green (see Failure
paths for the third variant):

```text
$ FOUNDRY_GATES_CONF="$S/gates-malformed.conf" ./bin/foundry dispatch gate; echo "exit=$?"
FOUNDRY_GATE: MISCONFIGURED malformed line in /home/allen/.local/share/foundry-walkthrough-scratch/gates-malformed.conf: this line has no equals sign
exit=2
```

(The confs above are two-check fixtures created for this capture; a real
`ledgersvc` conf holds its `go build` / `go vet` / `go test` lines.)

**verify** — a second, *cold* omp session (`dagu/rubrics/verify.md`, 900 s
timeout): scope check, run the gates, a mutation pass (plant one defect
per new/changed test, cap 5, restore clean), then revert-the-fix and prove
the tests fail for the reported reason. Its `output_schema` demands
`verdict` (`approve|reject`), `proof`, `reasons`, and `receipt` — the
requirements receipt carrying the issue's stated requirements with
per-requirement statuses. Not run here (it launches a real agent session);
its contract is the schema above.

**decide** (`foundry dispatch open-pr`) converts the verdict into GitHub
state through fixed code — the model never decides what is pushed or
parked:

- verdict `approve` **and** a clean worktree → push the claim branch with
  `--force-with-lease` pinned to the claim sha, open a **draft** PR,
  label it `factory:review`, apply `factory:ready` to the issue, and
  render the receipt in the PR body (one line per requirement, status
  `Proven`/`Tested`/`Trusted`/`Not applicable`):

  > _Illustrative output — this step writes to GitHub and is not run in
  > this doc's preparation._

  ```text
  FOUNDRY: draft PR https://github.com/acme/ledgersvc/pull/7
  ```

- any other verdict, a dirty worktree, or a missing claim record → **park**:
  label `factory:needs-human`, post one comment carrying verdict, reasons
  and proof, push nothing, open no PR, exit 0 (see Failure paths).
- a refused lease (branch moved since claim) → **hard failure**: exit
  non-zero, nothing parked, no PR — the run stays visibly red.

Running the real command — `allentv-foundry implement $T 42` — is the same
path without `--dry`; it launches the actual omp sessions:

> _Illustrative output — this step launches real agent runs and writes to
> GitHub and is not run in this doc's preparation._

```text
$ allentv-foundry implement $T 42
```

### 3. Review — one cold verdict, one label

Captured dry (same volatile-line and dry-mode-WARN notes as above):

```text
$ ./bin/foundry review $PWD 1 --dry; echo "exit=$?"
time=2026-12-26T00:13:08.650+11:00 level=INFO msg="Step started" dag=review run-id=035KpRK4wRKUYDKWJkjQvW step=fetch
time=2026-12-26T00:13:08.654+11:00 level=INFO msg="Step started" dag=review run-id=035KpRK4wRKUYDKWJkjQvW step=judge
time=2026-12-26T00:13:08.655+11:00 level=INFO msg="Step started" dag=review run-id=035KpRK4wRKUYDKWJkjQvW step=decide
time=2026-12-26T00:13:08.657+11:00 level=WARN msg="${steps.judge.outputs.verdict} was left unchanged because steps.judge.outputs.verdict had no value when env.VERDICT was evaluated. unknown steps.judge.outputs.verdict binding." dag=review run-id=035KpRK4wRKUYDKWJkjQvW step=decide
time=2026-12-26T00:13:08.657+11:00 level=WARN msg="${steps.judge.outputs.summary} was left unchanged because steps.judge.outputs.summary had no value when env.SUMMARY was evaluated. unknown steps.judge.outputs.summary binding." dag=review run-id=035KpRK4wRKUYDKWJkjQvW step=decide
time=2026-12-26T00:13:08.658+11:00 level=WARN msg="${steps.judge.outputs.findings} was left unchanged because steps.judge.outputs.findings had no value when env.FINDINGS was evaluated. unknown steps.judge.outputs.findings binding." dag=review run-id=035KpRK4wRKUYDKWJkjQvW step=decide
time=2026-12-26T00:13:08.659+11:00 level=INFO msg="Dry-run completed" dag=review run-id=035KpRK4wRKUYDKWJkjQvW params="[foundry=/home/allen/workspace/github/foundry repo=/home/allen/workspace/github/foundry pr=1]"
Succeeded - 2026-12-26T00:13:08.649+11:00

dag: review (10ms)
├─log: /home/allen/.local/share/dagu/logs/review/dag-run_20261225_131308Z_035KpRK4wRKUYDKWJkjQvW/dag-run_20261226.001308.649.035KpRK4.log
│
├─fetch [succeeded]
│ 
├─judge [succeeded]
│ 
└─decide [succeeded]
  └─${params.foundry}/bin/foundry dispatch review-decide

Result: Succeeded

exit=0
```

`fetch` pulls `gh pr diff <n>`; `judge` is a cold omp session
(`dagu/rubrics/review.md`) returning `verdict` (`approve|request_changes`),
`summary`, `findings` through an `output_schema`; `decide`
(`foundry dispatch review-decide`) clears every prior verdict label and
applies exactly one — `factory-approved` or `factory-request-changes` —
plus one report comment with `@` neutralized. Anything that is not one of
the two verdicts exits non-zero without touching labels. **Labels are
recommendations**: review never approves or merges in GitHub's sense. The
real run (`allentv-foundry review $T 7`) writes a label and a comment:

> _Illustrative output — this step writes to GitHub and is not run in this
> doc's preparation._

```text
$ allentv-foundry review $T 7
```

### 4. The human merges

There is no merge automation — ever. The factory's output is a draft PR
labeled `factory:review` plus the verifier's proof and receipt in the
body; branch protection and a human close the loop. Draft status is
deliberate: nothing in this repo can land code on its own.

### 5. Report — the in-flight picture

Captured dry (volatile lines as above):

```text
$ ./bin/foundry report $PWD --dry; echo "exit=$?"
time=2026-12-26T00:13:03.082+11:00 level=INFO msg="Step started" dag=report run-id=035KpRBKGkEXtbm1KPy2XU step=report
time=2026-12-26T00:13:03.116+11:00 level=INFO msg="Dry-run completed" dag=report run-id=035KpRBKGkEXtbm1KPy2XU params="[foundry=/home/allen/workspace/github/foundry repo=/home/allen/workspace/github/foundry]"
Succeeded - 2026-12-26T00:13:03.082+11:00

dag: report (34ms)
├─log: /home/allen/.local/share/dagu/logs/report/dag-run_20261225_131303Z_035KpRBKGkEXtbm1KPy2XU/dag-run_20261226.001303.082.035KpRBK.log
│
└─report [succeeded]
  └─${params.foundry}/bin/foundry dispatch report

Result: Succeeded

exit=0
```

A real run executes `foundry dispatch report`: the in-flight queue (open
issues per queue label), the PR backlog per review label, and
`git worktree list`. It is read-only — safe to run any time, and
`dagu/report.yaml` accepts a `schedule:` line for periodic snapshots.

## Watching it: the dashboard

Guards first — no repo arguments prints usage without binding a port, and
a bad target fails before serving (captured):

```text
$ ./bin/foundry dashboard; echo "exit=$?"
allentv-foundry: usage: allentv-foundry dashboard <repo>... [--port N]
exit=1
$ ./bin/foundry dashboard /nonexistent; echo "exit=$?"
allentv-foundry: not a directory: /nonexistent
exit=1
```

A real run — one target (the foundry checkout itself), an alternate port,
then the board's JSON endpoint (captured; the `&` job was killed after the
`curl`):

```text
$ ./bin/foundry dashboard "$PWD" --port 7423 > "$S/dashboard.log" 2>&1 &
$ cat "$S/dashboard.log"
http://127.0.0.1:7423
$ curl -s -m 60 http://127.0.0.1:7423/api/board
{"columns":["Parked","Inbox","Ready","In progress","In review","Done"],"tasks":[]}
```

The board is empty because the target has no factory-labeled issues —
honest output, not a stub. The wire shape is a pinned contract: six
columns in display order, then `tasks`. Each task card aggregates its
children behind a single `k/m` progress chip and sits in one column:

```text
Parked  Inbox  Ready  In progress  In review  Done
```

- The unit is a **task**, not an issue: a factory tracking issue that
  binds child issues across repos via `owner/repo#N` references in its
  body, or — when nothing binds it — a factory-labeled issue standing
  alone as a task of one. A multi-repo task therefore appears as **one
  card** whose children may live in several configured targets (e.g. a
  root in `acme/ledgersvc` binding `acme/ledgersvc#42` and
  `acme/platform#17`), each child projected into a column, the card
  placed at its weakest child's column.
- Child projection precedence is fixed: linked claim PR merged → Done;
  `factory:needs-human` → Parked; open linked PR with `factory:review` →
  In review; claim branch for an open issue → In progress;
  `factory:ready` → Ready; else Inbox. Aggregation takes the weakest
  child under Parked < Inbox < Ready < In progress < In review < Done
  (Parked overrides everything); Done is capped at the 20 most recently
  completed tasks.
- The board is **read-only** (a fail-closed allowlist admits only read-only
  `gh`/`git` verbs) and **engine-invisible**: no run ids, step names, or
  log paths in the HTML or JSON — factory vocabulary only, rendered from
  GitHub and git alone. No external PM system is consulted.

With no repo arguments it never binds a port (first guard block above);
`--port` changes the default `7417`.

## Failure paths

**Parked — `factory:needs-human`.** Not an error state but the factory's
"human, take it over" state. `open-pr` parks when the verifier returns
`reject`, when the worktree is dirty at handoff, or when the claim record
is missing: the issue gets `factory:needs-human`, one comment carries
verdict + reasons + proof (with `@` neutralized), and **nothing is pushed
— no branch, no PR — exit 0**. The dashboard's Parked column overrides
every other column for that task, and the drawer shows the latest
`factory:needs-human` comment as the park reason. Triage's
`factory:needs-info` / `factory:needs-maintainer` verdicts are the
earlier, softer version: the report comment asks the reporter or
maintainer for what is missing.

**Gate fail-closed — exit 2.** A missing, empty, or malformed conf can
never produce a green run. Two of the three variants are captured here
(the third — a conf file that does not exist — prints the same
`MISCONFIGURED` verdict naming the missing path):

```text
$ env -u FOUNDRY_GATES_CONF ./bin/foundry dispatch gate; echo "exit=$?"
FOUNDRY_GATE: MISCONFIGURED FOUNDRY_GATES_CONF not set (path to the checks conf — kept outside the target repo, e.g. foundry/gates.conf)
exit=2
$ FOUNDRY_GATES_CONF="$S/gates-malformed.conf" ./bin/foundry dispatch gate; echo "exit=$?"
FOUNDRY_GATE: MISCONFIGURED malformed line in /home/allen/.local/share/foundry-walkthrough-scratch/gates-malformed.conf: this line has no equals sign
exit=2
```

(A non-existent file and a file with no check lines are the same verdict.
`MISCONFIGURED` fails the dagu step and stops the pipeline before verify —
misconfiguration cannot read as success.)

**Lease refusal — a hard failure.** If `foundry/issue-<n>` moved since the
claim (someone pushed to the branch, or a previous run's pin is stale),
`open-pr` exits non-zero without parking and without opening a PR: no
label masks it, the dagu run stays red, and a human decides what to do.
This is deliberately different from parking — a lease refusal means the
factory's own assumption broke.

**Claim refusals.** A branch that exists without its worktree is refused
for inspection rather than silently recreated, a non-repo target is
rejected before any state is created, and a missing env contract fails
fast (all captured against the scratch fixture):

```text
$ TARGET_REPO="$S/ledgersvc" ISSUE=1 ./bin/foundry dispatch claim; echo "exit=$?"
FOUNDRY: branch foundry/issue-1 exists but /home/allen/.local/share/foundry-walkthrough-scratch/ledgersvc-foundry/worktrees/job-1 is missing — inspect #1 before re-claiming.
exit=1
$ TARGET_REPO="$S" ISSUE=1 ./bin/foundry dispatch claim; echo "exit=$?"
FOUNDRY: /home/allen/.local/share/foundry-walkthrough-scratch is not a git repository
exit=1
$ ./bin/foundry dispatch claim; echo "exit=$?"
FOUNDRY: environment variable not set: TARGET_REPO
exit=1
```

**CLI guards** — every command validates before doing anything (captured):

```text
$ ./bin/foundry triage; echo "exit=$?"
allentv-foundry: usage: allentv-foundry triage <repo> <issue> [options]
exit=1
$ ./bin/foundry implement /nonexistent 1 --dry; echo "exit=$?"
allentv-foundry: not a directory: /nonexistent
exit=1
$ ./bin/foundry implement "$S" 1 --dry; echo "exit=$?"
allentv-foundry: not a git repository: /home/allen/.local/share/foundry-walkthrough-scratch
exit=1
```

**Back-pressure refusal** — `implement` refuses to start (before any claim)
while too many PRs await a human; quote of the workflow's message from
`dagu/implement.yaml`, not executed here:

```text
FOUNDRY: back-pressure — $n PRs await review (stop_if=$STOP_IF); refusing to start.
```

**Failed runs park nothing.** A red step shows in the dagu UI; the
worktree and branch stay for inspection, and `dispatch claim` resumes an
existing claim when you re-run.

## Where to go next

- [`README.md`](https://github.com/allentv/foundry/blob/main/README.md) — install, quickstart, tuning knobs, safety
  model, and an honest limitations list.
- [`ARCHITECTURE.md`](https://github.com/allentv/foundry/blob/main/ARCHITECTURE.md) — component map, the implement
  lifecycle sequence, board data flow, and the enforcement-layer table.
- [`AGENTS.md`](https://github.com/allentv/foundry/blob/main/AGENTS.md) — the hard rules and the `mise run verify`
  gate for working on foundry itself.
- `openspec/specs/` — the behavioral contracts behind every exit code and
  label in this walkthrough (`gate-checks`, `triage-verdicts`,
  `work-claims`, `work-handoff`, `test-proofing`, `factory-board`, …).

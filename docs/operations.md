# Operating foundry

> `foundry` documentation — full map in the [README](https://github.com/allentv/foundry/blob/main/README.md).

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

# tune the watchdog for this pass (defaults: -ttl 2h -round-cap 3)
./bin/foundry dispatch watch -ttl 30m -round-cap 5

# schedule it in dagu; always dry-run the workflow first
dagu dry dagu/watch.yaml -- foundry=$PWD

# no registry: exit 2, names the registry, records nothing
XDG_CONFIG_HOME=$(mktemp -d) ./bin/foundry dispatch watch
```

The tick **cadence** is dagu's `schedule:` line in `dagu/watch.yaml`
(currently every 10 minutes); the **thresholds** are the two flags
above — non-positive values refuse with exit 2, and the flag defaults
are the watchdog's own constants, so an untuned invocation behaves
exactly as before the flags existed.

## Context packs (`dispatch context`)

`foundry dispatch context` is the workflows' single entry point for
per-issue context. Two depths on the verb, one more on the workflow axis:

- `-depth shallow` (default) — byte-for-byte the issue JSON the fetch
  steps consumed before this verb existed (`gh issue view --json
  title,body,labels` compatible), so triage's default fetch is a no-op
  switch.
- `-depth pack` — the deterministic markdown context pack: current
  issue, related GitHub work, local run history (journal checkpoints,
  evaluation artifacts), and any configured external sources, in a
  stable section order.
- workflow depth `deep` (`context` param on `dagu/implement.yaml`,
  default `pack`) — the pack plus a read-only synthesis step
  (`dagu/prompts/context.md`) that verifies every assumption recorded in
  the pack's run history against the current checkout and prepends its
  brief to the implement session's stdin. `dagu/triage.yaml` always
  fetches at the default `shallow`.

Every run ends with exactly one footprint line on STDERR:

```text
FOUNDRY: context issue=… depth=… sections=… related=… bytes=…
```

Failure paths carry only `FOUNDRY:` lines: an unknown `-depth` is a usage
error (exit 2), and `-depth pack` without a usable GitHub credential
refuses with exit 2 before any output. A missing `TARGET_REPO`/`ISSUE`
environment variable exits 1, the same as every other dispatch verb. The pack is written to the sibling
state dir (`<repo>-foundry/context/<issue>.pack.md`) by the workflow —
never inside the target checkout.

**Fallback at `deep`.** The synthesis step is advisory: it can fail, time
out, or emit an unusable brief, and the task then proceeds with the pack
alone — compose prints `FOUNDRY: context: synthesis brief unavailable;
proceeding with the pack` on stderr and continues. Never an exit, never a
park.

**External sources (optional, fail-soft).** Per-target config lives at
`~/.config/foundry/context/<owner>/<repo>` (mode 0600), `key=value` lines:

```ini
jira.base=https://acme.atlassian.net
jira.user=alice@example.com
jira.token_env=JIRA_TOKEN
confluence.base=https://acme.atlassian.net
confluence.user=alice@example.com
confluence.token_env=CONF_TOKEN
```

- **References, never values.** Config entries name an env var holding a
  credential (`jira.token_env`, `confluence.token_env`); foundry never
  stores or emits a credential value itself.
- **Operator identity only.** GitHub reads ride your own authenticated
  `gh` login; JIRA/Confluence reads use your own token from the referenced
  env var. A 403/404 omits that section with a `FOUNDRY:` line naming
  source and status, exit 0, never retried under any other identity.
- **Unconfigured is fine.** With no config file the pack contains the
  GitHub and local-history sections only; unreachable or malformed
  sources are omitted the same fail-soft way.

```sh
# one pack for one issue (writes only the footprint line to stderr)
TARGET_REPO=/path/to/checkout ISSUE=42 ./bin/foundry dispatch context -depth pack
```

## Retention (`dispatch prune`)

Sibling state grows with every run; `prune` bounds it. It is
registry-driven and needs **no GitHub credential** (it never calls
`gh`), and it refuses before deleting anything when no targets are
registered:

```sh
./bin/foundry dispatch prune              # 30-day window, every target
./bin/foundry dispatch prune -keep 168h   # 7-day window
```

Kept whatever their age: unconsumed inbox messages, leases
(`jobs/`), worktrees, checkpoints, journal entries at or above the last
checkpoint watermark, and the newest evaluation artifact per issue.
Removed once older than the window: consumed/quarantined inbox files,
journal quarantine records, detached-spawn `logs/`, older evaluation
runs, and journal entries already covered by a checkpoint (compaction
is atomic and replay-verified). A failing target prints a
`FOUNDRY:` line and exits 1 while the other targets still prune.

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

## Surfacing an evaluation (`evaluate -comment`)

```sh
./bin/foundry dispatch evaluate -comment
```

Posts the score summary to the evaluated issue as **exactly one
comment per evaluation run** (marker-file idempotency, `@` neutralized,
no labels, an explicit non-gating footer). The local artifact is
written first: a failed comment — including a missing gh credential,
named in the error — is a loud `FOUNDRY:` line and exit 1 with the
artifact kept. Without `-comment`, evaluation stays fully local.


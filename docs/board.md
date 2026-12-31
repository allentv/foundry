# Dashboard / task board

> `foundry` documentation — full map in the [README](https://github.com/allentv/foundry/blob/main/README.md).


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
| Board | six columns, task cards with `k/m` chips, the flow overview strip, the drawer (stage graph + recorded event history) |
| New task | the four `issue-task.md` sections; the target picker browses local checkouts (folder browser, slug preview) to add or remove targets without a restart |
| Run | dry-run preview of a task's plan, then an explicit confirm |
| Reviews | PRs awaiting `factory:review`, one confirm away from `review` |
| Report | `report` output for one target, rendered as text |
| System | `doctor` check rows with fix lines; `upgrade` behind confirm |

![Board](ui/board.webp)

![New task](ui/new-task.webp)

![Run](ui/run.webp)

![Review](ui/review.webp)

![Report](ui/report.webp)

![System before checks](ui/system.webp)

![System with live doctor output](ui/system-checks.webp)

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


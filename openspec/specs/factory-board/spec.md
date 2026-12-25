# factory-board Specification

## Purpose

Gives the maintainer one read-only kanban of factory **tasks** — the unit of
feature work, possibly spanning repos — showing how far along everything is,
derived from factory GitHub state only, with no external project-management
coupling and no engine vocabulary anywhere.

## Requirements

### Requirement: Task identity from factory GitHub state

A task SHALL be either (a) a factory-tracked issue whose body binds child
issues via `owner/repo#N` references, or (b) implicitly, any
factory-labeled issue that no task binds — a task of one. Nothing outside
the configured targets' GitHub state is read; no external
project-management system is consulted.

#### Scenario: Multi-repo feature collapses to one card

- **WHEN** issue `acme/api#10` (labeled `factory`) carries a body
  referencing `acme/web#22`, and both issues carry factory labels
- **THEN** the board shows one task card binding both, and `acme/web#22`
  does not appear as its own card

#### Scenario: Lone factory issue is a task of one

- **WHEN** a factory-labeled issue is referenced by no task body
- **THEN** it appears as its own task card

### Requirement: Bindings restricted to configured factory targets

A child SHALL be recognized only when its `owner/repo#N` reference names a
configured target AND the bound issue carries a factory label; references to
unknown repos or non-factory issues MUST bind nothing.

#### Scenario: External references are ignored

- **WHEN** a task body references `other/repo#5` outside the configured
  targets, or a factory issue references a non-factory issue
- **THEN** those references bind nothing and the non-factory issue never
  becomes a card

### Requirement: Child columns derive from state with fixed precedence

Each bound child issue SHALL be placed in exactly one column by this ordered
rule: `Done` (linked PR merged), `Parked` (label `factory:needs-human`),
`In review` (open PR labeled `factory:review`), `In progress` (branch
`foundry/issue-<n>` without an open review PR), `Ready` (label
`factory:ready`, no branch), else `Inbox`.

#### Scenario: Parked beats review labels

- **WHEN** a child carries both `factory:review` activity and
  `factory:needs-human`
- **THEN** it sits in `Parked`

#### Scenario: Claimed but not yet pushed

- **WHEN** branch `foundry/issue-42` exists and no open review PR does
- **THEN** the child sits in `In progress` even though `factory:ready` is
  also present

### Requirement: Task column is the weakest child, with parked override

A task's column SHALL be its least-advanced child under the blocking order
`Parked` < `Inbox` < `Ready` < `In progress` < `In review` < `Done`; a task
is `Done` only when every child is `Done`. The `Done` column is capped at
the 20 most recently completed tasks; branches matching
`foundry/issue-<n>` with no open issue are ignored rather than misfiled.

#### Scenario: One repo lags the feature

- **WHEN** a two-repo task has children `[Done, In progress]`
- **THEN** the task card sits in `In progress`

#### Scenario: A parked child surfaces the whole feature

- **WHEN** any child of a task sits in `Parked`
- **THEN** the task card sits in `Parked`

#### Scenario: Fully merged feature

- **WHEN** every child of the task has a merged PR
- **THEN** the task card sits in `Done` and counts toward the cap of 20

### Requirement: Cards carry progress at a glance

Every task card SHALL show its progress chip — children in `Done` over
total children (`k/m`) — alongside its title; multi-repo tasks present as
one card, never as fragments scattered across columns.

#### Scenario: Progress chip

- **WHEN** a task has three children, one merged
- **THEN** its card shows `1/3` on the board

### Requirement: Engine-invisible presentation

The board MUST NOT read engine state, and MUST NOT display engine names,
run identifiers, step names, or log paths anywhere — board or drawer. All
presentation vocabulary is factory vocabulary.

#### Scenario: Engine not running

- **WHEN** the dashboard is served while no workflow engine process exists
- **THEN** every column, card, and progress chip renders correctly from
  git and GitHub alone

#### Scenario: No engine identifiers leak

- **WHEN** the rendered board HTML and its JSON API are inspected
- **THEN** they contain no engine product name, run id, step name, or log
  file path

### Requirement: Progressive disclosure tiers

The board tier SHALL show only, per card: task identity, title, progress
chip, and the column. Issue bodies, comments, receipts, proofs, and gate
output MUST NOT appear on the board tier; the per-card drawer shows the
task's children with their individual columns, park reasons, and receipts —
fetched on demand from GitHub.

#### Scenario: Board stays high level

- **WHEN** a task spans two repos with long bodies and park comments
- **THEN** the board card shows only identity, title, progress chip, and
  column

#### Scenario: Drawer breaks the task down

- **WHEN** the maintainer opens a task card
- **THEN** the drawer lists each bound child with its own column and, where
  parked, its latest park reasons

### Requirement: Read-only guarantee

The dashboard's collectors MUST perform no mutations: no label edits, no
comments, no PR operations. Collector invocations are restricted to read
commands of `gh` and `git`. Beyond the collectors, the only mutations the
dashboard may perform are the two enumerated action verbs, each executed
solely by spawning the corresponding `allentv-foundry` CLI entry point as
a detached process — the server itself never invokes a mutating `gh` or
`git` command, and no other HTTP endpoint mutates.

#### Scenario: Read-only enforced by test

- **WHEN** the collector suite runs with a recording runner
- **THEN** every captured `gh` invocation uses a read subcommand (`list`,
  `view`, `api` with GET) and every `git` invocation is read-only

#### Scenario: Actions flow only through the CLI boundary

- **WHEN** an action request is accepted by the server
- **THEN** the only process it spawns is `allentv-foundry implement …`
  or `allentv-foundry triage …`, and no mutating `gh`/`git` invocation
  appears anywhere in the server's own code path

### Requirement: Localhost dashboard command with explicit targets

`allentv-foundry dashboard [<repo>…]` SHALL bind `127.0.0.1` on a
configurable port (default 7417) and print the URL. With no repo arguments
it SHALL print usage and exit non-zero; a repo argument that is not a git
checkout fails fast in the existing `allentv-foundry:` guard style.

#### Scenario: Start the board

- **WHEN** `dashboard /src/api /src/web` runs
- **THEN** it prints `http://127.0.0.1:7417` and serves one board whose
  cards aggregate tasks across both targets

#### Scenario: No targets given

- **WHEN** `dashboard` runs with no repo arguments
- **THEN** it prints usage and exits non-zero without binding a port

### Requirement: Self-contained embedded frontend

The dashboard SHALL serve a complete UI from inside the `allentv-foundry`
binary: the page and all its assets come from embedded files, the browser
fetches nothing from external origins (no CDN, font, script, or style
hosts), and running the dashboard requires no frontend toolchain on the
machine.

#### Scenario: Fresh install without a toolchain

- **WHEN** a user runs `allentv-foundry dashboard <repo>` from a released
  binary on a machine with no node, pnpm, or network asset hosts reachable
- **THEN** the board page loads fully and renders columns, cards, and the
  task drawer from `GET /api/board` alone

#### Scenario: No external asset requests

- **WHEN** the served page and its asset references are inspected
- **THEN** every referenced resource resolves to the same origin
  (`127.0.0.1`) — no external URLs anywhere in the bundle

### Requirement: Shipped page matches repository source

The build output embedded in the binary SHALL be verifiable against the
frontend source committed in the same repository: a freshness check fails
when `webui/src` (or frontend configuration) changed without regenerating
the committed build output, and passes when they match.

#### Scenario: Stale build output is caught

- **WHEN** a developer edits the frontend source, does not rebuild, and the
  freshness check runs (CI or release verification)
- **THEN** the check fails, naming the stale build output

#### Scenario: Fresh build output passes

- **WHEN** the committed build output was regenerated from the current
  source and the freshness check runs
- **THEN** the check passes

### Requirement: Safe rendering of untrusted issue text

Board and drawer content originates from GitHub issue titles, bodies, and
comments — untrusted input. The client SHALL render that text as text:
markup in the content must never execute as script or inject elements,
styles, or event handlers into the page.

#### Scenario: Markup in an issue title stays inert

- **WHEN** a task title contains `<script>` markup or an `onerror=`-style
  attribute payload
- **THEN** the card displays the literal characters and no script runs, no
  element is added, and the payload appears escaped in the DOM

### Requirement: Client refresh stays rate-bounded

The board page SHALL poll `GET /api/board` no more often than once every
five seconds, preserving the current cadence under the new stack.

#### Scenario: Poll interval

- **WHEN** the page's refresh behavior is inspected
- **THEN** the automatic refetch interval is ≥ 5000 ms

### Requirement: Action endpoints spawn only the CLI entry points

The dashboard SHALL expose exactly two mutating endpoints,
`POST /api/board/actions/requeue` and `POST /api/board/actions/retriage`,
each taking a JSON body naming a target of the form `owner/repo#N`. An
accepted request SHALL spawn the matching `allentv-foundry` CLI entry
point detached and respond `202` with the started command and log
location.

#### Scenario: Accepted requeue starts the pipeline

- **WHEN** a valid requeue request names a configured target below the
  back-pressure threshold
- **THEN** the server spawns `allentv-foundry implement <repo> <n>`
  detached and responds `202` carrying the command and log location

### Requirement: Deterministic refusals spawn nothing

Before spawning, the server SHALL re-check, using read-only calls only,
the deterministic conditions the CLI would refuse on, and MUST spawn
nothing on any refusal: `400`/`404` for an unknown verb or malformed
body, `409` for an unconfigured or malformed target, `409` naming
back-pressure when the review backlog is at or above the stop-if
threshold.

#### Scenario: Back-pressure refuses synchronously

- **WHEN** requeue is requested while open PRs labeled `factory:review`
  are at or above the stop-if threshold
- **THEN** the response is `409` naming back-pressure and no process is
  spawned

#### Scenario: Unknown verb spawns nothing

- **WHEN** a POST targets an action verb other than `requeue` or
  `retriage`
- **THEN** the response is an error (`404`) and no process is spawned

#### Scenario: Unconfigured target spawns nothing

- **WHEN** the body names a repo outside the configured targets or a
  malformed `owner/repo#N`
- **THEN** the response is `409` naming the target problem and no
  process is spawned

### Requirement: Outcomes surface through the existing refresh

An accepted action SHALL require no new client protocol: the board's
existing rate-bounded poll reflects the outcome once the pipeline writes
GitHub state. The immediate response carries only start confirmation or
the refusal reason.

#### Scenario: Poll picks up the outcome

- **WHEN** an accepted action's pipeline later applies labels or opens a
  pull request
- **THEN** the next poll's JSON shows the child's column change with no
  further client action

#### Scenario: Refusal is shown, not swallowed

- **WHEN** an action request returns `409`
- **THEN** the drawer displays the refusal reason and no state has
  changed

### Requirement: Drawer action affordances

Action controls SHALL appear only inside the task drawer, on the child
row they act on; board-tier cards remain action-free. A control SHALL
require an inline confirmation step before any request is sent, and
cancelling MUST send nothing.

#### Scenario: Cards stay action-free

- **WHEN** the board renders
- **THEN** no control that sends a request appears on any task card

#### Scenario: Inline confirmation gates the request

- **WHEN** the user activates `requeue` on a drawer child row
- **THEN** no request is sent until that row's confirmation is accepted,
  and cancelling the confirmation sends no request

### Requirement: Distilled ask for children awaiting intervention

The drawer SHALL present, for each child awaiting human intervention
(parked, `factory:needs-info`, `factory:needs-maintainer`), a single
plain-language ask line above the raw evidence: what is needed from the
maintainer and which hand-back verb resumes the child. The raw reason
stays reachable directly below; asks derive from state only and MUST
never be invented.

#### Scenario: Parked child leads with the ask

- **WHEN** the drawer opens on a task with a parked child
- **THEN** that row shows the ask line first and the raw park reason
  immediately below, and a child awaiting nothing shows no ask line

#### Scenario: Awaiting-info child asks for the answer

- **WHEN** a child carries `factory:needs-info`
- **THEN** its ask points at answering the open question, with
  re-triage as the hand-back verb

### Requirement: Ready next step for human-owned states

Where the maintainer's own task is the bottleneck, the drawer SHALL
offer the review work as a link that mutates nothing: a child in
`In review` presents the review link instead of any restart control,
and a back-pressure refusal names the backlog size and links the
awaiting review work.

#### Scenario: In review child offers review, not restart

- **WHEN** a child sits in `In review`
- **THEN** its drawer row offers a link to the awaiting review work and
  no mutating control

#### Scenario: Back-pressure names the next step

- **WHEN** a requeue request is refused for back-pressure
- **THEN** the refusal body carries the backlog size and the review link
  as the next step

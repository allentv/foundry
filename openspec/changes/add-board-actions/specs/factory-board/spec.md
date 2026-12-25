# Spec Delta

## Purpose

Gives the maintainer the missing half of the loop: from the drawer where
a stalled child and its park reason are already visible, restart the two
pipelines the factory owns — without letting the dashboard become an
actor that bypasses them.

## MODIFIED Requirements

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

## ADDED Requirements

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

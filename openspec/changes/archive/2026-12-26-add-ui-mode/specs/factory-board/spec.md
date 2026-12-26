# Spec Delta

## MODIFIED Requirements

### Requirement: Read-only guarantee

The dashboard's collectors MUST perform no mutations: no label edits,
no comments, no PR operations — collector invocations are restricted to
read commands of `gh` and `git`. Beyond the collectors, the only
mutations the dashboard may perform are those named in a single
**action-verb allowlist**, each verb executed solely by spawning its
`allentv-foundry` CLI entry point detached. No HTTP endpoint outside
the allowlist mutates.

#### Scenario: Read-only enforced by test

- **WHEN** the collector suite runs with a recording runner
- **THEN** every captured `gh` invocation uses a read subcommand (`list`,
  `view`, `api` with GET) and every `git` invocation is read-only

#### Scenario: Actions flow only through the CLI boundary

- **WHEN** an action request is accepted by the server
- **THEN** the only process it spawns is the CLI entry point the verb
  table names, and no mutating `gh`/`git` invocation appears anywhere
  in the server's own code path

#### Scenario: Unknown verbs are outside the allowlist

- **WHEN** a POST targets any path under the action route that the verb
  table does not name
- **THEN** the response is `404` and no process is spawned

### Requirement: Action endpoints spawn only the CLI entry points

The dashboard SHALL expose actions at
`POST /api/board/actions/<verb>` for every verb in the allowlist table.
Each table row SHALL declare an execution mode: **detached** verbs
(mutating) spawn the matching `allentv-foundry` CLI entry point
detached and respond `202` with the started command and log location;
**sync** verbs (read-only outputs: report, doctor, dry-run) run the
entry point to completion and respond `200` with the command and
captured output. Every verb SHALL carry its own deterministic refusal
ladder, evaluated read-only and synchronously before any spawn; the
existing verbs keep their ladders unchanged.

#### Scenario: Accepted requeue starts the pipeline

- **WHEN** a valid requeue request names a configured target below the
  back-pressure threshold
- **THEN** the server spawns `allentv-foundry implement <repo> <n>`
  detached and responds `202` carrying the command and log location

#### Scenario: A new detached verb spawns only its own entry point

- **WHEN** a valid `upgrade` action request arrives
- **THEN** the server spawns `allentv-foundry upgrade` detached and
  responds `202` carrying the command and log location

#### Scenario: A sync verb answers with its output

- **WHEN** a valid `report` action request names a configured target
- **THEN** the server runs `allentv-foundry report <repo>` to
  completion and responds `200` carrying the command and the captured
  output

### Requirement: Deterministic refusals spawn nothing

Before spawning, the server SHALL re-check, using read-only calls only,
the deterministic conditions the CLI would refuse on, and MUST spawn
nothing on any refusal. The per-verb ladder SHALL be defined with the
verb's specification; refusals remain synchronous and deterministic.

#### Scenario: Back-pressure refuses synchronously

- **WHEN** requeue is requested while open PRs labeled `factory:review`
  are at or above the stop-if threshold
- **THEN** the response is `409` naming back-pressure and no process is
  spawned

#### Scenario: Unknown verb spawns nothing

- **WHEN** a POST targets an action verb other than one named in the
  allowlist table
- **THEN** the response is `404` and no process is spawned

#### Scenario: Malformed body spawns nothing

- **WHEN** a POST body is not the verb's pinned JSON shape
- **THEN** the response is `400` and no process is spawned

#### Scenario: Unconfigured target spawns nothing

- **WHEN** the body names a repo outside the configured targets or a
  malformed `owner/repo#N`
- **THEN** the response is `409` naming the target problem and no
  process is spawned

### Requirement: Localhost dashboard command with explicit targets

`allentv-foundry dashboard [<repo>…]` SHALL bind `127.0.0.1` on a
configurable port (default 7417) and print the URL; with no repo
arguments it SHALL print usage and exit non-zero. On a successful start
with repo arguments it SHALL record them (absolutized) in the target
registry at `~/.config/foundry/targets` for the next bare invocation;
the registry is configuration, never written inside a target.

#### Scenario: Start the board

- **WHEN** `dashboard /src/api /src/web` runs
- **THEN** it prints `http://127.0.0.1:7417`, serves one board whose
  cards aggregate tasks across both targets, and records both paths in
  the target registry

#### Scenario: Non-git repo argument fails fast

- **WHEN** a repo argument is not a git checkout
- **THEN** it fails in the existing `allentv-foundry:` guard style
  without binding a port

#### Scenario: No targets given

- **WHEN** `dashboard` runs with no repo arguments
- **THEN** it prints usage and exits non-zero without binding a port

#### Scenario: Registry round-trip

- **WHEN** `dashboard /src/api` has started successfully and later
  bare `allentv-foundry` runs
- **THEN** the UI starts serving a board that includes `/src/api`

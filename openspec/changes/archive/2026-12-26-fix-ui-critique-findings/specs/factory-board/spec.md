# Spec Delta

## Purpose

Closes the P0 `F112`: a sync verb whose CLI run fails a check must
carry its diagnosis to the screen instead of discarding it behind an
HTTP 500.

## MODIFIED Requirements

### Requirement: Action endpoints spawn only the CLI entry points

The dashboard SHALL expose actions at
`POST /api/board/actions/<verb>` for every verb in the allowlist table.
Each table row SHALL declare an execution mode, independent of whether
the verb mutates: **detached** rows spawn the matching
`allentv-foundry` CLI entry point detached and respond `202` with the
started command and log location; **sync** rows run the entry point to
completion and respond `200` with the command and captured output —
used for read-only outputs (report, doctor, dry-run) and for the fast
config mutations (`add-target`, `remove-target`) whose result the
screen needs immediately. Every verb SHALL carry its own deterministic
refusal ladder, evaluated read-only and synchronously before any
spawn; the existing verbs keep their ladders unchanged.

#### Scenario: Accepted requeue starts the pipeline

- **WHEN** a valid requeue request names a configured target below the
  back-pressure threshold
- **THEN** the server spawns `allentv-foundry implement <repo> <n>`
  detached and responds `202` carrying the command and log location

#### Scenario: A sync verb answers with its output

- **WHEN** a valid `report` action request names a configured target
- **THEN** the server runs `allentv-foundry report <repo>` to
  completion and responds `200` carrying the command and the captured
  output

#### Scenario: The version row answers with the version

- **WHEN** a valid `version` action request arrives
- **THEN** the server runs `allentv-foundry version` to completion and
  responds `200` carrying `foundry <version>` as the output — the
  System screen's header strip and post-upgrade poll read from it

#### Scenario: A sync mutating verb still runs through the CLI

- **WHEN** a valid `add-target` action request arrives for a usable
  unconfigured checkout
- **THEN** the server runs `allentv-foundry target add <path>` to
  completion — the only spawn — and responds `200` carrying the
  command and the captured output

## ADDED Requirements

### Requirement: A failed sync run answers with its diagnosis

When a sync row's entry point runs to completion and exits non-zero
with non-empty captured stdout, the response SHALL be `200` carrying
that output — the diagnosis (failing checks, refusal text) is the
product result the screen renders. `500` SHALL be reserved for the
case where the entry point could not be run at all (spawn or exec
failure with no captured output); no partial result SHALL be presented
as a diagnosis.

#### Scenario: A failing check is a 200 diagnosis, not a 500

- **WHEN** a valid `doctor` action request runs and the CLI exits
  non-zero with its diagnosis on stdout (a FAIL row plus fix line)
- **THEN** the server responds `200` carrying that stdout as the
  output, and the System screen renders the failing check instead of a
  generic error

#### Scenario: 500 only when the run never happened

- **WHEN** a sync action's entry point cannot be executed at all (no
  process started or no output captured)
- **THEN** the server responds `500` naming the spawn failure, and the
  screen shows the failure rather than a diagnosis

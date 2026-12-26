# Spec Delta

## ADDED Requirements

### Requirement: Directory listing for the path picker

The dashboard SHALL expose a read-only directory-listing endpoint for
the onboarding picker: given a path it answers with each entry's name,
directory-ness, and git-checkout-ness, plus the `owner/repo` slug
derived read-only from a checkout's origin remote. It mutates nothing
and spawns nothing; a malformed path answers `400`, a missing or
non-directory path `404`. It is a navigation read only — never a
source of target choices or board data, which stay on the board
payload's `targets` key.

#### Scenario: Listing marks checkouts and derives slugs

- **WHEN** the picker requests the listing of a directory containing
  one git checkout with origin `git@github.com:acme/api.git` and one
  plain folder
- **THEN** the response names both entries, marks only the first a
  checkout, and carries the slug `acme/api` for it

#### Scenario: Entry names are data, never markup

- **WHEN** a directory contains an entry named `<img onerror=…>`
- **THEN** the name reaches the client as text and renders as that
  literal name, executing nothing

#### Scenario: Missing path is a deterministic refusal

- **WHEN** the listing is requested for a path that does not exist or
  is not a directory
- **THEN** the response is `404` and nothing is spawned

### Requirement: Runtime target onboarding actions

The action-verb allowlist table SHALL gain two sync rows,
`add-target` (body: a filesystem path — the only place the wire
carries a path, over localhost, never into collectors or `gh`/`git`)
and `remove-target` (body: a configured `owner/repo` slug). Each row
SHALL evaluate its refusal ladder read-only before spawning, then run
its `allentv-foundry target …` CLI entry point to completion and
answer `200` with the command and captured output.

#### Scenario: Unusable path refuses before any spawn

- **WHEN** `add-target` names a path that is not a git checkout, has
  no origin remote, or is already configured
- **THEN** the response is `409` naming the problem, no process is
  spawned, and the registry is unchanged

#### Scenario: Malformed add body refuses before any spawn

- **WHEN** the `add-target` body is not a JSON object carrying a
  string path
- **THEN** the response is `400` and no process is spawned

#### Scenario: Removing the last target refuses

- **WHEN** `remove-target` names the only configured target
- **THEN** the response is `409` naming the reason, no process is
  spawned, and the registry still holds the path

### Requirement: Accepted target changes apply without restart

An accepted `add-target` SHALL append the absolutized path to the
target registry (configuration outside every target); an accepted
`remove-target` SHALL delete that line. The running board SHALL serve
the resulting target set on its next poll, and the next bare
invocation SHALL inherit it.

#### Scenario: Add onboards immediately

- **WHEN** a valid `add-target` request names a usable checkout with
  origin `git@github.com:acme/api.git`
- **THEN** the server runs `allentv-foundry target add <path>` to
  completion, answers `200` with the captured output carrying slug
  `acme/api`, and the next board payload's `targets` includes
  `acme/api` with the registry holding the new path

#### Scenario: Remove drops the target from the live board

- **WHEN** a valid `remove-target` request names a configured slug
  other than the last one
- **THEN** the server runs `allentv-foundry target remove <path>` to
  completion, answers `200`, and the next board payload no longer
  includes that slug nor its tasks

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

#### Scenario: A new detached verb spawns only its own entry point

- **WHEN** a valid `upgrade` action request arrives
- **THEN** the server spawns `allentv-foundry upgrade` detached and
  responds `202` carrying the command and log location

#### Scenario: A sync verb answers with its output

- **WHEN** a valid `report` action request names a configured target
- **THEN** the server runs `allentv-foundry report <repo>` to
  completion and responds `200` carrying the command and the captured
  output

#### Scenario: A sync mutating verb still runs through the CLI

- **WHEN** a valid `add-target` action request arrives for a usable
  unconfigured checkout
- **THEN** the server runs `allentv-foundry target add <path>` to
  completion — the only spawn — and responds `200` carrying the
  command and the captured output

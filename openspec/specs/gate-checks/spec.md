# gate-checks Specification

## Purpose

Runs the target repository's configured checks and emits one machine-readable
verdict that decides whether a change may proceed, failing closed whenever
the checks configuration itself is unusable.

## Requirements

### Requirement: Single verdict line with fixed exit codes

The gate SHALL execute every configured check and end with exactly one final
verdict line: `FOUNDRY_GATE: PASS checks=<n>` and exit 0 when all checks
pass, `FOUNDRY_GATE: FAIL failed=<n> checks=<n>` and exit 1 when any check
fails, or `FOUNDRY_GATE: MISCONFIGURED <detail>` and exit 2 when the
configuration cannot be used. No other output SHALL be interpreted as a
verdict.

#### Scenario: All checks pass

- **WHEN** every configured check exits 0
- **THEN** the gate prints `FOUNDRY_GATE: PASS checks=<n>` and exits 0

#### Scenario: One check fails

- **WHEN** at least one configured check exits non-zero while others pass
- **THEN** the gate prints per-check lines including `gate: <name> FAIL`,
  ends with `FOUNDRY_GATE: FAIL failed=<n> checks=<n>`, and exits 1

### Requirement: Fail closed on unusable configuration

The gate MUST exit 2 with an `MISCONFIGURED` verdict when `FOUNDRY_GATES_CONF`
is unset, when the named file does not exist, when the file contains no check
lines, or when any non-comment line is malformed (no `=`, or empty name or
command). A missing or broken configuration MUST NEVER produce a green run.

#### Scenario: Unset configuration variable

- **WHEN** the gate runs with `FOUNDRY_GATES_CONF` unset
- **THEN** it prints a `MISCONFIGURED` verdict naming the variable and exits 2

#### Scenario: Malformed check line

- **WHEN** the conf contains a non-comment line without a `name=command` shape
- **THEN** it prints `MISCONFIGURED malformed line …` and exits 2 without
  running any check

### Requirement: Check execution semantics

Each non-empty, non-comment line SHALL be read as `<name>=<command>` split on
the first `=`; the command SHALL run through the shell with the current
directory as its working directory, and each check SHALL report
`gate: <name> OK` or `gate: <name> FAIL` as it completes.

#### Scenario: Checks run in the worktree

- **WHEN** the gate is invoked from a worktree directory with a conf of two commands
- **THEN** both commands execute with that worktree as their working directory
  and two `gate:` result lines are printed before the verdict

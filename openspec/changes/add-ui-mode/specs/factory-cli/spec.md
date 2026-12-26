# Spec Delta

## MODIFIED Requirements

### Requirement: Argument guards fail fast with usage errors

Missing subcommands, unknown commands, missing or non-directory repo
paths, non-git repo paths, and misplaced options MUST each produce a
clear error on stderr and a non-zero exit; `-h`/`--help`/`help` SHALL
print usage and exit 0. **BREAKING**: no arguments to the CLI SHALL
start UI mode from the recorded target registry instead of printing
usage; with no recorded targets it SHALL fail fast as `dashboard` does.

#### Scenario: Non-git target

- **WHEN** `report` is given a directory that is not a git repository
- **THEN** it prints `allentv-foundry: not a git repository: <path>` and
  exits 1

#### Scenario: Bare invocation starts UI mode

- **WHEN** `allentv-foundry` runs with no arguments and the target
  registry lists at least one existing git checkout
- **THEN** it serves the dashboard at `http://127.0.0.1:7417` and
  prints the URL

#### Scenario: Bare invocation without targets fails fast

- **WHEN** `allentv-foundry` runs with no arguments and the target
  registry is missing, empty, or names no existing checkout
- **THEN** it prints usage and exits non-zero without binding a port

#### Scenario: Help still prints usage

- **WHEN** `allentv-foundry -h` runs
- **THEN** usage is printed and the exit code is 0

### Requirement: Issue filing uses foundry's template without touching the target

`issue <repo> <title>` SHALL create a GitHub issue in the target
repository using the bundled template body file by default, or a caller
supplied body file when `--body-file FILE` is given (the UI's composed
form content); it MUST NOT write any file into the target checkout.

#### Scenario: File an issue

- **WHEN** `issue /src/api "Add health endpoint"` runs with `gh`
  authenticated
- **THEN** a new issue exists with the template sections as its body
  and the target working tree is unchanged

#### Scenario: Composed body override

- **WHEN** `issue /src/api "Add health endpoint" --body-file /tmp/body.md`
  runs
- **THEN** the new issue's body is the contents of `/tmp/body.md` and
  no foundry or target file is modified

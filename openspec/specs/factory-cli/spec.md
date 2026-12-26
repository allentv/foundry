# factory-cli Specification

## Purpose

Provides one self-locating entry point that resolves foundry's checkout, gate
configuration, and workflow invocation so users never handle internal paths
or parameters.

## Requirements

### Requirement: Root resolution without configuration

The CLI SHALL resolve its checkout from `FOUNDRY_ROOT` when set, otherwise
from the resolved executable location (symlinks followed) two directory levels
up, and MUST fail with a clear message when that location does not contain a
`dagu/` directory.

#### Scenario: Installed via symlink

- **WHEN** `~/.local/bin/allentv-foundry` is a symlink to
  `~/.local/share/foundry/bin/foundry`
- **THEN** commands operate on `~/.local/share/foundry` as the root

### Requirement: Gates configuration lookup order

For `implement`, the gate checks file SHALL be resolved as: explicit
`--gates FILE`, then `~/.config/foundry/<repo-basename>.conf`, then
`~/.config/foundry/gates.conf`, then the checkout's bundled `gates.conf`;
`implement` MUST fail with a clear message when the resolved file does not
exist. No lookup path may resolve inside the target repository.

#### Scenario: Per-repo user config wins

- **WHEN** both `~/.config/foundry/api.conf` and `~/.config/foundry/gates.conf` exist
  and the target repo directory is named `api`
- **THEN** `api.conf` is passed as the gate configuration

### Requirement: Workflow invocation and flags

`implement`, `triage`, `review`, and `report` SHALL invoke the bundled dagu
workflows with `foundry=<root>`, an absolutized `repo` (trailing slash
removed), and the issue or PR number; `--dry` SHALL select simulation instead
of execution; `--stop-if N` SHALL override the back-pressure parameter;
`--base NAME` SHALL be exported as `FOUNDRY_BASE`; `gates=` SHALL be passed
only for `implement`.

#### Scenario: Dry run of implement

- **WHEN** `implement /src/api 7 --dry` runs with no extra flags
- **THEN** dagu simulates `implement.yaml` with `foundry`, `repo`, `issue`,
  and the resolved `gates` parameters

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

### Requirement: Doctor reports prerequisites with fixes

`doctor` SHALL check for `omp`, `dagu`, and `gh` (plus `gh` authentication),
the checkout's required files, and the charter's machine-read section; every
failure MUST print a `fix:` line (omp via `curl -fsSL https://omp.sh/install
| sh`, dagu via release installer and never npm, gh via cli.github.com);
`doctor` SHALL print the resolved checkout, config, and state locations, and
exit non-zero when any check fails.

#### Scenario: Missing omp

- **WHEN** `omp` is not on PATH
- **THEN** doctor prints `FAIL : omp on PATH` with the omp installer fix line
  and exits non-zero

### Requirement: Issue filing uses foundry's template without touching the target

`issue <repo> <title>` SHALL create a GitHub issue in the target repository
using the bundled template body file by default, or a caller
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

### Requirement: Target registry entry points

`allentv-foundry target add <path>` SHALL record a guarded checkout
in the target registry and print its derived `owner/repo` slug,
refusing a path already recorded; `target remove <target>` SHALL drop
the registry line matching a given slug or path, refusing when none
matches. Both MUST write only the registry — never a target's working
tree — fail in the `allentv-foundry:` guard style, and appear in
usage.

#### Scenario: Add records a checkout and prints the slug

- **WHEN** `target add /src/api` runs on a checkout whose origin is
  `git@github.com:acme/api.git`
- **THEN** the registry gains the absolutized `/src/api`, stdout
  carries `acme/api`, the exit code is 0, and the target working tree
  is unchanged

#### Scenario: Add refuses a non-git path

- **WHEN** `target add /tmp/notes` runs on a directory that is not a
  git checkout
- **THEN** it prints an `allentv-foundry:` guard error naming the
  path, exits non-zero, and the registry is unchanged

#### Scenario: Add refuses a duplicate record

- **WHEN** `target add /src/api` runs while the registry already
  records that path
- **THEN** it prints an `allentv-foundry:` error naming the already
  recorded path, exits non-zero, and the registry is unchanged

#### Scenario: Remove drops exactly the matching line

- **WHEN** `target remove acme/api` runs while the registry records
  `/src/api` (origin `acme/api`) and `/src/web`
- **THEN** the `/src/api` line is gone, `/src/web` is intact, and the
  exit code is 0

#### Scenario: Remove refuses an unrecorded target

- **WHEN** `target remove acme/other` runs while no recorded line
  derives that slug
- **THEN** it prints an `allentv-foundry:` error, exits non-zero, and
  the registry is unchanged

#### Scenario: Usage lists the target commands

- **WHEN** usage is printed
- **THEN** it lists the `target add` and `target remove` command lines

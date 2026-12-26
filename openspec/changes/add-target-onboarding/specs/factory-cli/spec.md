# Spec Delta

## ADDED Requirements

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

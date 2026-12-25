# trust-register Specification

## Purpose

Keeps every assumption the factory's enforcement layers rely on named, owned,
sign-offed, and backed by a check, so accountability cannot silently drift
out of the checkout.

## Requirements

### Requirement: Register lives at policy/TRUST.md with named entries

The repository MUST contain `policy/TRUST.md` with an `## Assumptions`
section. Every entry MUST state (a) the assumption in one sentence, (b) a
sign-off owner — a named person or an explicit role, never blank — and (c)
the check or enforcement layer that backs it.

#### Scenario: Entry shape

- **WHEN** the register is read
- **THEN** each listed assumption carries an assumption statement, a
  sign-off owner, and a backing check or layer

### Requirement: Doctor requires the register

`doctor` MUST check for `policy/TRUST.md` containing the `## Assumptions`
section and MUST report `FAIL` with a `fix:` line restoring it from git when
it is missing or lacks the section, exiting non-zero.

#### Scenario: Register deleted from a checkout

- **WHEN** doctor runs in a checkout without `policy/TRUST.md`
- **THEN** it prints a `FAIL` line naming the file with a restore fix and
  exits non-zero

### Requirement: Every enforcement layer is covered

The register MUST carry at least one entry for each layer in the README's
enforcement table — guidance, in-session block, deterministic gate, cold
verification, and the merge boundary — so each layer's known assumptions are
visible in one place. Coverage is validated at review time, not by doctor.

#### Scenario: A layer's assumptions are findable

- **WHEN** a maintainer asks which assumptions the deterministic gate relies on
- **THEN** the register names them under an entry that references the gate

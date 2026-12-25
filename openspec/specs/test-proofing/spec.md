# test-proofing Specification

## Purpose

Defines what the cold verifier must demonstrate before approving a change:
that every new or changed test can actually fail (per-test mutation
evidence), and the per-requirement status receipt the human merger reads.

## Requirements

### Requirement: Per-test mutation evidence

Before returning `approve`, the verifier MUST introduce one targeted defect
per new or changed test — a defect that test is meant to catch — run the
test, observe it fail, and record each kill in `proof`. An approve verdict
without recorded mutation evidence MUST NOT be possible.

#### Scenario: Approval carries kill evidence

- **WHEN** the verifier returns `verdict: approve`
- **THEN** `proof` lists, for each new or changed test, the mutation
  introduced and the observed failing output

#### Scenario: A planted defect that doesn't fail the test

- **WHEN** a mutation intended for a specific test leaves that test passing
- **THEN** the verdict is `reject` and `reasons` names the vacuous test

### Requirement: Bounded mutation effort with a clean restore

Mutation work MUST be capped (default 5 mutants per run; tests beyond the
cap still covered by the whole-fix revert proof) and the worktree MUST be
restored to a clean state before the verdict is returned. The applied cap
MUST be noted in `proof`.

#### Scenario: Worktree clean after mutations

- **WHEN** the verifier finishes its mutation pass
- **THEN** `git status --porcelain` in the worktree is empty before the
  verdict is emitted

#### Scenario: Cap reached

- **WHEN** the mutation cap is reached with tests remaining
- **THEN** the verifier notes the cap in `proof` and continues to the
  whole-fix revert proof rather than mutating further

### Requirement: Requirements receipt emission

The verifier's structured output MUST include a receipt covering every
requirement stated in the issue (its Scope and Exit gate sections), each
with exactly one status from `Proven`, `Tested`, `Trusted`, `Not
applicable`. When the issue states no explicit requirements, the receipt
MUST say so rather than being empty.

#### Scenario: Receipt with statuses

- **WHEN** the issue states three requirements and verification completes
- **THEN** the output contains one receipt line per requirement, each with
  one of the four allowed statuses

#### Scenario: Issue without stated requirements

- **WHEN** the issue's Scope and Exit gate name no requirements
- **THEN** the receipt contains a single line stating no requirements were
  stated

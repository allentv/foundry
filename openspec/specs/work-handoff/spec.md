# work-handoff Specification

## Purpose

Converts verifier and reviewer verdicts into GitHub state through fixed code
paths, so the model never decides what gets pushed, parked, or labeled — and
nothing ever merges automatically.

## Requirements

### Requirement: Approve path opens a lease-pinned draft PR

When the verifier verdict is `approve` and the worktree is clean, the handoff
SHALL push the claimed branch with `--force-with-lease` pinned to the base SHA
recorded at claim time, open a **draft** PR labeled `factory:review`, apply
`factory:ready` to the issue, and print a `FOUNDRY: draft PR <url>` line.
The PR body SHALL include the verifier's proof.

#### Scenario: Clean approved change

- **WHEN** verdict is `approve`, the worktree is clean, and the branch has not moved
- **THEN** a draft PR exists with the `factory:review` label and the issue
  carries `factory:ready`

### Requirement: Anything other than approve parks with evidence

A non-`approve` verdict, a dirty worktree at handoff, or a missing claim
record MUST park the issue: apply `factory:needs-human`, post one comment
carrying the verdict, reasons, and proof, push nothing, open no PR, and exit
0. Agent-authored text MUST have `@` neutralized.

#### Scenario: Verifier rejects

- **WHEN** verdict is `reject` with reasons
- **THEN** the issue is labeled `factory:needs-human`, the evidence comment is
  posted, and no branch is pushed

#### Scenario: Dirty worktree at handoff

- **WHEN** `git status --porcelain` in the worktree is non-empty
- **THEN** the issue parks with the dirty-worktree verdict and nothing is pushed

### Requirement: Lease refusal is a hard failure

When the push lease is refused (the branch moved since claim), the handoff
MUST exit non-zero without parking or opening a PR, leaving the run visibly
red for a human.

#### Scenario: Branch moved under us

- **WHEN** the recorded base SHA no longer matches the branch tip
- **THEN** the push is refused, nothing is parked or opened, and the command
  exits non-zero

### Requirement: Review posts exactly one verdict label

Review handoff SHALL accept only `approve` or `request_changes` (anything
else exits non-zero), clear prior verdict labels, apply the new one, and post
exactly one report comment with `@` neutralized. It MUST never approve the PR
in GitHub's sense, request changes in GitHub's sense, or merge — the label is
a recommendation.

#### Scenario: Verdict replaces the previous one

- **WHEN** a PR labeled `factory-approved` is re-reviewed as `request_changes`
- **THEN** `factory-approved` is removed, `factory-request-changes` is applied,
  and one new report comment exists

#### Scenario: Unknown verdict is rejected

- **WHEN** the verdict string is not `approve` or `request_changes`
- **THEN** the command prints an unknown-verdict error and exits non-zero
  without touching labels

### Requirement: Draft PR carries the requirements receipt

When a requirements receipt is supplied with an approve verdict, the handoff
SHALL include it in the draft PR body as its own section: one line per
stated requirement with a status of `Proven`, `Tested`, `Trusted`, or `Not
applicable`. The receipt is agent-authored text and MUST have `@`
neutralized like the rest of the body. With no receipt supplied, the body
carries the proof alone and no receipt section, and the run proceeds.

#### Scenario: Receipt rendered in the PR body

- **WHEN** the verify step supplies a receipt alongside an approve verdict
- **THEN** the draft PR body contains a receipt section where every line
  uses one of the four allowed statuses and every `@` is written as `&#64;`

#### Scenario: No receipt supplied

- **WHEN** the verify step returns approve without a receipt
- **THEN** the draft PR body contains the verifier's proof and no empty
  receipt section

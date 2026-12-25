# Spec Delta

## ADDED Requirements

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

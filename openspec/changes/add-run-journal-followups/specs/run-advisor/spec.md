# Spec Delta

## ADDED Requirements

### Requirement: Evaluation result can be surfaced as one GitHub comment

The `foundry dispatch evaluate` command SHALL accept a `-comment` flag
that posts the run's score summary to the evaluated issue as exactly
one comment per evaluation run — idempotent under repetition,
`@`-neutralized, and explicitly marked as non-gating — after the local
artifact has been written.

#### Scenario: comment posted once per run

- **WHEN** evaluate runs with `-comment` twice for the same run
- **THEN** the issue carries exactly one evaluation comment, and a
  second invocation either skips posting or writes a new run's comment —
  never a duplicate of the same run's

#### Scenario: artifact survives a failed comment

- **WHEN** `-comment` is requested but the GitHub comment fails
- **THEN** the evaluation artifact exists and is complete, the failure
  is printed as a loud `FOUNDRY:` line, and the run exits non-zero

#### Scenario: comment cannot gate

- **WHEN** the evaluation comment is posted
- **THEN** its text states the rubric score and findings, carries no
  verdict label, applies no labels, and contains no `@` mentions —
  surfacing changes no workflow state

#### Scenario: refusal without credential

- **WHEN** `-comment` is requested and no usable GitHub credential
  exists
- **THEN** the run refuses the comment step naming the missing
  prerequisite, still leaves the local artifact written, and exits
  non-zero

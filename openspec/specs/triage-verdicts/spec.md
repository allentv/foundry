# triage-verdicts Specification

## Purpose

Derives the triage verdict deterministically in code from a graded issue
submission, so labels and reporter communication never depend on model
judgment at decision time.

## Requirements

### Requirement: Verdict mapping is fixed code, not model output

Given graded fields, the verdict SHALL be computed as: `needs-info` when any
sufficiency field (`what_now`, `what_next`, `where_start`) is `partial` or
`missing`; otherwise `needs-maintainer` when `reproduction` is not
`confirmed`; otherwise `ready`. The verdict and grades MUST be echoed as a
single `FOUNDRY_TRIAGE: verdict=… reproduction=… confidence=… priority=…`
line.

#### Scenario: Sufficiency gap wins

- **WHEN** `what_now` is `partial` and reproduction is `confirmed`
- **THEN** the verdict is `needs-info`

#### Scenario: Unconfirmed reproduction on a complete issue

- **WHEN** all sufficiency fields are `answered` and reproduction is `not_confirmed`
- **THEN** the verdict is `needs-maintainer`

#### Scenario: Fully confirmed issue

- **WHEN** all sufficiency fields are `answered` and reproduction is `confirmed`
- **THEN** the verdict is `ready`

### Requirement: Exactly one verdict label is applied

The three verdict labels SHALL be created idempotently on the repository; the
chosen verdict label MUST be applied and the two others removed; any label
operation failure MUST exit non-zero.

#### Scenario: Switching verdicts on retriage

- **WHEN** an issue previously labeled `factory:needs-info` is retriaged as `ready`
- **THEN** `factory:ready` is applied and `factory:needs-info` is removed

### Requirement: Priority label never overrides a human

When the graded priority is not `none`, a `priority:<level>` label SHALL be
added only if the issue carries no existing `priority:` label; a graded `none`
MUST add nothing, and an existing priority label MUST be left untouched.

#### Scenario: Issue already prioritized by a human

- **WHEN** the issue carries `priority:high` and the grade says `medium`
- **THEN** no priority label is added or changed

### Requirement: One safe report comment per triage

Triage SHALL post exactly one report comment containing the verdict, the
graded facts, the summary, and the numbered questions when present; every `@`
in agent-authored text MUST be neutralized so no one can be notified.

#### Scenario: Questions go to the reporter

- **WHEN** the grade includes open questions
- **THEN** the comment contains a numbered questions section addressed to the
  reporter, with every `@` written as `&#64;`

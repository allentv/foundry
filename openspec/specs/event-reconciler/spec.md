# event-reconciler Specification

## Purpose

Continuously reconciles live GitHub state (PR review comments, review
verdict labels, issue label transitions) against what the journal has
recorded, converting each detected difference into an inbox message and a
dispatched follow-up — the factory's asynchronous watcher, level-based so
that missed events self-heal on the next pass.


## Requirements
### Requirement: Reconciliation is level-based, not edge-triggered

Each reconciliation pass MUST compare current GitHub state against the
journal's recorded state and act on the difference; it MUST NOT depend on
receiving every individual event. A pass that missed events (downtime,
rate-limit, network failure) MUST converge on a later pass without manual
replay.

#### Scenario: Downtime does not lose transitions

- **WHEN** two PR review comments arrive while the reconciler is down
- **THEN** the first pass after restart detects both against recorded state
  and enqueues both, in order

### Requirement: Detection writes ahead of dispatch

On detecting a transition, the reconciler MUST first durably write the
corresponding inbox message, then dispatch the follow-up command. If it
dies between the two, the message remains and the transition is not lost.

#### Scenario: Crash between write and dispatch

- **WHEN** the reconciler terminates after writing the inbox message but
  before the callback runs
- **THEN** the message is still unconsumed and the transition is processed
  exactly once later

### Requirement: The reconciler never mutates GitHub itself

The reconciliation pass MUST NOT comment, label, push, or close anything on
GitHub directly; it MAY only read GitHub state, write inbox messages, and
spawn existing CLI entry points whose fixed code paths perform any
mutation.

#### Scenario: Only fixed code paths act

- **WHEN** a review comment transition is detected on a draft PR
- **THEN** the follow-up runs as a spawned CLI command with its normal
  verdict-label contract, and the reconciler process itself issued no
  GitHub write

### Requirement: One failing repository does not stop the others

When the reconciler runs against multiple configured repositories in one
pass, an error while reconciling one repository (unreachable, malformed
response, per-target refusal) MUST be reported diagnosably and MUST NOT
prevent reconciliation of the remaining configured targets in the same
pass.

#### Scenario: One bad target among several

- **WHEN** repository B's API call fails during a pass over targets A, B, C
- **THEN** the failure is reported naming B, and A and C are still
  reconciled in that same pass

### Requirement: Failures are visible and retried, never silent

A failed or partial pass (missing credential, unreachable API, malformed
response) MUST leave a diagnosable trace (non-zero result or error line in
the run's report) and MUST NOT mark the state as recorded. Passes MUST be
rate-bounded — one pass per scheduled tick, no tight loops.

#### Scenario: Unconfigured token refuses loudly

- **WHEN** the reconciler runs without a GitHub credential
- **THEN** it exits with a clear refusal naming the missing prerequisite,
  records nothing as reconciled, and the next scheduled pass retries

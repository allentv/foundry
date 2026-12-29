# run-watchdog Specification

## Purpose

Watches factory state for liveness failures — a claim with no progress past
a bounded TTL and a verdict label ping-ponging across rounds — and
escalates to a human instead of letting a run spin or loop forever.


## Requirements
### Requirement: Stale claims escalate after a progress TTL

A claimed issue whose journal, worktree, and lease record show no progress
for longer than the configured TTL MUST be escalated: `factory:needs-human`
applied, one escalation entry appended to the journal, and the escalation
reported. The watchdog MUST NOT push branches, modify the worktree, or
delete claim state.

#### Scenario: Abandoned claim is escalated

- **WHEN** a claim has shown no progress past the TTL
- **THEN** the issue carries `factory:needs-human` with a note naming the
  stale claim, and the worktree and lease are left intact for inspection

#### Scenario: Active claim is untouched

- **WHEN** a claim's most recent progress is newer than the TTL
- **THEN** the watchdog takes no action on it

### Requirement: Verdict loops are bounded, then escalated

When the same review verdict (e.g. `factory-request-changes`) repeats
without an intervening state change for more than the configured number of
rounds, the watchdog MUST escalate with the round history attached as
evidence, instead of allowing the loop to continue.

#### Scenario: Repeated request-changes loops

- **WHEN** a PR is re-reviewed as request-changes for the configured
  maximum consecutive rounds with no push between rounds
- **THEN** the issue parks with `factory:needs-human` and one comment
  summarizing each round's verdict and reasons

### Requirement: Escalation is idempotent and fail-closed

Re-running the watchdog over an already-escalated condition MUST NOT
duplicate labels or escalation comments (at most one escalation comment per
episode). Any error in evaluating liveness MUST default to escalating —
uncertainty parks, it never proceeds.

#### Scenario: Watchdog runs twice on the same stale claim

- **WHEN** two watchdog passes both observe the same stale claim
- **THEN** exactly one escalation comment exists afterward

#### Scenario: Evaluation error parks, not proceeds

- **WHEN** the watchdog cannot read the claim's state
- **THEN** it escalates that issue to `factory:needs-human` rather than
  treating it as healthy

### Requirement: Watchdog thresholds are tunable per invocation

The `foundry dispatch watch` command SHALL accept a `-ttl` duration
flag and a `-round-cap` integer flag that override the watchdog's
default progress TTL (2h) and NACK round cap (3) for that invocation,
with no other change to evaluation behavior.

#### Scenario: custom TTL changes what counts as stale

- **WHEN** watch runs with `-ttl 10m` against a claim whose newest
  progress is 30 minutes old
- **THEN** the claim is evaluated as stale under the custom TTL while an
  active claim (progress newer than 10 minutes) stays untouched

#### Scenario: custom round cap moves the park threshold

- **WHEN** watch runs with `-round-cap 5` against a claim with three
  consecutive identical verdict rounds and no push between them
- **THEN** no NACK-loop escalation is produced, and with `-round-cap 2`
  the same state escalates once with its round history

#### Scenario: defaults are unchanged when flags are absent

- **WHEN** watch runs with neither flag
- **THEN** evaluation uses a 2h progress TTL and a 3-round cap, and the
  resulting decisions are identical to the pre-flag behavior

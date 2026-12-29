# Spec Delta

## ADDED Requirements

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

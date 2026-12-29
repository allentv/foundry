# agent-inbox Specification

## Purpose

Gives every issue a durable, per-issue message inbox that outlives agent
sessions: producers write messages before they matter, and each session
drains them idempotently at start, so a terminated agent's unconsumed
messages are exactly the unfinished work its replacement inherits.


## Requirements
### Requirement: Inbox is durable and lives outside the target checkout

Each issue MUST have an inbox under the sibling `<repo>-foundry/` state
directory. Inbox files MUST survive agent process termination and MUST NOT
be written into the target repository's working tree.

#### Scenario: Termination preserves pending messages

- **WHEN** an agent is terminated with unconsumed inbox messages
- **THEN** the messages remain on disk and are visible to the next session
  for the same issue

### Requirement: Messages are written before consumption

A producer (reconciler, watchdog, dispatcher) MUST durably write a message
to the inbox before any step that acts on it. A message MUST carry a stable
event ID identifying its source event (e.g. comment ID, label transition,
escalation episode).

#### Scenario: Callback survives a crash

- **WHEN** the reconciler detects a transition and the dispatching process
  dies before the callback runs
- **THEN** the message is already in the inbox and the next reconciliation
  or session start delivers it rather than losing it

### Requirement: Session start drains the inbox with idempotent effects

Every agent session started for an issue MUST be told its inbox contents at
session start (empty inbox included, stated explicitly). Because producers
may re-deliver, consumption MUST deduplicate by event ID: the same event
processed twice produces the same single effect (one verdict label, one
comment), never duplicate side effects.

#### Scenario: Re-delivered event acts once

- **WHEN** the same PR comment event ID is delivered to two successive
  sessions
- **THEN** the factory acts on it exactly once — labels and comments are
  not duplicated

#### Scenario: Empty inbox is announced

- **WHEN** a session starts with no pending messages
- **THEN** the session start explicitly reports an empty inbox instead of
  staying silent

### Requirement: Unconsumed messages define the unfinished work queue

Consumed messages MUST be marked (moved/marked in place) so that the set of
unconsumed messages after a recovery equals the work authorized but not yet
acted on. Consuming a message MUST NOT modify the journal's recorded
history.

#### Scenario: Replacement agent inherits the queue

- **WHEN** a session is terminated mid-run and a new session starts
- **THEN** draining the inbox yields exactly the messages the dead session
  had not consumed

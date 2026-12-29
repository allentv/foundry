# run-journal Specification

## Purpose

Keeps an append-only, write-ahead journal of every factory run's intents,
actions, and events in the sibling state dir, with checkpoint compaction, so
a terminated run's history and in-flight intent survive the process and a
replacement agent can replay from the last checkpoint.


## Requirements
### Requirement: Journal lives in the sibling state dir, never the target

The journal MUST live under the sibling `<repo>-foundry/` state directory
(one journal per issue, e.g. `journal/<issue>.log`). Journaling MUST NOT
create, modify, or delete any file in the target repository's working tree.

#### Scenario: Target stays byte-identical

- **WHEN** a run journals entries while working an issue
- **THEN** `git status --porcelain` in the target checkout is unaffected by
  journal writes, and every journal path resolves inside the sibling
  state dir

### Requirement: Entries are written before the action they authorize

An entry recording an intent MUST be durably appended before any step acting
on that intent begins. A step whose authorizing entry is absent MUST NOT be
considered part of the run's history.

#### Scenario: Crash between intent and action

- **WHEN** the agent process is terminated after appending an intent entry
  but before acting on it
- **THEN** the journal on disk ends with that intent, and recovery identifies
  it as not-yet-acted-on

### Requirement: Replay reconstructs history in order

Journal entries MUST carry a per-issue monotonically increasing sequence and
append in order, so that replaying entries from the beginning (or from a
checkpoint) reconstructs the run's full observable history. A torn or
partial trailing entry (crash mid-append) MUST be tolerated by replay, which
skips the incomplete tail without discarding prior entries.

#### Scenario: Ordered replay after crash

- **WHEN** the process dies mid-append
- **THEN** replay returns every complete entry in sequence order and
  ignores only the incomplete trailing record

### Requirement: Checkpoints bound recovery replay

The system MUST periodically compact journal history into a checkpoint
(snapshot of consumed state at a sequence number). Recovery MUST read the
last checkpoint plus only the entries after it, and a checkpoint MUST NEVER
absorb entries that are still unconsumed in an agent inbox.

#### Scenario: Restart replays only the tail

- **WHEN** a run recovers from a checkpoint at sequence 40 with entries
  through 47
- **THEN** only sequences 41–47 are replayed to rebuild in-flight context

#### Scenario: Checkpoint cannot swallow pending work

- **WHEN** a checkpoint is written while the inbox holds unconsumed messages
- **THEN** those messages remain unconsumed and are still delivered at the
  next session start

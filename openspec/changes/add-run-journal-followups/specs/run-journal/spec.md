# Spec Delta

## ADDED Requirements

### Requirement: Retention pruning of aged sibling state

The system SHALL provide `foundry dispatch prune`, a registry-driven
maintenance pass over every target's sibling state dir that removes
state older than a configurable retention window (`-keep`, default 30
days) and prints a per-target summary of what it removed.

#### Scenario: aged state removed, in-flight state kept

- **WHEN** a target's state dir contains consumed inbox messages, quarantine
  records, detached-spawn logs, and evaluation artifacts older than the
  retention window, plus files newer than it
- **THEN** the aged files are removed, the newer files survive, and a
  `FOUNDRY:` summary line reports the removal counts

#### Scenario: prune never touches live work

- **WHEN** prune runs against a state dir holding an unconsumed inbox
  message, a lease, a worktree, or journal entries at or above the last
  checkpoint watermark — regardless of their age
- **THEN** none of those are removed, and the target checkout remains
  byte-identical

#### Scenario: journal compaction only drops checkpoint-covered history

- **WHEN** prune compacts a journal log whose checkpoint watermark
  covers entries older than the retention window
- **THEN** the covered old entries are dropped while every entry after
  the watermark and the checkpoint file itself are preserved, and a
  subsequent replay returns exactly the surviving entries

#### Scenario: partial failure is loud

- **WHEN** one target's removal fails (permissions, missing dir)
- **THEN** the failure is reported as a `FOUNDRY:` line naming the
  target and path, the other targets are still pruned, and the run exits
  non-zero

#### Scenario: no registry refuses before any deletion

- **WHEN** prune runs with no registered targets
- **THEN** it refuses with exit 2 naming the registry and deletes
  nothing

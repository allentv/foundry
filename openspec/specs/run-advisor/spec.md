# run-advisor Specification

## Purpose

Scores and narrates how a completed factory run went — verdict rounds,
rework, gate failures, timing, and cost footprint — reading the journal
from outside the control loop, so the run is evaluated without the
evaluation ever influencing the run.


## Requirements
### Requirement: The advisor is strictly out of the control loop

The advisor MUST be read-only with respect to all factory state: it MUST
NOT write labels, comments, inbox messages, journal entries, or dispatch
commands, and its output MUST NOT be consulted by triage, implement,
review, gate, or handoff decisions. Its only writes are its own evaluation
artifact.

#### Scenario: Evaluation cannot change a verdict

- **WHEN** an advisor scores a run low
- **THEN** no label, dispatch, or workflow behavior changes as a result

### Requirement: Evaluation is derived from the journal and run evidence

An evaluation MUST be produced only from recorded evidence — the run's
journal (from the last checkpoint plus tail), verdict labels, gate results,
and PR/issue state — and MUST NOT re-run or contact the evaluated run's
model sessions.

#### Scenario: Offline evaluation

- **WHEN** the advisor evaluates a completed run with no network access to
  the model provider
- **THEN** it still produces a complete evaluation from on-disk evidence

### Requirement: Evaluation states its rubric, score, and findings

The evaluation artifact MUST state the rubric it scored against, an
overall score, and concrete findings keyed to evidence (entry sequences,
verdict rounds, gate exit codes), including at least: number of verdict
rounds, rework observed, gate failures, wall-clock time, and reported cost
footprint when available.

#### Scenario: Evidence-keyed finding

- **WHEN** a run required three review rounds
- **THEN** the evaluation states the round count and cites the journal
  sequences or verdict labels backing it

### Requirement: Evaluation artifacts are durable and per-run

Each evaluation MUST be written under the sibling `<repo>-foundry/` state
directory, identified by issue and run, MUST survive across sessions, and
MUST NOT be written into the target repository.

#### Scenario: Evaluations accumulate for comparison

- **WHEN** the same issue is run twice
- **THEN** two distinct evaluation artifacts exist, each labeled with its
  run's identity, and neither overwrites the other

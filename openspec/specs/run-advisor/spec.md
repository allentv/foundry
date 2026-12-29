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

# execution-graph Specification

## Purpose

Gives the maintainer a Step-Functions-style view of the factory flow: the declared stages and transitions rendered as a graph, live board state overlaid on it, and a bounded history of the events that actually executed for a task — so executed, skipped, and stuck work is visible without reconstructing it from columns.

## Requirements

### Requirement: Declared flow renders as a stage graph

The task drawer SHALL render the factory flow as a directed graph whose
nodes are the six board stages (Inbox, Ready, In progress, In review,
Done, Parked) and whose edges are the transitions the board already
derives (intake → ready → claimed → open review PR → merged, plus
park/unpark), using factory vocabulary only.

#### Scenario: The graph is the flow the board already implements

- **WHEN** the task drawer opens
- **THEN** the graph shows the six stages connected by those transition
  edges, every node and edge labeled in factory vocabulary

#### Scenario: Engine vocabulary cannot leak through the graph

- **WHEN** the graph markup and its accessible text are inspected
- **THEN** they contain no engine product name, run identifier, engine
  step name, or log file path

### Requirement: Live children overlay their current stage

Each bound child SHALL appear as a token on the node of its current
column, a task SHALL appear on its weakest-child column per the board's
existing rule, and Parked tokens SHALL carry the child's park reason.
The overlay SHALL derive from the board payload the page already has,
with no additional request.

#### Scenario: Tokens land where the drawer's rows say

- **WHEN** a task has one child in Ready and one in In review
- **THEN** the graph shows one token on Ready and one on In review,
  matching the drawer's child rows

#### Scenario: A parked child explains itself on the graph

- **WHEN** a child sits Parked with recorded park reasons
- **THEN** its token sits on the Parked node and shows the park-reason
  line

#### Scenario: Unknown columns do not fall off the graph

- **WHEN** the payload carries a column name the client does not know
- **THEN** those tokens render on an "Unclassified" node with a count
  instead of disappearing

### Requirement: Board shows a flow overview strip

The Board screen SHALL show one compact strip counting bound children
per stage across the visible work. It SHALL refresh with the same
rate-bounded poll as the board and derive from the same payload, with
no second read request.

#### Scenario: Piling up is visible from the board tier

- **WHEN** four children sit In review and one sits Ready
- **THEN** the strip shows the per-stage counts so the review backlog is
  visible without opening any drawer

#### Scenario: The strip adds no request

- **WHEN** the board screen polls for data
- **THEN** the overview strip renders from that same response with no
  extra fetch

### Requirement: A read-only event-history endpoint per task

The server SHALL expose one GET endpoint that returns the recorded
journal events for a task's bound children — timestamped, ordered, and
projected into factory vocabulary (label, comment, verdict, dispatched
action). It SHALL be read-only, bounded by journal retention, and
answer `404` for a task outside the configured targets.

#### Scenario: History is projected, not dumped

- **WHEN** the endpoint returns events for a configured task
- **THEN** each entry carries a factory-vocabulary kind and a timestamp
  only — no raw command arguments, no log paths, no engine names

#### Scenario: Unknown task is refused

- **WHEN** the endpoint is requested for a repo outside the configured
  targets
- **THEN** the response is `404` and no state is read for that repo

#### Scenario: The endpoint mutates nothing

- **WHEN** the endpoint is called
- **THEN** no journal, inbox, GitHub, or filesystem state is written —
  the handler performs reads only

### Requirement: Executed steps are distinguished from current position

The task's view SHALL present the executed-event timeline beneath the
graph and MUST NOT infer execution from a child's current column. When
no recorded history exists (never journaled, or pruned by retention),
the view SHALL say so plainly instead of rendering an empty timeline
that implies nothing happened.

#### Scenario: Pruned history admits itself

- **WHEN** a task's recorded history is empty
- **THEN** the view shows a "no recorded history" state rather than a
  timeline implying a clean run

#### Scenario: Current column is not execution

- **WHEN** a child sits In review whose recorded events cover only
  intake and implement
- **THEN** the timeline lists only those recorded events while the
  child's token sits on In review — no event is synthesized for review

### Requirement: The graph is read-only and accessible as text

The graph and the overview strip SHALL carry no action controls —
mutations stay on the existing drawer child rows behind the confirm
contract. The graph SHALL expose a text equivalent (the ordered stages
with their counts and tokens) to assistive technology, and stage status
SHALL come from tokens plus non-color cues, never color alone.

#### Scenario: No new mutation surface

- **WHEN** the graph and the overview strip are inspected
- **THEN** no control that sends a request exists on either of them

#### Scenario: Screen readers get the flow as text

- **WHEN** a screen reader traverses the graph region
- **THEN** it encounters the ordered stages with their counts and child
  tokens as text, not just an unlabeled graphic

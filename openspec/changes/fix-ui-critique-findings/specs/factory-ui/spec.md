# Spec Delta

## Purpose

Defines the presentation contracts the impeccable critique series
(2026-12-26, `docs/ui/critique-findings.md`) holds the dashboard to:
honest state visibility, product-language outcomes, focus and keyboard
integrity, token-driven color/type, and the per-screen decided fixes.

## ADDED Requirements

### Requirement: Action outcomes speak product language

Every action toast SHALL name the verb, the target, and where the
outcome lands, in the product's own vocabulary. Raw CLI commands, run
ids, and filesystem log paths SHALL NOT appear as primary toast text;
they SHALL be reachable only through a disclosure or link. Success
toasts SHALL be dismissible (explicit close or bounded auto-dismiss)
while keeping `role="alert"` semantics.

#### Scenario: One verb across button, confirm, and toast

- **WHEN** an action is triggered, confirmed, and accepted
- **THEN** the button, the confirm prompt, and the success toast all
  use the same verb, and the toast names the target and destination
  (e.g. "Implement started for acme/api#42 — watch it on the board")

#### Scenario: Commands stay behind a link

- **WHEN** a `202` payload carries `command` and `log` fields
- **THEN** the rendered toast shows the plain message first, with the
  command/log reachable only via a small link or disclosure

### Requirement: Live regions announce transitions, not clocks

Screen-reader announcements SHALL fire only on meaningful transitions
(initial load, action outcome, poll failure, recovery). Continuously
refreshing timestamps (the board's `Updated …` clock) SHALL be rendered
with `aria-live="off"` and SHALL NOT sit inside a live region.

#### Scenario: Poll ticks are silent

- **WHEN** the ≥5 s poll updates the visible timestamp
- **THEN** no screen-reader announcement occurs

#### Scenario: Failure and recovery are announced once

- **WHEN** a poll fails and, later, the next poll succeeds
- **THEN** each transition is announced exactly once via a
  `role="status"` node carrying the transition text

### Requirement: Working state survives navigation

In-progress user input and read-only results SHALL survive screen
switches: the New task draft persists across tab switches; the last
report and the last system check results are cached with their run
timestamp and re-rendered on return. Read-only screens (Report,
System) SHALL run automatically on mount and on target change instead
of showing a dead first visit.

#### Scenario: Draft survives a tab switch

- **WHEN** the user types prose on New task, switches to Board, and
  returns
- **THEN** every field still holds its text

#### Scenario: Report reappears stamped

- **WHEN** the user returns to Report after a successful run
- **THEN** the cached output renders immediately with its target and
  generation time, and the button reads "Re-run"

### Requirement: Confirmation steps preserve focus and input

Opening a confirm step SHALL move focus to its Confirm control;
cancelling SHALL restore focus to the invoking control. A refused
action SHALL keep the confirm step open with all input intact. Escape
SHALL cancel a confirm step; where the screen supports it, Enter
submits the form and Cmd/Ctrl+Enter confirms.

#### Scenario: Focus lands on Confirm

- **WHEN** a mutating control's confirm step opens
- **THEN** the Confirm button holds focus and the prompt is announced

#### Scenario: Refusal keeps the work

- **WHEN** the server refuses an accepted-looking action (`409`)
- **THEN** the confirm step stays open, the reason is shown, and no
  typed input is lost; Escape then cancels and restores focus

### Requirement: Asynchronous work is visibly in flight

Any control awaiting a response SHALL change its visible label to a
progressive verb ("Starting…", "Creating…", "Simulating plan…",
"Running…"), set `aria-busy` on the waiting region, and disable
duplicate submission. After an accepted (`202`) mutation the screen
SHALL refetch promptly rather than showing the pre-action state until
the next scheduled poll.

#### Scenario: Sending state is named

- **WHEN** a create/start action is in flight
- **THEN** the button label shows the progressive verb and the region
  carries `aria-busy="true"`

### Requirement: Loading, empty, error, and stale states are honest

Absent data SHALL render as a loading state, never as an empty-state
message. A failed refresh SHALL mark previous results stale with their
timestamp instead of presenting them as current. A target change SHALL
not display another target's output. Disabled controls SHALL state
their reason.

#### Scenario: Null is not empty

- **WHEN** the review queue has not loaded yet or its fetch failed
- **THEN** the screen shows loading or the failure — never "The review
  queue is empty."

#### Scenario: Stale results are labeled

- **WHEN** a re-run or refresh fails while previous results are on
  screen
- **THEN** those results are marked "could not refresh" with the
  original run time

### Requirement: Forms validate inline before confirming

Required fields SHALL be marked and validated on the client before any
request is sent; failures SHALL render a plain-language error beneath
the named field, with the confirm step staying open. The server's raw
`malformed body: …` text SHALL NOT be the only feedback.

#### Scenario: Missing exit gate

- **WHEN** the user confirms a new task without the required exit gate
- **THEN** no request is sent and an inline error appears under that
  field naming what is missing

### Requirement: Color and type come from tokens

Screen stylesheets SHALL reference variables defined in `tokens.css`
for every color; hardcoded hex or rgba color values in screen CSS
modules SHALL NOT exist. Body text anywhere SHALL be at least 12 px,
the page font SHALL come from the token stack, and adjacent heading
steps SHALL be perceivable (size or weight contrast, never a ≤1.07:1
size-only step).

#### Scenario: No palette escapes the token sheet

- **WHEN** `webui/src` stylesheets are searched for color literals
- **THEN** only `tokens.css` (and component-scoped tokens defined from
  it) carry them

### Requirement: Keyboard and focus are first-class

Every interactive element SHALL show a visible focus indicator
(outline, not border-color alone) at least as strong as its hover
state; dialogs SHALL open with focus in their primary input (path
field on the folder browser, Confirm on confirm steps); standalone
links used as controls SHALL meet the 24 px target floor; Escape
SHALL dismiss inline confirms.

#### Scenario: Focus is visible across lanes

- **WHEN** a task card is reached via Tab over a white lane
- **THEN** a 2 px accent outline with offset is visible

#### Scenario: Folder dialog lands on the real entry point

- **WHEN** the add-target dialog opens
- **THEN** the path input holds focus with its text selected, not the
  close button

### Requirement: Board state visibility for parked and unknown work

Parked cards SHALL show their park reason and a "needs you" marker;
every task card SHALL show its age as relative time; tasks in
columns the client does not know SHALL render in a trailing
"Unclassified" lane with a count instead of being dropped; empty
workflow lanes SHALL collapse to compact strips that say what belongs
there.

#### Scenario: A parked card explains itself

- **WHEN** a task sits in Parked
- **THEN** the card shows the park reason line, an "Action needed"
  pill, and "parked 2d"-style age

#### Scenario: Version skew cannot hide work

- **WHEN** the payload contains a column name the client does not
  recognize
- **THEN** those tasks appear in an "Unclassified" lane with a count

### Requirement: Distinct actions and states are named distinctly

Navigation destinations, lane states, and adjacent controls SHALL not
share near-identical names: the GitHub link control and the local run
control on Review SHALL carry different verbs ("Open pull request" vs
"Run review"); the same abandon action SHALL use one verb everywhere;
Preview (read) and mutate controls SHALL be visually distinguished
(primary vs secondary).

#### Scenario: Two Review controls, two meanings

- **WHEN** the Review screen renders
- **THEN** the link reads "Open pull request" and the button reads
  "Run review", and their weights differ

### Requirement: Folder picker recovery and re-visits

After a failed directory load, the Up control and the error message
SHALL derive from the path the user asked for, not the last successful
listing. The picker SHALL offer recents of configured/selected
checkouts, incremental type-ahead over the visible entries, and
breadcrumb navigation; folder rows and checkout rows SHALL be visually
distinguishable and both be enterable/selectable without ambiguity.

#### Scenario: Failed load still recovers upward

- **WHEN** loading `/a/b/c` fails
- **THEN** Up targets `/a/b` and the error names `/a/b/c`

#### Scenario: A selected checkout can be entered

- **WHEN** a checkout row is selected
- **THEN** it still offers an Open affordance and distinct badge, and
  folders show a chevron

### Requirement: Run and Review screens hold in-flight state

A started run SHALL show a per-row in-flight chip (status + start
time + elapsed) persisting until review, with a confirm-gated Stop
control; task and child rows SHALL be keyed and labelled distinctly
so they never collide or read as duplicates. A triggered review SHALL
hold its row in a "started" state until the next poll carries the
outcome, with the verb disabled meanwhile.

#### Scenario: The Run screen shows the run it started

- **WHEN** a run is confirmed and started
- **THEN** its row shows "Running · started HH:MM" with a Stop control
  and a progress link until the outcome lands

#### Scenario: Task and child rows are distinguishable

- **WHEN** a task with children renders in the Run list
- **THEN** each row carries a "Task" or "Child · owner/repo#N" label
  and a stable per-row key; the preview plan is scoped to the row that
  opened it

### Requirement: Reports are stamped, structured, and attributable

Report output SHALL be keyed and stamped by target and generation
time; switching targets SHALL never show the previous target's report.
The three report sections SHALL render as structured rows with badges,
with the raw CLI dump behind a disclosure; network or run failures
SHALL be stated in plain language.

#### Scenario: Target switch never misattributes

- **WHEN** the target select changes after a completed run
- **THEN** the old output clears (or the new target's cached output
  renders) and the header names the target actually reported on

#### Scenario: Structured first, raw behind disclosure

- **WHEN** a report renders
- **THEN** queue/backlog/worktree sections appear as labeled rows with
  badges, and the raw dump is available under a "Raw output"
  disclosure

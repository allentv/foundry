# factory-ui Specification

## Purpose

Gives the maintainer a UI-first way to run the factory: bare invocation
opens the board, and every operation the CLI can perform is reachable
from its own screen, with each screen action flowing through the
board's action-verb allowlist and the CLI's gates exactly as a typed
command would.

## Requirements

### Requirement: UI mode as the default entry point

Bare `allentv-foundry` SHALL be UI mode: it serves the embedded
dashboard from the recorded target registry and prints the URL, so a
user who wants the factory starts it with one remembered command. The
CLI verbs remain fully available for scripting and terminal workflows;
UI mode SHALL NOT remove or bypass any CLI behavior.

#### Scenario: One command to the factory

- **WHEN** the target registry is populated and the user runs bare
  `allentv-foundry`
- **THEN** the board opens at `http://127.0.0.1:7417` with no further
  arguments required

#### Scenario: Screens know the configured targets

- **WHEN** the UI renders the New task and Report screens
- **THEN** the target choices come from an additive `targets` key
  (sorted slugs) on the existing `GET /api/board` payload — no second
  read endpoint serves target choices or board data; the onboarding
  picker's directory listing is a filesystem navigation read and never
  a source of target choices

#### Scenario: Interactive start opens the browser

- **WHEN** UI mode (bare invocation or `dashboard <repo>…`) binds the
  port while stdout is a terminal
- **THEN** it also opens the system browser at the printed URL; a
  failed or absent opener is non-fatal — the URL stays printed and the
  server keeps serving

#### Scenario: Non-interactive start only prints

- **WHEN** the server starts with stdout redirected (tests, sandbox,
  CI, `| tee`)
- **THEN** no browser process is attempted and output is byte-identical
  to today

#### Scenario: CLI stays first-class

- **WHEN** UI mode is running and the user runs `allentv-foundry
  report /src/api` in a terminal
- **THEN** the command behaves exactly as it does today

### Requirement: One screen per allowlisted verb

Every verb in the board's action-allowlist table SHALL have a screen
affordance in the UI that can trigger it; every screen affordance SHALL
map to exactly one allowlisted verb and its CLI entry point. The first
release covers: New task (`issue`, plus `add-target` and
`remove-target` through the target picker), task run (`triage`,
`implement` via `--dry` preview), review queue (`review`), report
(`report`), and system health (`doctor`, `upgrade`). Screens SHALL NOT invent mutations
outside the allowlist — a screen the verb table does not cover does not
ship.

#### Scenario: Every verb is reachable

- **WHEN** the allowlist table names verbs V1…Vn and the UI is loaded
- **THEN** each verb has a control that POSTs
  `/api/board/actions/<verb>` and no screen offers a mutation with no
  table row

#### Scenario: Run flow previews before it acts

- **WHEN** the user activates run on a task
- **THEN** the UI first requests `implement --dry` and shows the
  simulated plan; only a second, explicit confirm sends the `implement`
  action

### Requirement: Uniform confirm-refusal-poll interaction contract

Every screen control that triggers a mutating verb SHALL require an
inline confirmation step before any request is sent; cancelling MUST
send nothing. Deterministic refusals SHALL render as a toast carrying
the reason, with no state changed; accepted actions SHALL surface their
outcome through the existing rate-bounded poll (≥5 s) with no push
channel. This contract is identical across screens — a user who has
used the drawer's requeue knows every other screen already.

#### Scenario: Confirmation gates every verb

- **WHEN** the user activates a mutating control on any screen and
  cancels the confirmation
- **THEN** no HTTP request is sent

#### Scenario: Refusal is a toast, everywhere

- **WHEN** any action endpoint answers `409`
- **THEN** the originating screen shows a toast with the refusal reason
  and no state has changed

#### Scenario: Read-only verbs render immediately

- **WHEN** a screen triggers a sync verb (`report`, `doctor`, dry-run)
- **THEN** the screen renders the returned output directly, with no
  polling step

### Requirement: Screens present factory vocabulary only

Screens SHALL render only factory vocabulary — tasks, children,
columns, labels, gates, PRs — with no engine names, run identifiers,
step names, or log paths, matching the board's engine-invisible
presentation. Action logs surfaced in the UI SHALL appear only as the
opaque log-location string the `202` payload already carries.

#### Scenario: No engine identifiers leak

- **WHEN** any screen's rendered HTML and its API responses are
  inspected
- **THEN** they contain no engine product name, run id, step name, or
  log file path beyond the opaque `202` log-location string

### Requirement: Onboarding a target from the New task screen

The New task screen's target picker SHALL offer an "Add target…"
affordance opening a folder browser backed by the directory-listing
endpoint, and a remove affordance per configured target. The
auto-populated `owner/repo` slug and its validation state SHALL be
shown before any mutating request, and both mutations SHALL follow
the uniform confirm-refusal-poll contract.

#### Scenario: Slug is populated before any request

- **WHEN** the user picks a checkout whose origin is
  `git@github.com:acme/api.git` in the folder browser
- **THEN** the screen shows `acme/api` and its validation state before
  any `add-target` request is sent

#### Scenario: Cancel sends nothing

- **WHEN** the user opens the confirm step for add or remove and
  cancels
- **THEN** no HTTP request is sent and the picker is unchanged

#### Scenario: Refusal is a toast

- **WHEN** `add-target` answers `409` (already configured, or not a
  usable checkout)
- **THEN** the screen shows a toast carrying the reason and no target
  is added or removed

#### Scenario: Outcome surfaces through the poll

- **WHEN** `add-target` answers `200`
- **THEN** the picker's target choices gain the new slug on the next
  rate-bounded board poll, with no push channel

#### Scenario: Browsed names render as text

- **WHEN** the folder browser lists an entry whose name contains
  markup
- **THEN** it renders as that literal name, executing nothing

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

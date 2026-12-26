# Spec Delta

## Purpose

Gives the maintainer a UI-first way to run the factory: bare invocation
opens the board, and every operation the CLI can perform is reachable
from its own screen, with each screen action flowing through the
board's action-verb allowlist and the CLI's gates exactly as a typed
command would.

## ADDED Requirements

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
  read endpoint exists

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
release covers: New task (`issue`), task run (`triage`, `implement` via
`--dry` preview), review queue (`review`), report (`report`), and
system health (`doctor`, `upgrade`). Screens SHALL NOT invent mutations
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

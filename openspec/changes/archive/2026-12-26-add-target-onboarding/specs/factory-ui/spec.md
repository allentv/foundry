# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
(`report`), and system health (`doctor`, `upgrade`). Screens SHALL NOT
invent mutations outside the allowlist — a screen the verb table does
not cover does not ship.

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

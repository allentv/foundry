# Spec Delta

## Purpose

Defines how the factory board's frontend is built and delivered now that the
UI moves from a hand-written single file to a compiled React/TypeScript
bundle: the binary must remain self-contained, the shipped page must always
match the source in the repo, and the board's trust and cadence rules keep
holding under the new stack.

## ADDED Requirements

### Requirement: Self-contained embedded frontend

The dashboard SHALL serve a complete UI from inside the `allentv-foundry`
binary: the page and all its assets come from embedded files, the browser
fetches nothing from external origins (no CDN, font, script, or style
hosts), and running the dashboard requires no frontend toolchain on the
machine.

#### Scenario: Fresh install without a toolchain

- **WHEN** a user runs `allentv-foundry dashboard <repo>` from a released
  binary on a machine with no node, pnpm, or network asset hosts reachable
- **THEN** the board page loads fully and renders columns, cards, and the
  task drawer from `GET /api/board` alone

#### Scenario: No external asset requests

- **WHEN** the served page and its asset references are inspected
- **THEN** every referenced resource resolves to the same origin
  (`127.0.0.1`) — no external URLs anywhere in the bundle

### Requirement: Shipped page matches repository source

The build output embedded in the binary SHALL be verifiable against the
frontend source committed in the same repository: a freshness check fails
when `webui/src` (or frontend configuration) changed without regenerating
the committed build output, and passes when they match.

#### Scenario: Stale build output is caught

- **WHEN** a developer edits the frontend source, does not rebuild, and the
  freshness check runs (CI or release verification)
- **THEN** the check fails, naming the stale build output

#### Scenario: Fresh build output passes

- **WHEN** the committed build output was regenerated from the current
  source and the freshness check runs
- **THEN** the check passes

### Requirement: Safe rendering of untrusted issue text

Board and drawer content originates from GitHub issue titles, bodies, and
comments — untrusted input. The client SHALL render that text as text:
markup in the content must never execute as script or inject elements,
styles, or event handlers into the page.

#### Scenario: Markup in an issue title stays inert

- **WHEN** a task title contains `<script>` markup or an `onerror=`-style
  attribute payload
- **THEN** the card displays the literal characters and no script runs, no
  element is added, and the payload appears escaped in the DOM

### Requirement: Client refresh stays rate-bounded

The board page SHALL poll `GET /api/board` no more often than once every
five seconds, preserving the current cadence under the new stack.

#### Scenario: Poll interval

- **WHEN** the page's refresh behavior is inspected
- **THEN** the automatic refetch interval is ≥ 5000 ms

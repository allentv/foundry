# Spec Delta

## Purpose

Per-issue context assembly for factory tasks: a depth-selectable context
pack (current issue, related GitHub work, local run history, optional
external JIRA/Confluence sources) plus an optional read-only synthesis
agent that verifies recorded assumptions against the current checkout and
emits a context brief for the task's agent session.

## ADDED Requirements

### Requirement: Context pack assembly on demand

The `foundry dispatch context` verb SHALL emit, on stdout, a markdown
context pack for one issue assembled from: the current issue (title, body,
labels, state), related GitHub work, local run history from the sibling
state dir, and any configured external sources. Every assembly SHALL end
with exactly one `FOUNDRY: context issue=… depth=… sections=… related=…
bytes=…` line reporting the cost footprint.

#### Scenario: Pack for an issue with related work

- **WHEN** `dispatch context -depth pack` runs for an issue linked to a
  closed PR and a label-matched prior issue, with journal checkpoints and
  evaluations present for those issues
- **THEN** the pack contains one section per source, includes each related
  item with its number, state, and labels, and includes the checkpoint
  summary plus the prior evaluation artifacts for the related issues
- **AND** the `FOUNDRY: context` line names `depth=pack` and counts the
  sections, related items, and bytes actually emitted

#### Scenario: Nothing to surface

- **WHEN** the issue has no linked or label-matched related work and no
  journal or evaluation history
- **THEN** those sections are still present, explicitly stating there is
  nothing to surface (never silently omitted)
- **AND** the command exits 0

#### Scenario: Missing GitHub credential

- **WHEN** `dispatch context -depth pack` runs without a usable GitHub
  credential
- **THEN** the command refuses with exit 2 and a `FOUNDRY:` line naming
  the missing prerequisite, and nothing else runs — no partial pack, no
  content query, no external fetch (the mandated `gh api user` preflight
  itself is the only GitHub call)

### Requirement: Depth modes preserve existing behavior

The verb SHALL support `-depth shallow|pack`, defaulting to `shallow`,
where `shallow` SHALL emit byte-for-byte the issue JSON existing fetch
steps consume today. Workflows SHALL add context depth `deep` (= pack
followed by the synthesis agent before the task session starts; the
synthesis runs as a workflow step, never inside the verb). Any unknown
depth value SHALL fail fast as a usage error (exit 2).

#### Scenario: Default invocation is the current behavior

- **WHEN** `dispatch context` runs with no `-depth` flag for an issue
- **THEN** the output is the same issue JSON that `gh issue view
  --json title,body,labels` produces today

#### Scenario: Invalid depth refused

- **WHEN** `-depth full` is passed
- **THEN** the command exits 2 with a usage error naming the valid values
  and runs nothing

### Requirement: External sources are configured outside targets and fail soft

External source endpoints (JIRA, Confluence) SHALL be configured per
target in `~/.config/foundry/` (never inside a target checkout, never in
the sibling state dir), fetched only with stdlib HTTP, and treated as
advisory: a *configured* source that is unreachable, unauthorized, or
malformed SHALL be omitted from the pack with a `FOUNDRY:` line naming
the source and reason, while the command still exits 0 with the remaining
sections intact.

#### Scenario: No external configuration

- **WHEN** `dispatch context -depth pack` runs with no per-target context
  config present
- **THEN** the pack contains the GitHub and local-history sections only,
  no external fetch is attempted, no warning line is emitted
  (unconfigured is the normal state), and the command exits 0

#### Scenario: Configured source unreachable

- **WHEN** a JIRA endpoint is configured but returns a connection error
- **THEN** a `FOUNDRY:` line names the source and failure, the JIRA
  section is omitted (or states it could not be fetched), and the pack is
  still emitted with exit 0

### Requirement: Source reads use the operator's principal only

Every fetch SHALL run as the operator's own principal: GitHub via the
authenticated `gh` login the other dispatch verbs use (preflight via
`gh api user`), JIRA/Confluence via the operator's credential
*referenced* from the per-target config — reference only, never a value.
The verb SHALL NOT provision, store, retry, or fall back to any other
principal: an authorization refusal (403/404) omits the section with a
`FOUNDRY:` line naming source and status, exits 0, and is never
re-attempted.

#### Scenario: Content visible only to the operator

- **WHEN** a JIRA issue exists that the operator's account may not read
- **THEN** the fetch under the operator's credential is refused by JIRA,
  the section is omitted with a `FOUNDRY:` line naming the source and
  authorization status, and no retry with any other identity occurs
- **AND** the command still exits 0 with the remaining sections

#### Scenario: Pack is permission-filtered input to agents

- **WHEN** any depth mode delivers context to an agent session
- **THEN** the delivered content is exactly what the operator's own
  identity could read at fetch time (GitHub via the operator's `gh`
  login, external sources via the operator's credential), and the agent
  itself still holds no GitHub credential of its own

### Requirement: Credential material never appears in output

The verb SHALL NOT emit credential values anywhere: not in the pack, not
in `FOUNDRY:` lines, not in stderr, and not in any artifact it writes.

#### Scenario: No credential material leaks

- **WHEN** the verb runs with an operator credential available in the
  environment
- **THEN** neither the pack, the `FOUNDRY: context` line, nor any other
  output of the verb contains the token or its value

### Requirement: Related-work and history coverage is bounded

Related GitHub work SHALL include linked/closing references and timeline
cross-references for the issue plus label-matched closed issues and merged
PRs, each capped at a fixed default limit so pack size stays budgetable;
local history SHALL include the journal checkpoint summary and tail counts
for the current issue and the full evaluation artifacts for related
issues. Section order SHALL be stable across runs for the same inputs.

#### Scenario: Over-limit related matches

- **WHEN** more label-matched closed issues exist than the cap
- **THEN** the pack includes the capped number, most recent first, and
  states how many were omitted

#### Scenario: Stable output

- **WHEN** the verb runs twice against unchanged GitHub, journal, and
  config state
- **THEN** both packs contain the same sections in the same order with
  the same counts

### Requirement: The synthesis agent runs read-only

When the task runs at context depth `deep`, the workflow SHALL run a
synthesis agent step before the task session: pack on stdin, GitHub
credentials stripped from its environment, target checkout as working
directory, no authority to mutate anything beyond producing its brief.
The brief SHALL verify the pack's recorded assumptions against the
current checkout and feeds the task session.

#### Scenario: Agent verifies a recorded assumption

- **WHEN** the pack's history states a prior run assumed "gates are
  configured only via gates.conf" and the checkout shows a second
  configuration path
- **THEN** the brief records the assumption, the contradicting evidence
  with file references, and its verification verdict

#### Scenario: No credential available to the agent

- **WHEN** the synthesis agent attempts a GitHub read during synthesis
- **THEN** the call fails because `GH_TOKEN`/`GITHUB_TOKEN` are unset in
  its environment, and the agent works from the pack and checkout only

### Requirement: The synthesis agent never gates the task

The synthesis agent SHALL be advisory: on failure, timeout, or an
unusable brief, the task SHALL proceed with the pack content as its
context input, announced by a `FOUNDRY:` line — never an exit, never a
park.

#### Scenario: Synthesis failure falls back

- **WHEN** the synthesis step exits non-zero at context depth `deep`
- **THEN** the task's agent session starts with the pack content as its
  context input, a `FOUNDRY:` line announces the fallback, and the task
  proceeds (no exit, no park)

#### Scenario: Unusable brief falls back

- **WHEN** the synthesis step succeeds but emits output that is not a
  usable brief
- **THEN** the task proceeds with the pack content, announced by a
  `FOUNDRY:` line
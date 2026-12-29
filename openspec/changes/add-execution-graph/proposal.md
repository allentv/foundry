# Proposal

## Why

The dashboard shows *where* every child sits (columns, park reasons) but never *how work flows* or *what actually executed* — the same gap Warp's Factory Blueprints announcement calls "difficult to understand how different stages of factory work interplay". A maintainer watching a task move Triage → Implement → Gate → Review today must reconstruct the flow from board columns and GitHub history in their head; a Step-Functions-style graph makes executed, skipped, and stuck steps visible at a glance.

## What Changes

- **Stage graph in the task drawer**: the factory flow (allowlist verbs and gates as nodes, transitions as edges) rendered as a static SVG diagram, with each bound child shown as a token on its current stage and park reasons attached — all data the board payload already carries.
- **Flow overview strip on the Board screen**: per-stage counts of children across the visible work, showing where work is piling up and where a stage is starved (Warp's "which tasks are at which stage" view), derived from the same payload with no new request.
- **Executed-event history per task**: a bounded, read-only timeline strip under the graph listing the journal events that actually fired for the task's children (labels, comments, verdicts, dispatched actions), so the graph can distinguish "executed" from "not reached". Served by one new read-only board endpoint that projects journal entries into factory vocabulary; journal retention means the strip is honest about "no recorded history" rather than inventing stages.
- **Docs figure**: the same flow as a mermaid diagram in README/ARCHITECTURE (one-time, documentation-only).
- No new Go dependencies, no new mutation paths, no target-repo writes; webui changes follow the token/freshness rules (`pnpm build`, commit `webui/dist/`).

## Capabilities

### New Capabilities
- `execution-graph`: the factory flow graph and its live execution overlay — how the declared flow is rendered, how board state (columns, park reasons, progress) maps onto it, how per-task executed-event history is served and presented, and the honest-state behavior when history is missing or pruned.

### Modified Capabilities

_(none — the graph complies with existing `factory-board` and `factory-ui` requirements: read-only guarantee, engine-invisible vocabulary, board-tier minimalism, token styling, ≥5 s poll; none of those requirement texts change)_

## Impact

- **Frontend** (`webui/src`): new graph component (hand-rolled SVG, colors from `tokens.css`), drawer integration, board overview strip, tests (`pnpm test`, `pnpm test:browser`); regenerate and commit `webui/dist/` (go:embed freshness check in CI).
- **Backend** (`internal/board`): one new read-only `GET` route projecting journal history for a task's children; registered alongside the existing reads, no allowlist row (it mutates nothing).
- **State read** (`internal/journal`): read-only reuse of existing entry reading/repair; retention pruning already owns the 720 h bound — no journal format change.
- **Docs**: README/ARCHITECTURE mermaid figure.
- **Constraints honored**: stdlib only, command packages stay disjoint (`internal/board` imports `internal/journal`, never the reverse), no direct `os/exec`, no writes into a target checkout, factory vocabulary only in everything rendered.

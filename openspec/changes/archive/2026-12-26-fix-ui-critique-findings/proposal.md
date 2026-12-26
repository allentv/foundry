# Proposal

## Why

The impeccable critique series of 2026-12-26 scored all eight dashboard
screens 21–31/40 and recorded 128 findings (1 P0, 38 P1, 46 P2, 43 P3) in
`docs/ui/critique-findings.md`, each with a fix and a per-finding decision
recorded on the same day. Every finding is still `open`; the fix wave is
queued but nothing has landed. The P0 alone (`F112`) means a failing
`doctor` check discards its diagnosis in production.

## What Changes

- **Cross-screen roots fixed once, closing many findings**: engine-leaking
  `202 started — <command>` toasts become plain product-language messages
  (F22, F44, F73); the header clock stops re-announcing every 5 s poll to
  screen readers (F3, F111); hardcoded hex palettes move into
  `tokens.css` (F17, F35, F51, F65, F108); screen state survives tab
  switches (F43, F103, F117); confirm steps stop destroying focus
  (F42, F87, F28).
- **P0 sync exit-code contract (F112)**: a sync verb (`doctor`,
  `report`) that exits non-zero with non-empty stdout answers `200` with
  that output instead of `500`; `500` is reserved for "couldn't run".
  The System and Report screens render the diagnosis. This touches Go
  (`internal/board`, `internal/cli`).
- **All remaining findings per screen** (Board F1–F19, drawer F20–F36,
  New task F37–F55, Add-target dialog F56–F69, Run F70–F81,
  Review F82–F99, Report F100–F111, System F112–F128), each per the fix
  and decision already recorded inline in `docs/ui/critique-findings.md`.
- **Strengths explicitly preserved**: engine-invisible vocabulary,
  confirm-refusal-poll contract, rate-bounded ≥5 s poll, poll-failure
  copy, card→drawer progressive disclosure.
- `webui/dist/` rebuilt and committed with the source change (go:embed
  freshness check).

No breaking CLI or HTTP changes other than the P0 `500 → 200` sync-verb
correction, which replaces an error that discarded output with the
contract already written in the in-flight specs ("sync rows … respond
200 with the command and captured output").

## Capabilities

### New Capabilities

- `factory-ui` — the dashboard's presentation behavior. (In-flight
  changes `add-ui-mode` and `add-target-onboarding` already introduce
  this capability against the main specs; this change adds the
  critique-fix requirements to the same path.)

### Modified Capabilities

- `factory-board` — sync action rows: non-zero exit with output is a
  `200` carrying that output, not a `500`.

## Impact

- Code: `webui/src/` (App shell, `action.ts`, `tokens.css`, all eight
  screen components and their CSS modules, `Toast.tsx`),
  `internal/board/actions.go` (sync exit-code handling), tests
  (`Board.test.tsx`, `TargetPicker.test.tsx`, `FolderBrowser.test.tsx`,
  board Go tests, `sandbox/expected/`).
- Contracts: `FOUNDRY:` messages and gate exit codes unchanged; the
  sync-verb HTTP mapping is the only server behavior change.
- Process: findings in `docs/ui/critique-findings.md` flip to `fixed`
  with a fix-phase log entry; `webui/dist/` regenerated.

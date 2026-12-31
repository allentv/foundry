# Proposal

## Why

A factory task starts from a single-issue fetch (`gh issue view
--json title,body,labels` fed to the harness stdin in `dagu/*/fetch`),
so nothing surfaces related prior work, the assumptions recorded in past
evaluations, or external project-management context — JIRA/Confluence are
explicitly out of scope today (docs/board.md, archived `add-factory-board`).
Wrong assumptions survive review precisely because the implementer never sees
"how we solved this last time" or what a previous run assumed. This change
adds a depth-selectable context stage: deterministic assembly of a context
pack (GitHub related work + local run history + optional external sources),
plus an optional read-only synthesis agent that verifies prior assumptions
against the current checkout.

## What Changes

- **`foundry dispatch context` verb** (new Go command in
  `internal/dispatch`, all process execution through `internal/execx`):
  assembles a markdown context pack for one issue on stdout —
  1. the current issue (title, body, labels, state),
  2. related work from GitHub: linked/closing references, timeline
     cross-references, label-matched closed issues and merged PRs,
  3. local run history from the sibling state dir: journal checkpoint
     summary + tail counts, and prior `evaluations/` artifacts for related
     issues,
  4. optional external sections (JIRA issue/page, Confluence page) from a
     per-target config under `~/.config/foundry/`, fetched with stdlib
     `net/http` only (**no new Go dependencies**).
- All sources are read **under the operator's own identity**: GitHub
  through the same authenticated `gh` login every dispatch verb uses,
  JIRA/Confluence through the operator's own referenced credentials — so
  every fetch returns exactly what that user is permitted to see, and no
  alternate principal, service account, or credential fallback exists.
- **Depth modes** — one axis, split by who can run what: the verb accepts
  `-depth shallow` (current behavior — issue JSON only, zero extra cost)
  and `-depth pack` (deterministic pack, no extra model turns), defaulting
  to `shallow` so every existing caller is preserved; the workflow adds
  `deep` on top (= pack **plus** the read-only synthesis agent), because
  only a dagu step can run a model session. An unknown value fails fast
  as a usage error (exit 2).
- **Deep-context synthesis agent**: a `harness.run` step (same pattern as
  the triage grader) that receives the pack on stdin, runs read-only with
  the target checkout as `working_dir` and GitHub credentials stripped
  (`GH_TOKEN=`), verifies recorded assumptions against current code, and
  emits a context brief fed to the task's agent session. It never gates,
  never mutates GitHub, never writes into the target repo; a failure falls
  back to pack-only input with a loud `FOUNDRY:` line instead of blocking
  the task.
- **Workflow wiring**: `dagu/triage.yaml` and `dagu/implement.yaml` fetch
  steps call the verb instead of raw `gh issue view`; implement gains the
  synthesis step at `deep`. The frozen workflow env contract is unchanged
  (depth travels as a CLI flag, no env rename).
- The pack is emitted to stdout only (never persisted by the verb), so
  permission-filtered external content is not retained beyond what the
  task's own artifacts already record.
- **Observability**: every run emits a
  `FOUNDRY: context issue=… depth=… sections=… related=… bytes=…` line and
  reports the cost footprint (sections fetched, external calls made) so deep
  context stays budgetable.

## Capabilities

### New Capabilities
- `deep-context`: assembly of per-issue context packs (sources, depth
  modes, per-target external-source config, refusal and fail-soft
  directions) and the read-only synthesis agent contract (brief artifact,
  advisory-only authority, credential stripping, fallback behavior).

### Modified Capabilities
- (none — no existing spec pins the fetch step, harness stdin, or the
  dispatch verb inventory; `TestCommandInventory` in code pins the verb set
  and is updated as implementation impact)

## Impact

- `internal/dispatch`: new `context` verb; `TestCommandInventory` `want`
  map updated (pinned verb set).
- New internal package (e.g. `internal/contextpack`): pack assembly,
  related-work queries, external fetchers — stdlib only, `execx` seam for
  all process execution, testable without network via swapped seam.
- `~/.config/foundry/`: per-target context-source config (endpoints and
  credential references, no credential values) lives outside every target
  checkout (never written into a target); no credential provisioning or
  storage is added anywhere in foundry.
- `dagu/triage.yaml`, `dagu/implement.yaml`: fetch step switches to the
  verb; implement gains the optional synthesis step.
- No new Go dependencies; no new shell in the dispatcher; command packages
  stay disjoint; behavior changes ship behind the OpenSpec change with
  delta specs.
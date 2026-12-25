# Proposal

## Why

Foundry's commands live as raw shell documented in prose — AGENTS.md lists
seven verification commands, README others, and there is no Makefile or task
runner tying them together, so every contributor (and agent) re-assembles
the gate by hand and the docs drift. Tool dependencies (go, golangci-lint,
dagu, node/pnpm for the upcoming web UI) are each managed ad hoc per
machine. **mise** is already installed on the maintainer's machine
(2026.5.16) and solves both in one project config: pinned tools +
named tasks, no Makefile.

## What Changes

- Add **`.mise.toml`** at the repo root with two sections:
  - `[tools]` — pinned project dependencies: `go`, `golangci-lint` (same
    version CI pins), `dagu` (same `2.31.1` as `install.sh`), `node` +
    `pnpm` (for `migrate-webui-react`). `mise install` provisions them;
    `go.mod` stays untouched (these are tool binaries, not module deps).
  - `[tasks]` — thin wrappers over the existing documented commands:
    `build`, `fmt`, `vet`, `test`, `lint`, `verify` (the full gate:
    gofmt + vet + test + lint), `doctor`, `dagu-dry` (all four workflows).
    Tasks contain no logic of their own — they exec exactly the commands
    AGENTS.md documents, so raw commands remain a working fallback.
- **AGENTS.md** "Verify before you claim done" leads with
  `mise run verify`; the raw command block stays beneath it for machines
  without mise.
- **README** dev section: `mise install` + the task table.
- **No CI change**: release/lint workflows keep `actions/setup-go` and the
  pinned lint action; `.mise.toml` pins must match those CI pins (checked
  as a task below) so local and CI run the same tool versions.
- `install.sh` untouched — end users don't need mise.

## Capabilities

### New Capabilities

(none — pure tooling; `.openspec.yaml` declares `skip_specs: true`)

### Modified Capabilities

(none)

## Impact

- **New**: `.mise.toml`.
- **Touched**: AGENTS.md (verify section), README.md (dev notes).
- **Untouched**: `go.mod`, CI workflows, `install.sh`, product code,
  specs.
- **Depends on**: `add-golangci-lint` landing first (the `lint` and
  `verify` tasks call `golangci-lint run`).

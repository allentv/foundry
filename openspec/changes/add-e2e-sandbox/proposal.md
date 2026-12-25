# Proposal

## Why

Every verification this repo has ever run is layer-local: Go/pnpm suites,
`dagu dry`, guard and refusal smokes, browser tests, CI gates. No run has
ever executed the full pipeline end to end — a real issue through
triage → claim → build → gates → verify → draft PR → review → report —
against a real GitHub target with real omp sessions. The walkthrough's
verified transcripts are manual prose, not a repeatable check. A
containerized example repo turns that hole into one command.

## What Changes

- **`sandbox/` at the repo root**: a Docker image pinning the full
  toolset (mirroring `.mise.toml`'s pins) plus a runner script that
  executes a **credential-free offline suite** by default: scratch git
  repos (bare origin + clone), every CLI guard, `dagu dry` ×4, `doctor`,
  dashboard live smoke with the action-refusal paths (404/409/400/405),
  frontend build + freshness — all asserted against expected outputs
  with the known volatile-line normalization (timestamps, run-ids, paths,
  shas).
- **Opt-in live mode** (`--live` + explicit env): the full pipeline
  against a **pre-provisioned disposable GitHub repo** supplied by the
  maintainer — issue → triage → implement (this spends model tokens) →
  review → assertions on labels, verdict, draft PR; branches and issues
  it created are cleaned up on success and left for inspection on
  failure. Never the default; double opt-in required.
- **Harness boundary**: the sandbox never creates or deletes GitHub
  repositories and never bakes credentials — the token is mounted at
  run time and never logged. Humans own the disposable repo's lifetime.
- **Pins stay one source**: `mise run check-pins` grows a check that the
  Dockerfile's tool versions equal `.mise.toml`'s; `mise run sandbox`
  wraps the docker invocation (raw `docker run` documented as the
  no-mise fallback — no Makefile).
- Docs: README section (what it covers, the cost warning for `--live`,
  raw fallback) + AGENTS verify note.

## Capabilities

### New Capabilities

(none — pure test infrastructure; `.openspec.yaml` declares
`skip_specs: true`)

### Modified Capabilities

(none)

## Impact

- **New**: `sandbox/` (Dockerfile, runner, fixtures, expected outputs,
  its own README), two `mise` tasks, an extended `check-pins`.
- **Touched**: README.md, AGENTS.md, `.mise.toml`.
- **Untouched**: all Go product code, `internal/**`, specs, `go.mod`,
  CI workflows (CI integration is a deferred follow-up change),
  `install.sh`, `extension/`.
- **Operational**: docker ≥ build/run on the machine; the live mode
  additionally needs an authenticated `gh` token (mounted) and a
  disposable GitHub repo the maintainer creates and deletes.

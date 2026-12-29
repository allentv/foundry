# Proposal

## Why

Go 1.27 ships runtime GC-based goroutine-leak detection and
`testing/synctest.Sleep`, both directly useful to the planned watch worker
pool (`add-run-journal`), while foundry's pins still target go 1.26. The
upgrade surface was audited first: no `godebug`/`//go:debug` pins (the
build-breaking removals don't apply), no `compress/*` golden output, no
func-pointer or symbol-name assertions — and the already-pinned
`golangci-lint 2.16.0` is the version released for Go 1.27 support, so the
lint gate needs no change.

## What Changes

- Bump the Go toolchain pin **1.26 → 1.27 at every pin site in lockstep**:
  `.mise.toml` `go = "1.27"`, `sandbox/Dockerfile` `ARG GO_VERSION=1.27`
  (the `check-pins` pair), and the pin prose in `AGENTS.md` and
  `README.md`.
- Bump the `go.mod` **directive** `go 1.26` → `go 1.27` — said out loud
  because AGENTS.md names `go.mod` as a file that "stays as it is": that
  hard rule is about dependencies (none are added, none change), and the
  directive bump is required because CI's `setup-go` reads
  `go-version-file: go.mod` — without it CI would silently stay on 1.26
  while local and the sandbox ran 1.27.
- No changes to `golangci-lint`/`dagu`/`node`/`pnpm`/`ripgrep` pins, no
  workflow edits (both workflows follow `go.mod` automatically), no code
  changes.

Not breaking: no command behavior, exit codes, or `FOUNDRY*` contracts
change; it is a toolchain bump only.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None.

Tooling/pin change only — `.openspec.yaml` sets `skip_specs: true`; no
spec-level behavior changes.

## Impact

- **Toolchain**: local `mise` environment, CI (`setup-go` via `go.mod`),
  and the sandbox image base (`golang:1.27-bookworm`, built with
  `GOTOOLCHAIN=local` — image and directive must move together or the
  in-container build fails).
- **Gates**: `mise run verify` (fmt→vet→test→lint) and
  `mise run check-pins` are the verification; 1.27's silent behavior
  shifts (error values, vet checks) would surface there.
- **Runtime**: builds pick up Go 1.27 runtime goroutine-leak detection
  and the 1.27 library additions (`synctest.Sleep`,
  `httptest.NewTestServer`) become available for future work.

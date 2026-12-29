# Design

## Context

The Go pin is a chain, not a single line (see proposal for the audit
evidence):

```
.mise.toml  go = "1.26"   -->  local toolchain (mise run * tasks)
go.mod      go 1.26       -->  CI: setup-go go-version-file: go.mod
                |                (lint.yml + release.yml, both workflows)
sandbox/Dockerfile ARG GO_VERSION=1.26  -->  golang:1.26-bookworm base,
                |                GOTOOLCHAIN=local in-container build
                +--> mise run check-pins asserts these two match, exactly
AGENTS.md / README.md  -->  the "pins" prose block (documentation drift
                             fails review, not check-pins)
```

## Goals / Non-Goals

**Goals:**

- Every pin site says 1.27 simultaneously; `check-pins` and all gates
  green under the new toolchain.
- CI actually exercises 1.27 (via the `go.mod` directive).

**Non-Goals:**

- No code or behavior changes; no new dependencies (`go.mod` gains no
  requirements).
- No pin bumps for golangci-lint/dagu/node/pnpm/ripgrep (2.16.0 already
  supports Go 1.27 — it is the version released for that support).
- Not adopting new 1.27 APIs (`encoding/json/v2`, `synctest.Sleep`, etc.)
  — future changes use them when a change calls for it.
- No workflow edits: both workflows read `go-version-file: go.mod`.

## Decisions

**D1. Bump the `go.mod` directive, not just `.mise.toml`.** CI derives its
Go version from `go.mod`; leaving the directive at 1.26 would split the
system (CI 1.26, local/sandbox 1.27) and quietly defeat the upgrade. The
"go.mod stays as it is" hard rule targets dependencies — the directive
line adds none. Called out in the proposal so the deviation is on record.

**D2. Keep every pin as the bare minor string `"1.27"`.** `check-pins`
compares `.mise.toml` to the Dockerfile ARG with exact string equality,
and `golang:1.27-bookworm` is the floating minor tag (patches flow via
image rebuilds, matching how `1.26` was pinned). A patch-pinned string
(e.g. `1.27.2`) would work with check-pins but diverges from the
established convention.

**D3. Verification order: cheap gates first, container last.**
`check-pins` (pair still matches after the edit) → `mise install` +
confirm `go1.27` is the active toolchain → `mise run verify` (where any
1.27 error-value/vet drift surfaces) → `mise run doctor` →
`sandbox-build` (proves the `golang:1.27-bookworm` tag exists and the
in-container `GOTOOLCHAIN=local` build accepts the 1.27 directive) →
`sandbox` offline suite. The container steps run last because they are
the slowest and depend on everything else being green.

## Risks / Trade-offs

- [1.27 shifts error values / adds vet checks → gate failures in foundry's
  own tests] → caught by `mise run verify` before anything ships; fixes
  are in scope for this change (it caused them).
- [`go.mod` directive bump read as a hard-rule violation] → proposal and
  this design state explicitly: no dependency changes; directive-only,
  required for CI parity (D1).
- [New base image tag missing or in-container build fails] →
  `sandbox-build` is the named verification; failure means the tag/pin is
  wrong, fixed in the pin, not worked around.
- [golangci-lint binary too old for 1.27 export data] → pinned 2.16.0 is
  the Go-1.27-support release (verified against community upgrade
  reports); `mise run lint` inside `verify` proves it locally.

## Open Questions

None — the pin sites, order, and verification are all determined.

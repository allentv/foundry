# Proposal

## Why

The only static analysis the factory gets today is `go vet`, and only in CI
on tag builds — findings surface after implementation is "done", at the most
expensive moment. golangci-lint aggregates the standard linter set
(errcheck, govet, ineffassign, staticcheck, unused, …) in one fast run and
would catch unused code, unchecked errors, and dead branches locally and on
every push, before review.

## What Changes

- Add a committed **`.golangci.yml`** (golangci-lint v2 config format) with
  the default linter set — no opinionated extras, no rule inventing; any
  exclusion must name a false positive in a `# reason` comment.
- **CI gate**: run `golangci-lint run` in the existing `verify` job of
  `.github/workflows/release.yml` and in a new lightweight workflow on
  pushes/PRs to `main`, so findings surface before tag time. The lint action
  pins an explicit golangci-lint version (reproducible CI, no floating
  latest).
- **Local use**: install golangci-lint as an ordinary tool binary (brew /
  curl script / `go install`) — it is not a module dependency, `go.mod`
  stays untouched; document the install and add `golangci-lint run` to
  AGENTS.md's "Verify before you claim done" list and the README dev notes.
- **Fix current findings**: the existing `internal/` tree gets cleaned up so
  the gate starts green (behavior-preserving fixes; any non-fixable finding
  becomes a scoped, commented exclusion in the config, never a disabled
  linter).

## Capabilities

### New Capabilities

(none — pure tooling/CI change; `.openspec.yaml` declares `skip_specs: true`)

### Modified Capabilities

(none)

## Impact

- **New**: `.golangci.yml`, `.github/workflows/lint.yml`, the local
  golangci-lint install (developer machines).
- **Touched**: `.github/workflows/release.yml` (verify job gains a lint
  step), AGENTS.md (verify list), README.md (dev note), and any Go files
  with existing findings.
- **Untouched**: `go.mod` (zero new Go dependencies), product behavior,
  command surface, specs (no behavior delta — hence `skip_specs`).

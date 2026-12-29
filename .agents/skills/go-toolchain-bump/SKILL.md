---
name: go-toolchain-bump
description: Upgrade the pinned Go toolchain version in a repo that pins tools (mise + CI + container). Audits the new release's breaking changes against the repo's actual exposure, updates every pin site in lockstep (the go.mod directive that CI reads is the one people miss), checks golangci-lint compatibility, and verifies in cheap-gates-first order. Load when asked to bump, upgrade, or move the Go version, or when asked "what would break if we moved to Go 1.x".
---

# Go toolchain bump

A Go version bump is a chain of coupled pins, not a one-line edit. Follow
the phases in order; each has a verification you can run before moving on.

## Phase 1 — Exposure audit (before touching anything)

1. Fetch the target release's notes (`go.dev/doc/go1.X`) and extract the
   breaking-changes table. **Prefer retrieval over pre-training** — release
   notes are exact, memory is not.
2. Grep the repo for each break class and intersect:

   ```sh
   grep -rn "godebug\|GOEXPERIMENT\|//go:debug" --include=*.go --include=go.mod .
   grep -rn "compress/gzip\|compress/zlib\|compress/flate\|zip.NewWriter" --include=*.go .
   grep -rn "reflect.ValueOf(.*).Pointer()\|func() ==" --include=*.go .
   ```

   - Removed GODEBUG pins → **build fails** if `go.mod` or `//go:debug`
     pins the old value.
   - `compress/*` byte changes → breaks byte-exact golden fixtures only.
   - Function-pointer / symbol-name assertions → closure naming changes.
3. Report the intersection: which release-note breaks have a hit in this
   codebase. Usually "none" — say so with the evidence, don't assume.

## Phase 2 — The lockstep pin set

| Site | Why it couples |
|---|---|
| `.mise.toml` `go = "1.X"` | local toolchain for all `mise run` tasks |
| `go.mod` directive `go 1.X` | **CI reads it**: workflows use `setup-go` with `go-version-file: go.mod`. Skipping this silently leaves CI on the old version |
| `sandbox/Dockerfile` `ARG GO_VERSION=1.X` | `mise run check-pins` compares it to `.mise.toml` with **exact string equality**; also the container base tag |
| `AGENTS.md` + `README.md` pin prose | docs drift fails review, not check-pins |

Rules:

- Keep pins as the bare minor string (`1.X`) — that is the established
  convention; `check-pins` and floating container tags assume it.
- A `go.mod` directive bump touches a file some AGENTS.md call "stays as
  it is". That rule targets **dependencies**; a directive bump adds none.
  State the deviation explicitly in the change proposal.
- `sandbox/Dockerfile` uses `GOTOOLCHAIN=local`: image tag and `go.mod`
  directive **must move together** or the in-container build fails.

## Phase 3 — golangci-lint compatibility

golangci-lint must be **built with** a Go ≥ the target version. Check the
pinned binary itself:

```sh
golangci-lint version   # e.g. "... built with go1.27.4 ..."
```

If its `built with` Go is older than the target, the lint gate fails on
export-data errors and the golangci-lint pin must bump too (it is usually
duplicated in `.mise.toml` and `.github/workflows/*.yml` — `check-pins`
asserts those match). A golangci-lint release built with the new Go is
typically the version shipped *for* that Go — check release dates.

## Phase 4 — Change + verification, cheap gates first

Frame as an OpenSpec change if the process requires one: tooling-only
changes set `skip_specs: true` (proposal + design + tasks, no spec deltas).

```sh
mise install                       # or the repo's toolchain manager
mise exec -- go version            # confirm 1.X active, not system Go
mise run check-pins                # pair still matches after edits
mise run verify                    # fmt → vet → test → lint: any
                                   # error-value/vet drift surfaces here
mise run doctor                    # build + doctor
mise run sandbox-build             # proves container tag + GOTOOLCHAIN=local
mise run sandbox                   # offline suite, slowest gate last
git diff go.mod                    # must show the directive line only
```

If a gate fails **because the new Go changed behavior**, the fix belongs
to this change — don't defer it. Failures in unrelated files: re-scope
before suspecting the bump.

## Known trap — stale sandbox goldens

A sandbox suite failure after a bump is usually **pre-existing**, not
caused by it. Attribute before fixing:

1. For each diff line, name the committed file feeding each side (golden
   under `sandbox/expected/`, source under `internal/` or `webui/dist`).
2. Build the timeline: `git log -1 --format='%h %ci %s' -- <golden>` vs
   the commits feeding the actual side (`git log -S '<changed-token>'`).
   If the golden's bless commit predates the source commits, the golden
   was stale at HEAD on **either** toolchain — the bump is innocent.
3. Re-bless only through the suite's own flow (`run.sh --bless`), then
   `git diff --stat` must show **only** intended goldens changed.
4. Attribute the refresh to the change that owns the goldens, committed
   separately from the toolchain bump.

## Worked example

`bump-go-1-27` in the foundry repo (commits `bc7b26d` bump,
`e93624e` golden refresh): audit found zero exposure; five pins moved in
lockstep; `golangci-lint 2.16.0 built with go1.27.4` needed no bump; all
gates green under go1.27.5; one stale dashboard golden attributed by
timeline and blessed separately.

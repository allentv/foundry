# Tasks

## 1. Pin bump (all sites, one batch)

- [x] 1.1 Update every pin site in lockstep — `.mise.toml`
      `go = "1.27"`, `go.mod` directive `go 1.27`, `sandbox/Dockerfile`
      `ARG GO_VERSION=1.27`, pin prose in `AGENTS.md` and `README.md` —
      and verify with `mise run check-pins` printing `GO_VERSION 1.27 ==
      .mise.toml` plus `check-pins: OK`, and a repo-wide grep showing no
      remaining `1.26` pin outside `openspec/` history and `webui/` lock
      files

## 2. Toolchain and gates

- [x] 2.1 Run `mise install` and verify the active toolchain reports
      `go1.27.x` (`mise exec -- go version`) while `golangci-lint
      version` still reports 2.16.0
- [x] 2.2 Run `mise run verify` (fmt → vet → test → lint) and verify all
      four stages green **under go1.27** — any fallout (new vet checks,
      shifted error values) is this change's to fix, not to defer

## 3. Sandbox image and offline suite

- [x] 3.1 Run `mise run sandbox-build` and verify the image builds from
      `golang:1.27-bookworm` with the 1.27 directive under
      `GOTOOLCHAIN=local` (proves the tag exists and the container never
      needs the network for the toolchain)
- [x] 3.2 Run `mise run sandbox` and verify the credential-free offline
      suite passes end to end (exit 0) on the new base image

## 4. Final integration

- [x] 4.1 Run `mise run doctor` (build + doctor green under 1.27) and
      confirm `git diff go.mod` shows only the directive line (no
      dependency changes), then re-run `mise run verify` as the final
      state check

## Workflow follow-up

- Archive the change after review (small tooling change; lands ahead of
  `add-run-journal`, which benefits from the 1.27 toolchain).

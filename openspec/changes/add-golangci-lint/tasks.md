# Tasks

## 1. Tool and config

- [x] 1.1 Install golangci-lint v2 locally (official install script or
      `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@<pinned>`
      — `go.mod` must stay untouched) and write `.golangci.yml` with
      `version: "2"` and the default linter set — verify
      `golangci-lint config verify` passes and `golangci-lint run` executes
      over the tree (findings reported is fine at this step)

## 2. Green starting point

- [x] 2.1 Fix every finding golangci-lint reports with behavior-preserving
      changes; only true false positives become narrowly scoped exclusions
      with an inline `# reason:` comment — verify `golangci-lint run` exits
      0 and `go test -count=1 ./...` stays green after the fixes

## 3. CI gate

- [x] 3.1 Add `.github/workflows/lint.yml` running golangci-lint (pinned
      version via `golangci/golangci-lint-action`) on pushes and PRs to
      `main`, and add the same pinned lint step to the `verify` job of
      `.github/workflows/release.yml` — verify the YAML parses and both
      workflows reference the identical pinned version; keep the existing
      `go vet`/`go test` steps unchanged

## 4. Docs

- [ ] 4.1 Add `golangci-lint run` to AGENTS.md's "Verify before you claim
      done" list with the pinned install line, and a short dev note to
      README — verify both greps hit and name the same pinned version as CI

## 5. Verification

- [ ] 5.1 Run the full suite: `gofmt -l .` empty, `go vet ./...` clean,
      `go test -count=1 ./...` green, `golangci-lint run` exit 0,
      `golangci-lint config verify` pass, `./bin/foundry doctor` passes —
      verify all green

## Workflow follow-up

- Archive after the maintainer's review; the gate starts enforcing from the
  merge of this change onward. Any linter-set tuning becomes its own change.
- Sequencing with `add-mise-tasks`: apply this change FIRST — its
  `lint`/`verify` mise tasks call `golangci-lint run` and pin the same
  version this change fixes in CI.

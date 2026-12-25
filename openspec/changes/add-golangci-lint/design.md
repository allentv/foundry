# Design

## Context

Local toolchain is Go 1.26.3; `go.mod` declares `go 1.24`. CI
(`.github/workflows/release.yml`) has one `verify` job — `go vet` + `go
test` — that runs only on `v*` tag pushes, so static analysis currently
happens at release time. There is no lint config in the repo and
golangci-lint is not installed. Constraints: **no new Go dependencies**
(`go.mod` untouched — golangci-lint is an external tool binary), messages
and CI gates are contract, docs live in AGENTS.md's verify list. See
proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- One committed lint config that any contributor and CI run identically,
  failing the build on real findings.
- Findings surface on every push/PR to `main`, not only at tag time.
- A green starting point: existing code passes the gate as landed.

**Non-Goals:**

- No custom/aggressive linter set — defaults first; tuning is its own
  deliberate change if the defaults prove noisy.
- No pre-commit hooks, no linting of non-Go files, no linters for target
  repositories, no auto-fix in CI.
- No change to the existing `go vet`/`go test` gates (lint adds, never
  replaces).

## Decisions

1. **golangci-lint v2, default linter set, config committed as
   `.golangci.yml` with `version: "2"`.** *Why:* defaults (errcheck, govet,
   ineffassign, staticcheck, unused) are the boring consensus set; the v2
   config format is current and rejects v1 keys loudly. *Rejected:* porting
   a large custom config from elsewhere (noisy, unmaintainable), enabling
   style linters like wrapcheck/godot (opinionated, fights the repo's
   existing style).
2. **Pin the version everywhere it can drift:** exact version in the CI
   action (`golangci/golangci-lint-action` with `version:`), the same
   version named in AGENTS.md/README for local install (official install
   script or `go install …@<pinned>` — neither touches `go.mod`). *Why:*
   a floating `latest` makes CI findings differ from local findings.
3. **Two CI placements:** a new `lint.yml` workflow on pushes/PRs to
   `main` (fast feedback), plus a lint step inside the existing release
   `verify` job (defense at the only historical gate). *Rejected:*
   tag-only (too late — the problem this change exists to fix).
4. **Fix findings in code; exclude only documented false positives.**
   Existing violations get behavior-preserving fixes. If a finding cannot
   be fixed correctly, the config carries a narrowly scoped exclusion with
   an inline `# reason:` comment. Never disable a linter wholesale to get
   green — the gate's value is the rule set it enforces.
5. **`golangci-lint run` plain in CI** — no `--fix`, no custom output
   format; exit code is the gate, same as `go vet`. Locally,
   `golangci-lint run --fix` may be used but is not part of any gate.
6. **Verification is part of the change, not deferred:** the task list
   requires a green `golangci-lint run` over the whole tree as it lands —
   a red gate merged at introduction trains people to ignore it.

## Risks / Trade-offs

- [Version drift between CI and laptops] → pinned action version +
  documented matching local version; config `version: "2"` guards format.
- [First run floods with findings in existing code] → one cleanup pass in
  the tasks; behavior-preserving fixes only, full test suite after.
- [Lint step slows tag builds] → golangci-lint caches and runs in seconds
  on this tree; the release workflow already spends minutes building four
  platforms.
- [A false positive blocks a release] → scoped commented exclusion is the
  escape hatch; it is reviewable in the config diff.
- [golangci-lint v2 config confusion] → `golangci-lint config verify` in
  the task checks the config parses under the pinned version.

## Migration Plan

1. Install pinned golangci-lint locally; write `.golangci.yml`; first run
   (expect findings).
2. Clean the tree until `golangci-lint run` exits 0; `go test ./...` stays
   green after every fix batch.
3. CI: `lint.yml` workflow + lint step in `release.yml` verify job, both
   pinned.
4. Docs: AGENTS.md verify list, README dev note.
5. Full verification suite (gofmt/vet/test/lint/doctor).

**Rollback:** purely additive — delete the config and workflow, revert the
verify-job line; no code gate depends on lint until it lands.

## Open Questions

- Should doctor warn when golangci-lint is missing locally? Deferred: the
  gate that matters (CI) does not depend on laptops; docs cover install.

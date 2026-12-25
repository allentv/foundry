# Tasks

> Sequencing: apply **after** `add-golangci-lint` — the `lint` task and
> part of `verify` call `golangci-lint run`.

## 1. Config and tools

- [x] 1.1 Write `.mise.toml`: `[tools]` with `go` (1.26), `golangci-lint`
      (exact CI-pinned version), `dagu` (2.31.1, same as `install.sh`),
      `node` (22), `pnpm` — verify `mise install` provisions all of them
      and `mise ls` shows the pinned versions; confirm `go.mod` is
      byte-identical before/after (tools are not module deps)

## 2. Tasks

- [x] 2.1 Add `[tasks]`: `build`, `fmt`, `vet`, `test`, `lint`, `verify`
      (the four gates in AGENTS order), `doctor`, `dagu-dry` (all four
      workflow dry-runs) — verify each task runs green individually:
      `mise run build`, `mise run fmt`, `mise run vet`, `mise run test`,
      `mise run lint`, `mise run doctor`, `mise run dagu-dry`
- [x] 2.2 Wire `verify` as the single-entry gate (fmt → vet → test → lint,
      failing fast) — verify `mise run verify` exits 0 on the clean tree
      and exits non-zero when any gate fails (temporarily break a gate to
      prove it, then restore)

## 3. Docs

- [ ] 3.1 AGENTS.md: lead "Verify before you claim done" with
      `mise run verify`, keep the raw command block beneath it as the
      no-mise fallback; README: dev notes with `mise install` and the task
      table — verify greps hit and every task named in the docs exists in
      `.mise.toml`

## 4. Pin agreement and verification

- [ ] 4.1 Verify version agreement across the three pin sources: mise's
      `golangci-lint` == CI action version in `.github/workflows/`, mise's
      `dagu` == `DAGU_VERSION` in `install.sh` — script the comparison so
      it is re-runnable, and fix any mismatch
- [ ] 4.2 Full verification: `gofmt -l .` empty, `go vet ./...` clean,
      `go test -count=1 ./...` green, `golangci-lint run` exit 0,
      `mise run verify` exit 0, `./bin/foundry doctor` passes — verify all
      green

## Workflow follow-up

- Archive after review; proposed order: `add-golangci-lint` →
  `add-mise-tasks` → (then `migrate-webui-react`, whose `pnpm` commands
  can become mise tasks in that change or a follow-up).

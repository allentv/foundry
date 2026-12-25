# Tasks

## 1. Image and fixtures

- [x] 1.1 Author `sandbox/Dockerfile` (multi-stage; tool versions as
      ARGs mirroring `.mise.toml`: go 1.26, golangci-lint 2.16.0, dagu
      2.31.1, node 22, pnpm 12, ripgrep 16.0.0) and the scratch-repo
      fixture generator (bare origin + one-commit clone under the
      container's workdir) — verify `docker build` succeeds and the
      image contains every tool at its pinned version
      (`docker run --rm <img> sh -c 'go version; dagu version; …'`
      against the pins)

## 2. Offline suite

- [x] 2.1 Author `sandbox/run.sh` (offline mode) + `sandbox/expected/`:
      guards, `dagu dry` ×4, `doctor`, dashboard live smoke with only
      the action refusal paths (unknown verb 404, unconfigured target
      409, malformed body 400, GET 405, read route 200), frontend
      build + dist freshness, with the shared normalization table
      (timestamps, run-ids, log paths, shas, durations, absolute
      paths) — verify the suite passes inside the container with
      `--network=none` AND zero credential env vars present (assert
      both properties in the runner itself), exit code 0; a mutated
      expected file makes it fail (prove once, then `--bless` back)

## 3. Live mode

- [ ] 3.1 Add the `--live` path behind the double gate (`--live` AND
      `SANDBOX_REPO` set, printed plan incl. the paid-omp warning,
      `SANDBOX_ASSUME_YES=1` skip): file issue → triage → implement →
      review, then assert labels/verdict/draft PR; cleanup issues and
      branches on success, leave and report on failure — verify flag
      paths without credentials (missing `--live`/repo/token → clear
      refusal, nothing runs), and run ONE real live execution against
      a maintainer-provided disposable repo as the acceptance evidence,
      reporting its assertions and cost footprint — flag paths verified
      without credentials (missing `--live`/repo/token → exit 2 refusal
      naming the missing prerequisites, nothing runs; `SANDBOX_REPO`
      without `--live` → offline suite only). Disposable repo
      provisioned: `allentv/foundry-sandbox-e2e` (private; dependency-free
      npm target with deterministic gates). The one real execution is
      the remaining unchecked part of this task.

## 4. Pins, commands, docs

- [x] 4.1 Extend `mise run check-pins` with the Dockerfile ↔
      `.mise.toml` pairs (go, node, pnpm, ripgrep, golangci-lint, dagu)
      — verify the task fails when a Dockerfile ARG is deliberately
      changed and passes after restore
- [x] 4.2 Add `mise run sandbox` + `mise run sandbox-build` (thin
      execs; raw `docker run` documented as the no-mise fallback) and
      the README section (coverage, offline-by-default, the paid
      `--live` warning, token-mount hygiene) + AGENTS verify note —
      verify greps hit, every named task exists, and no Makefile
      appears anywhere

## 5. Verification

- [x] 5.1 Full pass: `mise run sandbox-build && mise run sandbox`
      green offline, `mise run check-pins` green, `gofmt -l .` empty,
      `go vet ./...` clean, `go test -count=1 ./...` green, `mise run
      verify` green, `./bin/foundry doctor` passes — verify all green
      and confirm the working tree has no image layers, tokens, or
      scratch repos committed (`git status` clean of sandbox artifacts
      besides the intended `sandbox/` sources)

## Workflow follow-up

- Archive after review (order: after `add-board-actions`, which its
  refusal smokes re-test). Follow-ups recorded in design.md: CI
  integration and the stub-`gh` deterministic harness are separate
  changes, not this one.

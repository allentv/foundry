# Design

## Context

The repo has no Makefile; its commands are prose in AGENTS.md ("Verify
before you claim done": `gofmt -l .`, `go vet ./...`, `go test ./...`,
`go build`, `doctor`, four `dagu dry` runs) and README. mise 2026.5.16 is
installed locally and provides both halves of what's needed: a
declarative `[tools]` table (dependency management) and `[tasks]` (the
Makefile replacement). Precedent for pins: `install.sh` carries
`DAGU_VERSION=2.31.1`; CI pins via `go.mod` (setup-go `go-version-file`)
and the golangci-lint action. The golangci-lint change (`add-golangci-lint`)
adds the lint command this task set wraps. See proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- One `.mise.toml` that provisions every project tool at a known version
  and exposes every repeated command as a named task.
- `mise run verify` = the entire gate in one command, byte-for-byte the
  commands AGENTS.md documents.
- Version pins agree across mise, `install.sh`, and CI — one version per
  tool, three sources kept honest by an explicit check.

**Non-Goals:**

- No Makefile (explicitly rejected by the maintainer), no justfile, no
  task runner in CI — GitHub Actions keeps `actions/setup-go` and the
  pinned lint action.
- Not replacing `install.sh` (end-user bootstrap must keep working with
  plain git/curl/go).
- Not managing `gh` (machine-level auth and login state), not managing
  secrets, no per-machine mise config committed.

## Decisions

1. **Single canonical `.mise.toml` at the repo root** holding both
   `[tools]` and `[tasks]`. *Why:* one file to review; mise's default
   filename; no `.config/mise/` indirection for a repo this size.
2. **Tools pinned:**
   - `go = "1.26"` — matches the maintainer's toolchain (1.26.3) and the
     `go 1.26` directive in `go.mod` (bumped 2026-12-25 at the
     maintainer's request), so local, CI's `go-version-file`, and mise
     agree on the language version.
   - `golangci-lint` — exact version equal to the CI action pin (the lint
     change defines it; this change must copy, not invent).
   - `dagu = "2.31.1"` — identical to `install.sh`'s `DAGU_VERSION`.
   - `node = "22"` (LTS) + `pnpm` — provisioned now for
     `migrate-webui-react`, harmless before it lands.
   *Rejected:* `latest` anywhere (drift), pinning `gh` (auth-bound).
3. **Tasks are one-line execs of documented commands** — `verify` chains
   `fmt`/`vet`/`test`/`lint` via mise's `depends` or a single run;
   `dagu-dry` runs the four known-good invocations from AGENTS.md.
   *Why:* the docs stay the source of truth; a task can never do more than
   the prose says. *Rejected:* scripts embedded in `.mise.toml` (second
   place for logic to drift).
4. **AGENTS.md keeps the raw command block** under a mise-first heading.
   *Why:* agents and contributors on machines without mise must still be
   able to run the gate; the guard against doc drift is that tasks are
   built FROM the block, not vice versa.
5. **CI untouched.** Parity is a pin-agreement property, not a runner
   property: `.mise.toml`, the CI lint action version, and
   `install.sh`'s `DAGU_VERSION` must name the same versions — task 4.1
   checks the pairs explicitly.
6. **No version of this change makes mise mandatory.** Every task has a
   raw-command equivalent already documented; mise is ergonomics.

## Risks / Trade-offs

- [Pin drift between `.mise.toml` and CI/install.sh] → task 4.1 asserts
  the pairs match (golangci-lint: mise == CI; dagu: mise == install.sh);
  mismatch is a visible PR-review failure.
- [go version drift: mise vs CI vs go.mod] → resolved by the `go 1.26`
  bump: all three now name the same language version (mise and
  `go-version-file` may still differ in patch, which Go tolerates).
- [Contributors without mise] → raw commands remain documented and are
  the fallback; nothing in the repo requires mise to build.
- [mise task output hides command details] → tasks use `run` echoing the
  command or rely on mise's command echo; the AGENTS block remains
  authoritative.

## Migration Plan

1. `.mise.toml` with `[tools]` + core tasks; `mise install`; smoke each
   task.
2. `mise run verify` green on the tree (requires `add-golangci-lint`
   first — its lint task is one of the four gates).
3. Docs: AGENTS verify section mise-first, README dev notes.
4. Pin-agreement check (mise == CI == install.sh pairs).
5. Full verification.

**Rollback:** delete `.mise.toml` and revert the two doc edits — the raw
command block is unchanged underneath, so nothing breaks.

## Open Questions

- Should CI later call the same tasks (e.g. `mise run verify`) for
  one-source parity? Deferred: needs a mise action in the workflow and
  does not change what is verified today.

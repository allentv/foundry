# Design

## Context

The shell era is ~662 lines across `scripts/*.sh`, `doctor.sh`,
`policy/gates.sh`, the `bin/allentv-foundry` wrapper, and `install.sh`.
Workflows invoke them as `run:` steps with fixed env contracts
(`TARGET_REPO`, `ISSUE`, `FOUNDRY_GATES_CONF`, graded submission fields as
env, …); prompts tell agents to run the gate via `$FOUNDRY_ROOT/policy/gates.sh`.
A skeleton already exists and compiles: `cmd/foundry/main.go` is thin wiring
over two command packages — `internal/cli` (user commands; owns `Usage`,
`RootDir`, `Die`) and `internal/dispatch` (workflow commands) — each with an
`init()`-self-registered `Commands` map, plus `internal/execx` providing the
injectable `ExecInherit`/`Capture` runner seam and env helpers. The package
split is deliberate: the two ports compile, vet, and test independently, so
parallel work on them never blocks on the other's work in progress. See
proposal.md for motivation; the spec deltas in `specs/` are the behavior
contract the port must satisfy — including message- and exit-code
compatibility with the shell implementations, which serve as the oracle
during migration.

## Goals / Non-Goals

**Goals:**

- One Go binary, stdlib only, exposing the identical CLI and dispatch
  surfaces (same commands, flags, output lines, exit codes).
- Every spec scenario backed by a `go test` case; verification becomes
  `go vet ./... && go test ./...` instead of shell harnesses.
- Command packages stay disjoint (`init()` self-registration per package)
  so parallel contributors never share a file or a compilation unit.
- Release artifacts per platform so the installer needs no Go toolchain.

**Non-Goals:**

- Changing the CLI surface, flag names, or message text.
- Restructuring the dagu workflows (only their `run:` program paths change).
- Embedding prompts/rubrics/workflows into the binary — they stay editable
  files by design.
- Windows support, multi-machine coordination, new factory features
  (task breakdown, ledgers) — those come after, on top of this base.

## Decisions

1. **One binary, two namespaces.** `allentv-foundry <cmd>` for users,
   `foundry dispatch <sub>` for workflows. *Why:* one artifact to install,
   link, and version; the `dispatch` prefix resolves the `report` name
   collision (user-facing "show in-flight state" vs dispatcher aggregation).
   *Alternative:* separate `foundry-dispatch` binary — rejected: second
   artifact, second release asset, no isolation benefit.
2. **`init()` self-registration per command package** — `internal/cli` for
   the user commands, `internal/dispatch` for workflow commands. *Why:* the
   two namespaces compile and test independently (no shared registry, no
   shared package to coordinate); a duplicate name panics at startup, which
   `go test` catches immediately. *Alternatives:* central registry table in
   `main.go` — rejected: contention point for every new command; one flat
   package — rejected: one namespace's work in progress breaks the other's
   build, which defeats parallel work.
3. **Dispatch commands keep the shell env contracts.** Same variable names,
   same meaning. *Why:* dagu YAML changes collapse to the program path
   (`scripts/x.sh` → `bin/foundry dispatch x`) and prompts keep
   `FOUNDRY_GATES_CONF`; no wiring churn, no re-verification of env flow.
   *Alternative:* CLI flags for dispatch — rejected: would rewrite proven
   workflow `env:` blocks for no behavioral gain.
4. **Injectable command runner for tests.** `execInherit`/`capture` route
   through package-level function variables that default to `os/exec` and
   are swapped in tests. *Why:* assertions on exact `gh`/`git` argv without
   PATH stubbing — this is the cheap-verification payoff. Real-git
   integration tests (temp repos) still run against the true `os/exec` path
   for the target-untouched invariant.
5. **Root resolution: `FOUNDRY_ROOT` → resolved executable → parent of
   `bin/`, validated by a `dagu/` marker.** *Why:* symlink installs land on
   the checkout; `go run` and tests use the env override; searching upward
   from cwd is rejected — inside a target repo it would resolve the wrong
   root.
6. **Distribution: tag-built release assets, installer resolves the ref
   once.** The installer picks one ref (explicit `FOUNDRY_REF`, else latest
   release tag), clones data at that ref, and downloads the matching asset;
   `FOUNDRY_REF=main` builds from source when a toolchain exists. *Why:* no
   binary/data version skew; the one-liner never needs Go. *Alternative:*
   install-time `go build` always — rejected: kills hosts without Go.
7. **Shell removal is one atomic cut after the ported checks match the
   shell oracle.** *Alternative:* dual-running shell + Go — rejected: two
   sources drift; the specs' golden-line assertions preserve the oracle.

## Risks / Trade-offs

- [Message drift silently breaks log expectations] → port strings verbatim;
  tests assert the exact verdict/prefix lines from the specs.
- [Behavioral differences in git/gh invocation vs shell quoting] → real
  temp-repo integration tests plus argv-capture unit tests.
- [Release asset missing for a tag (CI failure)] → installer falls back to
  `go build` when possible and otherwise fails with an explicit message;
  releases are verified by the docker test before announcement.
- [`init()` hides the command inventory] → `main.go` documents the
  convention; `openspec`/tests enumerate expected commands.
- [Version skew between binary and checked-out data files] → single ref
  drives both clone and asset name; doctor's file checks catch data drift.

## Migration Plan

1. Skeleton (done): `go.mod`, `main.go`, `helpers.go`.
2. Port dispatch commands + tests and CLI commands + tests (parallel work
   against the shell files as oracle).
3. Switch workflows/prompts/gate invocation to `bin/foundry dispatch …`.
4. Rewrite `install.sh` (asset-first), add release workflow, refresh README
   and doctor's file list.
5. Run the full ported check suite; diff key outputs against the shell
   implementations.
6. Delete shell artifacts in one commit; final `dagu dry` × 4 and
   installed-link e2e.
7. Tag `v0.2.0`, verify CI assets, then run the real-installer docker test.

**Rollback:** the shell era remains in git history and the `v0.1.0` tag;
reverting the cut commit restores it, and the documented pinned v0.1.0
install line keeps working.

## Open Questions

- Should the dispatcher `report` command grow a `--json` output for future
  dashboards/ledgers? Deferrable: additive flag, changes no current spec or
  task.

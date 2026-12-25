# Proposal

## Why

The factory's dispatcher and CLI are ~660 lines of POSIX shell whose
contracts are verified only by ad-hoc harnesses (stubbed `gh`, temp git
repos, grep on output) — expensive to extend and easy to regress, as two
shell bugs found during the first week showed. The roadmap (task breakdown
into multiple worktrees, evidence ledgers, in-flight analytics) adds logic
that shell cannot carry cheaply, so the port should happen before those
features land, while the surface is small and every behavior is already
known.

## What Changes

- Introduce a single Go binary `foundry` (`cmd/foundry`, stdlib only) with
  two namespaces: the user CLI (`allentv-foundry <command>`) and
  `foundry dispatch <subcommand>` for workflow steps.
- Port every dispatcher behavior from shell with message- and exit-code
  compatibility: `claim`, `gate`, `triage-decide`, `open-pr`,
  `review-decide`, `report`.
- Port every CLI behavior: `doctor`, `issue`, `triage`, `implement`,
  `review`, `report`, `upgrade`, `version`, `help` — same commands, flags,
  gates-config lookup order, and error messages as the current wrapper.
- **BREAKING**: remove the shell artifacts they replace — `scripts/*.sh`,
  `policy/gates.sh`, `doctor.sh`, and the `bin/allentv-foundry` shell
  wrapper. The installed `allentv-foundry` link now targets the binary.
- Workflows and prompts invoke `${params.foundry}/bin/foundry dispatch …`
  instead of script paths (gate env contract `FOUNDRY_GATES_CONF` unchanged).
- `install.sh` acquires the binary from release assets, falling back to
  `go build` when a toolchain is present; a release workflow publishes
  linux/darwin × amd64/arm64 binaries on tag push.
- Behavior contracts become table-driven Go tests (the verification payoff:
  `go test ./...` replaces shell harnesses).

## Capabilities

### New Capabilities

- `gate-checks`: deterministic gate contract — verdict lines, exit codes
  (0 pass / 1 fail / 2 misconfigured), fail-closed on missing, empty, or
  malformed checks conf.
- `work-claims`: claim lifecycle — sibling `<repo>-foundry/` state layout,
  deterministic worktree + branch, base-sha lease pin, resume and
  branch-without-worktree guards, and the invariant that the target
  checkout's working tree is never written to.
- `triage-verdicts`: code-side verdict mapping from a graded submission
  (sufficiency gaps → needs-info, unconfirmed reproduction →
  needs-maintainer, else ready), one report comment, priority label only
  when absent, `@` neutralization in agent-authored text.
- `work-handoff`: verifier-gated handoff — approve pushes the lease-pinned
  branch and opens a draft PR, anything else parks the issue with evidence;
  review posts exactly one verdict label with old verdicts cleared.
- `factory-cli`: user CLI surface — self-locating root, gates-config lookup
  order (`--gates` → per-repo user config → shared user config → bundled),
  `--dry`/`--stop-if`/`--base` pass-through, argument guards, and doctor's
  prerequisite checks with fix lines.

### Modified Capabilities

(none — the project has no existing specs; this change establishes the
first spec set from the shell-era behavior.)

## Impact

- **Code**: `cmd/foundry/` grows the ported commands and tests; shell files
  listed above are deleted; `go.mod` added (stdlib only).
- **Workflows**: `dagu/*.yaml` `run:` lines and `dagu/prompts|rubrics` gate
  commands point at the binary.
- **Distribution**: `install.sh` changes from clone-only to
  clone + release-asset binary; `.github/workflows/release.yml` added;
  releases become the primary install channel (tags must carry assets).
- **Users**: no CLI-visible change — same command names, flags, output
  lines, and exit codes; `allentv-foundry upgrade` behavior is unchanged
  for git-checkout installs.
- **Prerequisites**: unchanged (`git`, omp harness, `gh`, dagu release
  binary); the installer no longer strictly requires a Go toolchain when a
  release asset exists.

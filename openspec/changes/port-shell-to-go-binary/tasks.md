# Tasks

## 1. Dispatcher port (`dispatch` namespace)

- [x] 1.1 Make the command runner injectable (`execInherit`/`capture` route
      through swappable package-level funcs defaulting to `os/exec`) and
      verify with a unit test that argv/env/dir are forwarded exactly
- [x] 1.2 Port `gate` and verify the exit-code matrix: unset/missing/empty/
      malformed conf → exit 2 with `MISCONFIGURED` verdict; all-pass → exit 0
      with `PASS checks=<n>`; one-fail → exit 1 with `FAIL failed=<n>` and
      per-check `gate: <name>` lines (spec: gate-checks)
- [x] 1.3 Port `claim` and verify with a real temp git repo that the target
      working tree is byte-identical after a claim (path set + `git status
      --porcelain` + `git diff HEAD` digests equal, no config keys), the
      sibling state and lease file exist, resume exits 0, branch-without-
      worktree and non-repo cases exit non-zero (spec: work-claims)
- [x] 1.4 Port `triage-decide` and verify table-driven tests for all three
      verdict mappings, other-verdict label removal, priority-added-only-
      when-absent, `none` adds nothing, and `@` → `&#64;` in the comment
      body, using the fake runner to capture `gh` argv (spec: triage-verdicts)
- [x] 1.5 Port `open-pr` and verify tests for: approve+clean → lease push
      argv + draft-PR creation with `factory:review`; reject / dirty / missing
      claim → park path (label + evidence comment, no push); lease refusal →
      non-zero exit with no park (spec: work-handoff)
- [x] 1.6 Port `review-decide` and verify tests for verdict-label replacement
      (old cleared, new applied, one comment) and unknown verdict → exit 1
      without touching labels (spec: work-handoff)
- [x] 1.7 Port dispatch `report` and verify a test that the label/worktree
      sections render from fake `gh`/`git` output (spec coverage: none — keep
      the smoke test minimal)

## 2. CLI port (`allentv-foundry` commands)

- [x] 2.1 Port `version`, `help`, and root resolution; verify tests for
      `FOUNDRY_ROOT` override, executable-relative resolution validated by the
      `dagu/` marker, no-args → usage exit 0, unknown command → usage + exit 1
      (spec: factory-cli)
- [x] 2.2 Port gates lookup and `implement`; verify tests for the four-step
      lookup order (`--gates` → per-repo → shared → bundled), missing resolved
      file fails, and argv/params assembled correctly for `--dry`, `--stop-if`,
      `--base` with the fake dagu runner (spec: factory-cli)
- [x] 2.3 Port `triage`, `review`, `report`, `issue`; verify tests for
      absolutized/no-trailing-slash repo, per-command param assembly, argument
      guards (missing args, non-dir, non-git → exit 1 with `allentv-foundry:`
      messages), and `issue` invoking `gh issue create --body-file` with the
      bundled template (spec: factory-cli)
- [x] 2.4 Port `doctor`; verify tests for: all-pass → exit 0 and prints
      checkout/config/state lines; missing `omp`/`dagu`/`gh` → `FAIL` line
      with the exact fix strings (omp installer, dagu release-not-npm,
      cli.github.com) and exit 1; missing charter section flagged (spec:
      factory-cli)
- [x] 2.5 Port `upgrade`; verify non-checkout root fails with a clear message
      and a git checkout path performs a ff-only pull via the fake runner

## 3. Cutover wiring

- [x] 3.1 Point all four workflows' `run:` lines at
      `${params.foundry}/bin/foundry dispatch …` (gates step keeps
      `FOUNDRY_GATES_CONF`) and verify `dagu dry` passes for triage,
      implement, review, and report with sample params
- [x] 3.2 Update gate invocations in `dagu/prompts/implement.md`,
      `dagu/rubrics/verify.md`, `dagu/rubrics/review.md` and any charter/
      README references from `policy/gates.sh` to
      `bin/foundry dispatch gate`, and verify `grep -r 'gates.sh\|scripts/'`
      finds no live references outside `openspec/` and git history
- [ ] 3.3 Rewrite `install.sh` to resolve one ref (explicit `FOUNDRY_REF`,
      else latest release tag), clone data at it, download the matching
      platform asset into `bin/foundry` with a `go build` fallback for
      `FOUNDRY_REF=main`, link `allentv-foundry`, keep the dagu bootstrap;
      add `.github/workflows/release.yml` (vet+test then 4-platform assets);
      verify with `bash -n` and a local `FOUNDRY_REF=main` install into temp
      dirs driving `version` and `implement --dry`
- [ ] 3.4 Update `README.md` (binary install, build-from-source for
      developers: `go build -o bin/foundry ./cmd/foundry`) and doctor's
      required-file list (drop shell artifacts, require `bin/foundry` with a
      build-fix line); verify doctor output shows the new list and README
      commands run as written

## 4. Integration and shell removal

- [x] 4.1 Run `go vet ./...` and `go test ./...` and verify green with no
      skipped tests
- [x] 4.2 Run the ported behavioral checks through the built binary: gate
      exit matrix, claim target-untouched proof, triage verdicts with fake
      `gh`, and `implement --dry` end-to-end through dagu; verify outputs
      match the spec scenarios
- [x] 4.3 Delete `scripts/*.sh`, `doctor.sh`, `policy/gates.sh`, and
      `bin/allentv-foundry`; add `/bin/foundry` to `.gitignore`; verify the
      suite and `dagu dry` ×4 still pass and grep finds no dangling
      references
- [ ] 4.4 Verify a fresh install e2e: install to temp `FOUNDRY_HOME`/`FOUNDRY_BIN`,
      run `allentv-foundry doctor` and `implement <repo> <n> --dry` through
      the installed link, then `upgrade`

## 5. Release verification

- [ ] 5.1 Tag `v0.2.0` and verify the release workflow run succeeds with
      four platform assets attached to the release
- [ ] 5.2 Run the pristine-container test: the documented one-liner installs,
      doctor reports omp/gh fixes with dagu OK, and `implement --dry` passes
      in the container

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied
  (`openspec archive port-shell-to-go-binary`).
- Verify the archived result (specs land in `openspec/specs/`).

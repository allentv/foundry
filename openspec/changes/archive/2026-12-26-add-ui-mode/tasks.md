# Tasks

## 1. Action-verb allowlist (server side)

- [x] 1.1 Generalize `actionVerbs` into a verb table (`verb → argv
      builder + refusal ladder`) behind the existing
      `/api/board/actions/<verb>` route, requeue/retriage behavior
      byte-identical; verify with the existing
      `internal/board/actions_test.go` suite passing unchanged.
- [x] 1.2 Add table rows for `issue`, `implement` (with `dry` body
      flag), `triage`, `review`, `report`, `doctor`, `upgrade`, each
      with its spec'd refusal ladder; verify with new table-driven
      tests covering each row's accepted (202, correct spawned argv)
      and refused (400/404/409) paths, plus one recording-runner test
      proving no mutating `gh`/`git` appears in the server path.
- [x] 1.3 Pin the generalized contract: unknown-verb 404 and
      "no table row → no spawn" in tests, matching the factory-board
      delta scenarios; verify `go test ./internal/board/` green.

## 2. Target registry + bare UI mode (CLI side)

- [x] 2.1 Add registry read/write helpers for
      `~/.config/foundry/targets` (absolutized, one path per line,
      truncate-and-write); verify with unit tests covering write →
      read round-trip and a missing/empty file.
- [x] 2.2 Make `dashboard <repo>…` record targets on successful bind;
      verify with a test asserting the registry content after a
      successful start and no write on the no-args fail-fast path.
- [x] 2.3 Change `cmd/foundry/main.go` bare invocation: registry
      non-empty → serve dashboard and print URL; empty/missing → usage
      and non-zero with no port bound; verify with `main_test.go`
      cases for both branches plus `-h` still exiting 0.
- [x] 2.4 Handle stale registry lines (skip with warning; zero valid
      lines → fail fast); verify with a test using a deleted path
      alongside a valid one.
- [x] 2.5 Update usage text, README's Quickstart/dashboard sections,
      and AGENTS.md's action-endpoint carve-out wording to the
      allowlist language (contract change, same commit); verify
      `TestUsageListsEveryCommand` updated and passing.
- [x] 2.6 Add `issue <repo> <title> --body-file FILE` (composed UI
      body overrides the bundled template; default behavior unchanged);
      verify with `issue_test.go` covering both the template path and
      the override path, and the target tree untouched in both.
- [x] 2.7 UI mode opens the system browser on interactive bind
      (TTY-gated, execx seam, non-fatal); verify with a seam-swap test
      asserting open attempted + URL on a fake TTY, not attempted when
      stdout is redirected, and start path/exit codes unchanged.

## 3. Nav shell + read-mostly screens

- [x] 3.1 Add a screen nav shell to `webui/src` (Board / Report /
      System) preserving the board as landing; verify `pnpm test` and
      `pnpm test:browser` green with a nav test.
- [x] 3.2 Report screen: trigger `report` action, render the returned
      output with factory vocabulary only; verify component test
      asserts render + refusal-toast path.
- [x] 3.3 System screen: trigger `doctor`, render check rows with fix
      lines and `upgrade` behind inline confirm; verify component
      tests for pass/fail rows and confirm-gates-request.
- [x] 3.4 Rebuild and commit `webui/dist/`; verify `pnpm build &&
      git diff --exit-code webui/dist` and `go build ./...` succeed.

## 4. Mutating screens

- [x] 4.1 New task screen: form with the four `issue-task.md`
      sections → `issue` verb, inline confirm before POST; verify
      component test asserts no request on cancel and 202 toast on
      accept, 409 toast on refusal.
- [x] 4.2 Run flow: `implement --dry` synchronous preview → plan
      shown → second explicit confirm sends `implement`; triage
      analog; verify component test asserts the two-step sequence
      (dry request first, implement only after confirm) and a
      back-pressure refusal renders as toast with no state change.
- [x] 4.3 Review screen: list PRs from the existing `factory:review`
      read, `review` verb behind inline confirm; verify component
      tests including empty-backlog state.
- [x] 4.4 Rebuild and commit `webui/dist/`; verify freshness check
      and `go test ./...` green.

## 5. Integration

- [x] 5.1 Full gate: `mise run verify` green (fmt → vet → test →
      lint) plus `pnpm lint && pnpm fmt:check && pnpm test && pnpm
      test:browser` in `webui/`.
- [x] 5.2 Sandbox: `mise run sandbox` green, refreshing expected
      outputs only via `./sandbox/run.sh --bless` if doctor/usage
      text legitimately changed; verify diffs are only the pinned
      contract lines this change intends.
- [x] 5.3 Live smoke of the real surface: run bare
      `allentv-foundry` with a recorded target, open the board, drive
      one read-mostly screen (Report) and one confirm-cancel on a
      mutating screen, observing no request on cancel; verify URL
      printed and columns render.

## Workflow follow-up

- Archive the change after the project's review requirements are
  satisfied (`openspec archive`), which syncs the factory-board and
  factory-cli deltas and lands factory-ui as a main spec.
- Verify the archived result with `openspec validate`.

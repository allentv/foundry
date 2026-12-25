# Tasks

## 1. Projection core (pure, no I/O)

- [x] 1.1 Create `internal/board` model types (`TargetState`, `Task`,
      `Child`, `Column`) and the label/branch constants table — verify with
      a test that pins every factory label string and the
      `foundry/issue-<n>` pattern the dispatcher also uses
- [x] 1.2 Implement the pure child-column projection with the spec's
      precedence (Done > Parked > In review > In progress > Ready > Inbox),
      the ignored-stray-branch rule, and the 20-task Done cap input —
      verify with table tests covering the parked-beats-review and
      claimed-but-unpushed scenarios
- [x] 1.3 Implement the task-identity parser: explicit bindings from a
      root issue's `owner/repo#N` body references (factory-labeled issues
      in configured targets only) plus implicit task-of-one for unbound
      factory issues — verify with fixtures for multi-repo binding collapse,
      lone-issue-as-task, external/unknown references ignored, and a bound
      child excluded from standalone cards
- [x] 1.4 Implement task aggregation (weakest-child column under the
      blocking order with parked override, `Done` only when all children
      are done, `k/m` progress chip) — verify with table tests for every
      aggregation scenario in the spec, including the Done cap input
      ordering — then `go test ./internal/board/` green

## 2. Collectors (execx seam)

- [x] 2.1 Implement per-target collectors (`gh issue list`/`gh pr list`
      with `--json` incl. bodies for bindings and receipts, branch list via
      git) building `TargetState` — verify with tests that swap the execx
      seam, feed fixture JSON, and assert the resulting state
- [x] 2.2 Implement the read-only verb allowlist, verified by a test that
      the allowlist function itself rejects `gh issue edit` and
      `git push` while accepting `list`/`view`/GET `api` — verify
      `go test ./internal/board/` green

## 3. Server, UI, and command

- [x] 3.1 Implement `/api/board` handlers returning one board of tasks
      (identity, title, column, progress, children for the drawer) —
      verify with `httptest` that JSON matches the projection, column order
      follows the spec, and titles are escaped
- [x] 3.2 Author `webui/index.html` (+ vanilla JS/CSS, no build step) with task cards, progress chips, and a drawer breaking a task into its children, untrusted text via `textContent` only, polling no faster than 5s — verify with greps that the bundle contains no engine product name, run-id field, step name, or log path, and `go build` succeeds with the embed
- [x] 3.3 Add the `dashboard` command (default `127.0.0.1:7417`,
      `--port`, prints the URL, no-args → usage + exit 1 without binding,
      non-git guard in the existing style) and wire `board.Commands` as
      the third registry in `cmd/foundry/main.go` — verify with guard-path
      unit tests and a registry test that `dashboard` resolves

## 4. Integration

- [x] 4.1 Add `webui/index.html` to doctor's required files with a restore
      fix; document the board and its task model in README (including the
      explicit no-external-PM note); add the `internal/board` package note
      to AGENTS.md — verify doctor passes with the new line and the
      README/AGENTS greps hit
- [x] 4.2 Run the full suite after a fresh build: `gofmt -l .`, `go vet
      ./...`, `go test -count=1 ./...`, `dagu dry` ×4, `./bin/foundry
      doctor` — plus a live smoke: launch `dashboard` on an alternate port
      against this checkout and `curl /api/board` for HTTP 200 with six
      columns — verify all green

## 5. Release

- [ ] 5.1 Tag `v0.3.0` and verify the release workflow succeeds with four
      platform assets
- [ ] 5.2 Run a fresh install resolving the latest release and verify
      `version` reports `v0.3.0`, doctor passes, `dashboard` with no args
      prints usage and exits non-zero, and `implement --dry` still works

## Workflow follow-up

- Archive the completed changes in dependency order once the maintainer's
  review is satisfied (`port-shell-to-go-binary`, then
  `add-pdd-verification-concepts`, then this change) and verify the specs
  land in `openspec/specs/`.
- Propose `board-actions` when card actions (requeue, unblock) are wanted;
  propose executor-side cross-repo fan-out separately when the factory
  should run multi-repo tasks as one job.

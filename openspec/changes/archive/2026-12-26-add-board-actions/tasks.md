# Tasks

## 1. Server: seam, routes, refusals

- [x] 1.1 Add the spawn seam: `SpawnFunc` in `internal/board`
      (injectable beside `CollectFunc`) plus the minimal `execx.Start`
      wrapper (recorded shared-surface change; AGENTS note), resolving
      the server's own executable — verify unit tests assert exact argv
      (`implement|triage <repo> <n>`), detached/non-blocking behavior,
      and that a refused request calls the seam zero times
- [x] 1.2 Implement `POST /api/board/actions/{requeue,retriage}` with
      the pinned pre-flights (verb/body validation → 400/404;
      configured-target check → 409; requeue back-pressure via one
      read-only `gh pr list --label factory:review` count vs stop-if →
      409) and the `202 {started, command, log}` payload — verify with
      `httptest` through the injected seam: every refusal code, no-spawn
      on each, 202 shape (the back-pressure 409 carrying
      `{backlog, reviewUrl}`), existing read routes and `checkReadOnly`
      tests untouched and green

## 2. Drawer: affordances

- [x] 2.1 Extend the drawer wire types with child `labels` + `prUrl`
      (server side, from state collectors already fetch) and render the
      ask-first presentation: state-keyed ask line above raw evidence
      for parked / needs-info / needs-maintainer children, and the
      `In review` review link with **no** mutating control on that row —
      verify with Vitest browser tests: parked fixture leads with the
      ask and raw reason below, needs-info asks for the answer,
      In-review row has a link and zero request-sending controls,
      non-awaiting children show no ask line; jsdom 15 stays green
- [x] 2.2 Add per-child `requeue`/`retriage` controls (rows not in
      `In review`) with inline confirm/cancel and a result toast (202
      command / 409 reason incl. the back-pressure next step), board
      cards untouched — verify with Vitest browser tests: card renders
      no request-sending control, cancel fires no POST, confirm fires
      exactly one with the right body, 409 toast shows reason + review
      link, poll interval still ≥5000 ms; `pnpm lint`/`fmt:check` stay
      green

## 3. Docs

- [x] 3.1 README: dashboard actions section (two verbs, inline confirm,
      outcomes via the poll, **accepted trust model** — loopback only,
      no auth, single-user machine) + AGENTS board/execx notes — verify
      greps hit and every command named exists

## 4. Verification

- [x] 4.1 Full pass: `gofmt -l .`, `go vet ./...`,
      `go test -count=1 ./...`, `pnpm lint`, `pnpm fmt:check`,
      `pnpm test`, `pnpm test:browser`, `pnpm build` + freshness,
      `mise run verify`, `./bin/foundry doctor`, plus a live smoke on an
      alternate port that exercises ONLY refusal paths (`unknown verb`
      → 404, `unconfigured target` → 409) — an accepted action must
      never be fired in a smoke run; verify every check green

## Workflow follow-up

- Archive after review; order: this change after `add-vitest-browser`
  (browser tests it leans on). Deferred follow-ups per design:
  task-level fan-out, Origin allowlist if the trust tradeoff ever
  bothers, toast deep-link to the dagu run page.

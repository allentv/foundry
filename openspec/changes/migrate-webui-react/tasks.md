# Tasks

## 1. Scaffold the toolchain (beside the live vanilla UI)

- [ ] 1.1 Init the pnpm project in `webui/` (`package.json` with node
      `engines`, `pnpm-lock.yaml` committed, `tsconfig.json`, Vite config
      with `base: './'`, CSS Modules enabled, Radix UI primitives added,
      no CSS framework) — verify `pnpm install && pnpm build` produces
      `webui/dist/index.html` + hashed assets while the vanilla
      `webui/index.html` still serves untouched (`go build` + existing tests
      green)

## 2. Port the board UI

- [ ] 2.1 Build the React components against the pinned `/api/board`
      contract: six-column board in `columns` order, task cards (id, title,
      `k/m` chip only), child drawer (id, repo, column badge, park reasons,
      receipt), fetch-on-load + named ≥5000 ms poll constant, error status
      line — verify with component tests over fixture JSON that every board
      tier field renders and no child data leaks onto a card
- [ ] 2.2 Enforce the trust and vocabulary rules in tests: a
      `<script>`/`onerror=` fixture title renders inert (no execution, no
      injected elements), a grep test fails on any `dangerouslySetInnerHTML`
      usage, and `grep -rinE 'dagu|run.?id|\.log\b|/tmp/' webui/src/` is
      empty — verify `pnpm test` green

## 3. Cutover: embed `dist/`, retire vanilla

- [ ] 3.1 Switch `webui/embed.go` to export the built `dist/` tree
      (`embed.FS`), serve `/` plus asset paths with correct content types
      from the board server, and delete the vanilla `webui/index.html` and
      its single-file serving path (no dual-serve) — verify `go build ./...`
      and the existing `internal/board` server tests green, plus a new test
      that an emitted asset resolves with a 200 and a non-HTML content type
- [ ] 3.2 Swap doctor's required file `webui/index.html` →
      `webui/dist/index.html` (restore fix `git checkout -- webui/dist/index.html`)
      and update its test fixture — verify `go test ./internal/cli/` green

## 4. Freshness and shipping guards

- [ ] 4.1 Add the freshness check (`pnpm build && git diff --exit-code
      webui/dist`) as a CI step on tag and PR builds — verify by deliberately
      editing `webui/src`, running the check (fails), rebuilding (passes)
- [ ] 4.2 Add the release-shipping greps over `webui/dist/`: no external
      URLs (`https?://` asset references), no engine vocabulary — verify
      greps empty on the built bundle

## 5. Docs and verification

- [ ] 5.1 README: frontend dev workflow (`pnpm install`, `pnpm dev`,
      `pnpm build`, freshness rule); AGENTS.md: frontend note (pnpm/Vite
      toolchain is dev-only, dist is committed and regenerated, "no new Go
      dependencies" unchanged) — verify greps hit
- [ ] 5.2 Full verification: `gofmt -l .`, `go vet ./...`,
      `go test -count=1 ./...`, `pnpm build`, freshness check,
      `./bin/foundry doctor`, plus a live smoke (dashboard on an alternate
      port: `/api/board` 200 with six columns, page loads its JS/CSS assets
      with 200s) — verify all green

## Workflow follow-up

- Apply after `add-factory-board` has landed (it is the code being replaced;
  its release `v0.3.0` ships the vanilla UI, this change ships in the next
  version). Archive order stays: `port-shell-to-go-binary` →
  `add-pdd-verification-concepts` → `add-factory-board` → this change.

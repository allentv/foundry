# Tasks

> Sequencing: apply **after** `migrate-webui-react` lands — this change
> edits `webui/package.json`, its sources, and the committed `dist/`.

## 1. Tooling and config

- [x] 1.1 Add pinned `oxlint` + `oxfmt` dev dependencies to
      `webui/package.json` with scripts `lint` (`oxlint`), `fmt`
      (`oxfmt .`), `fmt:check` (`oxfmt --check .`); write
      `webui/.oxlintrc.json` (correctness-focused, ignores `dist` and
      fixtures) and `webui/.oxfmtrc.json` (tabWidth 2, useTabs false,
      singleQuote true, semi false, endOfLine lf) — verify
      `pnpm install` updates only `webui/package.json` +
      `pnpm-lock.yaml` (`git diff go.mod` empty) and both tools run
      (`pnpm lint`, `pnpm fmt:check` execute with the pinned versions)

## 2. Green sources

- [x] 2.1 Run `pnpm fmt` (commit its output) and fix every oxlint finding
      with real fixes or narrow commented rule overrides — verify
      `pnpm lint` and `pnpm fmt:check` exit 0, then `pnpm test` green and
      `pnpm build` + regenerated `webui/dist` committed so
      `git diff --exit-code webui/dist` after a fresh build stays clean

## 3. CI

- [x] 3.1 Add `oxlint` and `oxfmt --check` steps to the `frontend` job of
      `.github/workflows/lint.yml` and the `verify` job of
      `release.yml`, BEFORE the build/freshness steps, reusing the
      existing node 22 / pnpm 12 setup — verify YAML parses, both
      workflows carry identical steps, and existing
      vet/test/golangci-lint/freshness steps are untouched

## 4. Docs

- [x] 4.1 AGENTS.md frontend bullet + README frontend subsection: add
      `pnpm lint`, `pnpm fmt` / `pnpm fmt:check`, state the `webui/`-only
      scope (`extension/index.ts` excluded) — verify greps hit and every
      named script exists in `webui/package.json`

## 5. Verification

- [x] 5.1 Full pass: `pnpm lint`, `pnpm fmt:check`, `pnpm test`,
      `pnpm build` + local freshness proof (edit a `webui/src` file →
      freshness check fails → rebuild → passes), `mise run verify` (Go
      side unaffected), `./bin/foundry doctor` — verify all green

## Workflow follow-up

- Archive after review; order: `migrate-webui-react` →
  `add-frontend-lint`. Reconciling the `extension/index.ts` dialect and
  adding a combined frontend `pnpm verify` remain separate conversations.

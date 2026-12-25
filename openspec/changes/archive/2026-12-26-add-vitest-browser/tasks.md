# Tasks

> Sequencing: apply **after** `add-frontend-lint` (same uncommitted
> `webui/package.json` / `vite.config.ts` surface).

## 1. Tooling and projects split

- [x] 1.1 Add pinned `@vitest/browser-playwright` + `playwright` dev
      dependencies (exact versions) and split `vite.config.ts` into
      `test.projects`: `unit` (jsdom, include `src/**/*.test.{ts,tsx}` —
      identical behavior to today) and `browser` (chromium, headless,
      include `src/**/*.browser.test.tsx`); scripts `test` →
      `vitest --project unit`, `test:browser` → `vitest --project
      browser` — verify `pnpm install` (only package.json + lockfile
      change, `git diff go.mod` empty), `pnpm test` still reports the
      same 15 tests green, and `pnpm exec playwright install chromium`
      + `pnpm test:browser` executes (empty project passing counts as
      running)

## 2. Browser tests

- [x] 2.1 Author `src/**/*.browser.test.tsx` covering only what jsdom
      cannot prove: (a) board renders six columns with real layout
      (bounding-box/computed-style assertions on fixture data), (b) task
      drawer traps focus and closes on Escape through the real event
      pipeline, (c) hostile `<script>`/`onerror` payloads stay inert in a
      real DOM — verify `pnpm test:browser` green headless and
      `pnpm lint` + `pnpm fmt:check` still green (the new files are in
      scope of both)

## 3. CI

- [x] 3.1 Add to the `frontend` job of `lint.yml` and the `verify` job
      of `release.yml`, after `fmt:check` and before `Build webui`: a
      chromium install step (`pnpm exec playwright install chromium`,
      `working-directory: webui`), `pnpm test`, and `pnpm test:browser`
      — verify YAML parses, both workflows carry identical steps, every
      pre-existing step (lint, fmt:check, build, freshness, shipping
      greps, golangci-lint, vet, test) verbatim intact, and note that
      this is the first time any workflow runs `pnpm test`

## 4. Docs

- [x] 4.1 AGENTS frontend bullet + README frontend subsection: the two
      test commands (`pnpm test` = fast jsdom suite, `pnpm test:browser`
      = chromium, needs `pnpm exec playwright install chromium` once)
      and the fact CI now runs both — verify greps hit and every named
      script exists in `webui/package.json`

## 5. Verification

- [x] 5.1 Full pass: `pnpm lint`, `pnpm fmt:check`, `pnpm test`
      (15 green), `pnpm test:browser` (green headless), `pnpm build` +
      freshness `git diff --exit-code webui/dist`, `mise run verify`,
      `./bin/foundry doctor` — verify all green

## Workflow follow-up

- Archive after review; order: `migrate-webui-react` →
  `add-frontend-lint` → `add-vitest-browser`. CI browser-cache and
  `board-actions` interaction coverage are deferred per design.md.

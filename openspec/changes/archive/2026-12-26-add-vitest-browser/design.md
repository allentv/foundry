# Design

## Context

`webui/` tests: vitest 5.1.2, jsdom environment, 4 files / 15 tests
(`src/**/*.test.{ts,tsx}`), all asserting simulated-DOM behavior.
`add-frontend-lint` added oxlint/oxfmt and CI steps (install → lint →
fmt:check → build → freshness → greps); **no workflow runs `pnpm test`**.
The maintainer evaluated Playwright E2E vs Vitest browser mode (session
research, recorded in `add-frontend-lint/design.md` open questions) and
chose browser mode: same files, same runner, one provider added. Current
vitest 5 API (verified on vitest.dev): `@vitest/browser-playwright`
package, `import { playwright } from '@vitest/browser-playwright'`,
`test.browser.{enabled,provider,instances,headless}`, coexistence with a
node/jsdom suite via `test.projects`. See proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- Run the trust-critical and layout-critical assertions in a real
  chromium, headless, deterministically, locally and in CI.
- Keep the everyday loop cheap: `pnpm test` stays jsdom-only, no browser
  download required for unit work.
- Make CI run tests at all — jsdom and browser — on push, PR, and tags.

**Non-Goals:**

- No Playwright *test framework* (no `@playwright/test`, no spec files
  outside vitest) — one runner, one config.
- No cross-browser matrix (chromium only; firefox/webkit later if ever).
- No visual/screenshot regression testing, no a11y audit suite, no
  testing of the committed `dist` bundle (browser mode exercises sources
  through Vite; bundle execution stays covered by the serve smoke).
- No change to freshness/shipping gates or the Go side.

## Decisions

1. **`test.projects` split, one config file.** Project `unit`:
   `environment: 'jsdom'`, existing include `src/**/*.test.{ts,tsx}`,
   unchanged. Project `browser`: `*.browser.test.tsx`, chromium
   instance, `headless: true`. *Why:* explicit includes keep the two
   worlds from bleeding; `pnpm test` maps to `--project unit`,
   `pnpm test:browser` to `--project browser`. *Rejected:* flipping the
   whole suite to browser mode (slower everyday loop, browser required
   for trivial logic tests), a second config file (two sources of truth).
2. **Provider choice: playwright** — the vitest docs' recommendation for
   CI (parallel execution, CDP-based events vs `preview`'s simulated
   events). Pinned exact like every other dev dep; chromium binary
   installed via `pnpm exec playwright install chromium` (documented
   locally, `--with-deps`-style step in CI).
3. **Browser tests are additive and few.** They exist to cover what jsdom
   cannot: (a) board renders six columns with real layout (assert via
   bounding boxes / computed styles, not just DOM presence), (b) drawer
   focus trap + Escape through the real event pipeline, (c) hostile
   markup inert in a real DOM. Everything else stays in jsdom where it
   is fast and deterministic. *Rejected:* porting all 15 tests (double
   maintenance, little new signal).
4. **CI runs both suites** — `pnpm test` then `pnpm test:browser`, after
   `fmt:check`, before `Build webui` (fail fast; tests need no bundle).
   Chromium install step sits with them in the `frontend`/`verify` jobs.
   Browser download cost accepted (~seconds with pnpm store, ~30s cold);
   caching the playwright browser dir is a follow-up if CI time stings.
5. **`pnpm test` keeps meaning "fast tests".** CI runs it explicitly;
   devs keep the instant loop. The AGENTS verify block's raw `go test`
   remains the Go gate — frontend test commands are documented in the
   frontend section only, not added to `mise run verify` (Go task set
   frozen by its own change).

## Risks / Trade-offs

- [CI time grows (chromium download per run)] → accepted for now;
  follow-up = actions/cache on the playwright browser dir keyed by
  playwright version if it stings.
- [Headless chromium flakiness (timing, focus)] → tests assert
  deterministic conditions (waitFor on rendered state, no arbitrary
  sleeps); if flake appears, retry policy belongs in vitest config, not
  in test code.
- [Local dev without chromium] → `pnpm test` never needs it;
  `test:browser` fails with playwright's own install hint; docs state the
  one-liner.
- [Projects config changes vitest semantics for existing tests] → the
  unit project reproduces today's exact settings (jsdom, same include);
  `pnpm test` output must show the same 15 tests before/after.
- [Second test world drifts from the first] → browser tests import the
  same fixtures/types; scope stays small by decision #3.

## Migration Plan

1. Deps + projects config; verify jsdom suite unchanged (15 tests) and
   browser project launches chromium headless.
2. Author the browser tests (layout, drawer keyboard, trust-in-real-DOM);
   green headless locally.
3. CI: test steps in both workflows (+ chromium install).
4. Docs; full verification incl. freshness (untouched) and Go gates.

**Rollback:** remove deps/config/steps — jsdom suite and everything else
is untouched underneath.

## Open Questions

- Browser cache in CI: add `actions/cache` for
  `~/.cache/ms-playwright` when measured CI time justifies it.
- Should the eventual `board-actions` change extend browser coverage to
  interaction flows (it is the change that makes E2E-style tests earn
  their keep)? Decide there, not here.

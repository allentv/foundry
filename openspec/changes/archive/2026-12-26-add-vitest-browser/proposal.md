# Proposal

## Why

The webui's 15 tests all run in **jsdom** — a simulated DOM with no
layout engine, no real rendering, and no real event/keyboard plumbing.
That covers component logic and trust semantics but not the layer users
actually experience: real rendering (CSS Modules, six-column layout),
real focus behavior (Radix drawer trap/Escape), and real browser event
handling. The maintainer has chosen **Vitest browser mode** (over a
separate Playwright E2E suite) as the middle path: same test files, same
runner, same config — only a real browser underneath. This change also
closes a gap found while scoping it: **CI never runs `pnpm test` at all**
(only lint/fmt/build/freshness), so even the jsdom suite is local-only
today.

## What Changes

- Add **`@vitest/browser-playwright` + `playwright`** as pinned dev
  dependencies (`webui/package.json`, exact versions, lockfile-committed)
  and split `vite.config.ts` into vitest **projects**: the existing
  jsdom unit suite (unchanged files/convention) and a new browser project
  (chromium, headless) with its own `*.browser.test.tsx` include pattern.
- Scripts: `test` keeps running the fast jsdom suite only (no browser
  required for everyday work); new **`test:browser`** runs the browser
  project (`vitest --project browser`). First browser run needs
  `pnpm exec playwright install chromium` locally — documented.
- **New browser tests** (small, purposeful — only what jsdom cannot
  prove): real board rendering with layout assertions, drawer
  focus/keyboard behavior through a real event pipeline, and the trust
  payload checked against a real DOM.
- **CI closes the test gap**: both workflows gain `pnpm test` (jsdom) and
  `pnpm test:browser` (chromium via `playwright install chromium`) steps —
  so for the first time, tests gate pushes, PRs, and tag builds.
- Docs: AGENTS frontend bullet + README gain the two test commands and
  the one-time chromium install line.

## Capabilities

### New Capabilities

(none — pure tooling; `.openspec.yaml` declares `skip_specs: true`)

### Modified Capabilities

(none)

## Impact

- **New**: browser project config, `*.browser.test.tsx` files, two dev
  dependencies, CI test steps (with a chromium download per CI run).
- **Touched**: `webui/vite.config.ts`, `webui/package.json` (scripts +
  deps), lockfile, AGENTS.md, README.md, both workflows.
- **Untouched**: `go.mod`, Go sources, the committed `webui/dist`
  (tests never touch the bundle — freshness gate unaffected), existing
  jsdom tests (they keep running as-is), specs.
- **Depends on**: `add-frontend-lint` landing first (same
  `webui/package.json`/config surface, uncommitted work in flight).

# Proposal

## Why

The webui (React/TypeScript, landed by `migrate-webui-react`) currently has
**no linter and no formatter** — the `pnpm` scripts are only
`dev`/`build`/`test` (tsc + vite + vitest). Style is normalized by nothing
beyond `.editorconfig`, quote/semicolon dialect is free to drift between
files, and correctness-class issues that tsc misses (unsafe hooks usage,
floating promises, useless comparisons) reach review unrestrained. The Go
side already has this gate (`golangci-lint`, pinned, in CI); the frontend
should have the equivalent with the same discipline: **oxlint** for
findings and **oxfmt** for formatting, both pinned, both in CI.

## What Changes

- Add **`oxlint`** and **`oxfmt`** as pinned dev dependencies in
  `webui/package.json` (frontend-only; `go.mod` untouched) with two new
  scripts: `pnpm lint` (oxlint over `webui/src`) and `pnpm fmt` /
  `pnpm fmt:check` (oxfmt write / verify).
- **Config committed next to the code it governs**: `webui/.oxlintrc.json`
  (correctness-focused rule set, `dist`/`node_modules` ignored) and
  `webui/.oxfmtrc.json` tuned to the tree's existing dialect — 2-space
  indent, single quotes, no semicolons, LF — so the first format pass is a
  no-op or near-no-op, not a rewrite.
- **CI**: the `frontend` job of `lint.yml` and the `verify` job of
  `release.yml` gain `oxlint` and `oxfmt --check` steps (same node 22 /
  pnpm 12 pins as the freshness step).
- **Docs**: AGENTS.md frontend bullet and README frontend subsection gain
  the two commands; scope stated — these tools cover `webui/` only
  (`extension/index.ts` is a separate, intentionally uncovered surface).
- Existing sources formatted and lint-clean as landed, with `pnpm test`
  and `pnpm build` (and the committed `dist`) still green afterwards.

## Capabilities

### New Capabilities

(none — pure tooling; `.openspec.yaml` declares `skip_specs: true`)

### Modified Capabilities

(none)

## Impact

- **New**: `webui/.oxlintrc.json`, `webui/.oxfmtrc.json`, two dev
  dependencies + lockfile refresh, two CI steps per workflow.
- **Touched**: `webui/package.json` (scripts), possibly small
  behavior-preserving rewrites in `webui/src` (formatter output, lint
  fixes), regenerated `webui/dist`, AGENTS.md, README.md.
- **Untouched**: `go.mod`, Go sources, `internal/board` server contract,
  `/api/board`, specs.
- **Depends on**: `migrate-webui-react` landing first (it owns
  `webui/package.json` and the committed `dist` this change re-lints).

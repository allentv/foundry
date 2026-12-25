# Design

## Context

`migrate-webui-react` established the frontend stack (React + TS + pnpm +
Vite + CSS Modules + Radix; node 22 / pnpm 12 pinned in `.mise.toml`, CI
freshness gate over committed `webui/dist`) with no style tooling beyond
`.editorconfig` — deliberately minimal. The Go mirror of this change is
`add-golangci-lint` (defaults-only, pin-everywhere, fix-don't-exclude),
which sets the house pattern. Tooling facts (verified against oxc.rs
docs): oxlint reads `.oxlintrc.json` (`categories`/`rules`/
`ignorePatterns`) and ignores `node_modules` by default; oxfmt defaults to
`--write`, offers `--check` for CI, reads `.oxfmtrc.json` with
Prettier-compatible options, honors `.gitignore`. See proposal.md for
motivation.

## Goals / Non-Goals

**Goals:**

- Deterministic frontend style (oxfmt) and correctness lint (oxlint),
  same version locally and in CI, zero new Go dependencies.
- First format pass ≈ no-op: config matches the dialect already in
  `webui/src` (scout-verified: 2-space, single quotes, no semicolons).
- Findings fixed, not suppressed; exclusions must be narrow and justified.

**Non-Goals:**

- No prettier/biome (oxfmt replaces them; no competing formatters).
- No lint/format of `extension/index.ts`, `dagu/`, or docs — different
  surfaces with their own conventions; stated explicitly in docs.
- No `mise` task additions (frontend commands stay `pnpm` scripts; the Go
  `verify` task is untouched).
- No type-aware linting beyond what oxlint does natively; no eslint
  plugin ecosystem bridge.

## Decisions

1. **oxlint + oxfmt as pinned `devDependencies` in `webui/package.json`**
   (exact versions, lockfile-committed), never global installs. *Why:*
   same reproducibility rule as every other pin in this repo (golangci
   2.16.0, node 22, pnpm 12); CI installs from the lockfile with
   `--frozen-lockfile`.
2. **Config lives in `webui/` next to the sources** — `.oxlintrc.json`
   with `$schema` from `node_modules`, correctness-focused categories
   (`correctness: error`; style/complexity categories left off — oxfmt
   owns style, and opinionated complexity rules fight a small codebase),
   `ignorePatterns` covering `dist` and fixtures. `.oxfmtrc.json` pins
   `tabWidth: 2`, `useTabs: false`, `singleQuote: true`, `semi: false`,
   `endOfLine: "lf"` — matching the tree so formatting is convergent, not
   disruptive. *Rejected:* one repo-root config (would impose frontend
   conventions on Go/shell paths and confuse tool discovery).
3. **Scripts**: `lint` = `oxlint`, `fmt` = `oxfmt .` (write),
   `fmt:check` = `oxfmt --check .`. *Why:* names mirror the Go task
   vocabulary (`fmt`, `lint`); CI uses the `--check` form so it never
   mutates.
4. **CI placement**: `oxlint` + `oxfmt --check` run in the `frontend` job
   of `lint.yml` (push/PR) and the `verify` job of `release.yml` (tags),
   reusing the existing node/pnpm setup — same jobs that enforce
   freshness, so one job owns all frontend gates. Steps run BEFORE the
   build/freshness steps (fail fast on style before spending build time).
5. **Fix, don't suppress**: every oxlint finding gets a real fix or a
   targeted rule override with a comment; oxfmt output is committed
   wholesale (it is the formatter — its opinion is the point). After
   formatting, `pnpm build` re-runs and the regenerated `webui/dist` is
   committed so the freshness gate stays green — format changes and
   bundle changes land together.
6. **Scope statement is part of the contract**: docs say plainly that
   oxlint/oxfmt cover `webui/` only. The two TS dialects in this repo
   (`extension/index.ts` vs `webui/src`) stay as they are — reconciling
   them is a separate conversation, not a side effect.

## Risks / Trade-offs

- [First format pass rewrites freshly written React code] → config tuned
  to the existing dialect keeps churn near zero; whatever remains is
  mechanical and reviewed in one commit; tests + build re-run after.
- [oxfmt is newer/less battle-tested than Prettier] → accepted: it is the
  oxc project's formatter, matches the dialect, and `--check` mode means
  CI never trusts it to mutate; swapping config later is cheap.
- [Version drift local vs CI] → exact pins + lockfile + `--frozen-lockfile`
  (the `check-pins` pattern exists for Go-side pins; frontend pins are
  enforced by the lockfile itself).
- [Rule churn across oxlint releases] → pinned version = stable rule set;
  upgrades are deliberate PRs that must keep `pnpm lint` green.
- [Freshness gate vs formatting] → format-then-rebuild ordering in the
  same change; CI would catch a stale dist regardless.

## Migration Plan

1. Pin deps + write configs; first `pnpm lint` / `pnpm fmt:check` runs
   (inventory findings).
2. Format, fix lint findings, rebuild `pnpm build`, commit regenerated
   `dist`; tests stay green.
3. CI steps (lint.yml frontend job, release.yml verify job).
4. Docs (AGENTS frontend bullet, README frontend subsection).
5. Full verification incl. the local freshness fail/pass proof.

**Rollback:** remove the two deps, configs, scripts, and CI steps —
sources revert mechanically via `git checkout webui/src webui/dist`.

## Open Questions

- Should `pnpm lint`/`fmt:check` eventually join a single `pnpm verify`
  frontend gate mirroring `mise run verify`? Deferred until the command
  set settles; today `mise verify` owns Go, `pnpm` owns frontend.
- Browser-level tests: none today (vitest runs in jsdom; serving is
  covered by the curl smoke). Playwright E2E and Vitest browser mode are
  both deferred — revisit when `board-actions` adds real interactions or
  a bundle-runtime regression ever reaches the tree; a real-browser smoke
  is the cheap first step if that happens.

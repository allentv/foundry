# Proposal

## Why

The factory board UI shipped by `add-factory-board` is a single vanilla
`webui/index.html` — the right call for a six-column read-only board, but the
maintainer has pinned **React + TypeScript + pnpm + Vite + CSS Modules +
native CSS + Radix UI primitives** as the stack for all future board UI work
(Tailwind CSS v4 and Shadcn/ui were considered and dropped — recorded in
`add-factory-board` design decision #5), and card actions (`board-actions`)
plus richer disclosure will outgrow hand-rolled DOM. Migrating while the UI is
still one page is the cheapest moment to do it.

## What Changes

- Replace the vanilla bundle with a Vite-built **React + TypeScript** app
  living in `webui/` (`src/`, `package.json`, `pnpm-lock.yaml`, `vite.config.ts`),
  styled with **CSS Modules + native CSS** and built on headless **Radix
  UI** primitives (dependencies, not generated source).
- Build output goes to `webui/dist/` and is **committed**; `go:embed` serves
  `webui/dist/index.html` (one binary still ships the UI — the binding
  constraint from `add-factory-board` decision #5).
- **Freshness guard**: a check (CI + doctor-visible) that `dist/` matches
  source — `pnpm build && git diff --exit-code webui/dist` — so a stale
  embedded UI can never ship.
- Doctor required-files update (`webui/dist/index.html`), README developer
  notes (pnpm install/build/dev), AGENTS.md note (frontend toolchain is
  dev-only; the "no new Go dependencies" rule is untouched).
- **No behavior change**: identical `/api/board` JSON contract, same six
  columns, cards, progress chips, and child drawer; React's automatic output
  encoding replaces manual `textContent` handling (still no
  `dangerouslySetInnerHTML`); polling stays ≥5s; engine-invisible vocabulary
  rule unchanged; the `dashboard` command surface is untouched.
- **BREAKING (developer workflow only):** source checkouts without
  `webui/dist/` no longer exist as a valid state — contributors run `pnpm
  install && pnpm build` after touching `webui/src/`. Runtime users are
  unaffected: the binary still embeds everything.

## Capabilities

### New Capabilities

(none — frontend delivery is part of the board's existing contract)

### Modified Capabilities

- `factory-board`: adds requirements for frontend build/embedded delivery
  (dist committed and fresh, dev toolchain never ships, parity of the
  board/drawer tiers and the read-only/engine-invisible rules under the new
  stack).

## Impact

- **Rewritten**: `webui/` (vanilla `index.html` → React project +
  committed `dist/`); `webui/embed.go` embed target.
- **Touched lightly**: doctor required files + test, README (dev section),
  AGENTS.md (frontend note), release workflow (dist freshness check).
- **Untouched**: `internal/board` (server, projection, collectors),
  `/api/board` schema, `dashboard` command, `go.mod` (still zero new Go
  dependencies).
- **Dependencies added**: frontend-only, dev-time (pnpm): vite, react,
  typescript, @radix-ui/* primitives. None ship.

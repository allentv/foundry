# Design

## Context

`add-factory-board` shipped the dashboard as a single vanilla
`webui/index.html` embedded via `go:embed` — deliberately, as decision #5
rejected a SPA toolchain for the initial read-only board. The maintainer has
since pinned the future stack (React + TypeScript + pnpm + Vite + CSS
Modules + native CSS + Radix UI primitives — Tailwind and Shadcn/ui were
considered and dropped) and clarified the real constraint: *the built output must
land in the Go binary* — not "no framework ever". The server contract
(`/api/board`, six columns, drawer payload) is stable and untouched by this
change. Constraints that hold regardless: zero new Go dependencies, no
frontend toolchain needed to build or run the binary, doctor guards embedded
files, engine-invisible and read-only rules unchanged. See proposal.md for
motivation; `specs/factory-board/` is the contract.

## Goals / Non-Goals

**Goals:**

- Same board behavior (columns, cards, chips, drawer, cadence, trust rules)
  rebuilt in React + TypeScript with CSS Modules + native CSS and Radix UI
  primitives, built by Vite
  through pnpm.
- One binary still ships the UI: `go:embed` consumes committed
  `webui/dist/`; `go build` works on machines with no node/pnpm.
- Mechanical proof that shipped output == source (freshness check) and that
  nothing external or engine-derived enters the bundle (greps/tests).

**Non-Goals:**

- No new UI features — card actions stay in the separate `board-actions`
  change; no layout redesign, no new disclosure tier.
- No server/API changes: `/api/board` schema, `dashboard` flags, and
  `internal/board` are untouched.
- No npm/pnpm at Go build time or in the release binary path; no SSR; no
  auth; no backend for the frontend.
- Not required for the current `v0.3.0` release of `add-factory-board`.

## Decisions

1. **Committed `webui/dist/` + freshness check** (not CI-built-only).
   *Why:* `go build` and released binaries stay reproducible from a bare
   checkout; bisecting a UI regression works at the dist level; contributors
   without node can still build foundry. The check — `pnpm build && git diff
   --exit-code webui/dist` in CI — makes staleness impossible to merge.
   *Rejected:* CI-assembles dist (local `go build` breaks without pnpm, and
   `go:embed` failing on a clean clone is a worse developer experience);
   build-on-demand at runtime (never: binary must run offline).
2. **Embed moves to `webui/dist` as a file system, not one byte slice.**
   Vite emits hashed asset files, so `embed.go` exports the dist tree
   (`embed.FS`) and the server routes `/` and asset paths from it. The
   vanilla single-file serving path dies with the vanilla file — no shim.
3. **Vite `base: './'`** so the page resolves its assets relative to `/`
   under any port — everything same-origin on `127.0.0.1`.
4. **CSS Modules + native CSS for styling; Radix UI primitives for
   behavior.** Styling is co-located `*.module.css` per component using
   native CSS (custom properties for tokens, no CSS framework, no
   `@tailwindcss/vite`); interactive behavior (dialog/drawer focus trap,
   keyboard handling, overlays) comes from headless Radix primitives — the
   layer Shadcn/ui would have wrapped — owned as normal dependencies with
   no styling opinions of their own. Rejected: keeping Shadcn/ui (it ships
   Tailwind class strings, so it cannot exist without Tailwind); tailwind
   itself (maintainer chose native CSS). Lockfile committed; node ≥ 20
   declared in `package.json` `engines`.
5. **React's automatic output encoding is the text-safety mechanism**;
   `dangerouslySetInnerHTML` is banned repo-wide for board content by a grep
   test (the spec's "markup never executes" scenario). Untrusted fields are
   typed into components exactly as the vanilla `textContent` rule did.
6. **Poll interval is a named constant (`≥ 5000 ms`)** asserted by the
   client test — the spec now pins cadence, not just design taste.
7. **Doctor requires `webui/dist/index.html` (replacing
   `webui/index.html`)**; freshness is a CI/dev check, not a doctor check —
   doctor runs on machines that may lack pnpm, so it verifies existence,
   never rebuilds. Restore fix stays `git checkout -- webui/dist/…`.
8. **Engine-invisibility greps run against `webui/src` AND `webui/dist`**
   — minified output is what ships, so that is what gets scanned.

## Risks / Trade-offs

- [dist merge conflicts on hot UI edits] → rare and mechanical: re-run
  `pnpm build`; the freshness check tells contributors exactly that.
- [Toolchain churn (Radix / Vite majors)] → lockfile pins
  the working set; upgrades are their own deliberate PRs.
- [Bundle grows vs vanilla (~single file → JS chunk)] → gzipped React shell
  is small and localhost-served; acceptable for a local dashboard. No CDN,
  no fonts — the no-external-requests rule still bounds it.
- [Two sources of truth (src vs dist)] → single mitigation: committed dist
  + CI freshness gate; rejected alternatives are worse (see decision #1).
- [Behavioral drift while porting] → port against fixture JSON from the
  pinned contract; parity checklist lives in the tasks, verified by the
  same live smoke used for the vanilla UI.

## Migration Plan

1. Scaffold the pnpm/Vite project (CSS Modules, Radix) in `webui/` beside the
   vanilla file (both coexist; the server still embeds vanilla).
2. Port the UI to React against `/api/board` fixtures; parity tests.
3. Flip the embed to `dist/`, delete the vanilla `index.html`, adjust the
   serving path — cutover in one commit, no dual-serve period.
4. Guards: doctor required-file swap, freshness script + CI step, engine and
   external-URL greps over `dist/`.
5. Docs (README dev workflow, AGENTS.md frontend note); full verification
   suite + live dashboard smoke.

**Rollback:** purely additive until the embed flip; reverting that one commit
restores the vanilla bundle (kept in git history).

## Open Questions

- Should `webui/dist` be marked `linguist-generated` in `.gitattributes` to
  keep diffs/reviews clean? (Cosmetic; decide at implementation.)
- Long term: does the freshness check graduate from CI into a `foundry`
  subcommand? Deferred — CI covers the merge path today.

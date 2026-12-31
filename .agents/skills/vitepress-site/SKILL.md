---
name: vitepress-site
description: Work on the foundry VitePress docs site (docs/website, root at docs/ via srcDir '..'). Load when adding, moving, renaming, or excluding pages; editing nav/sidebar; changing theme tokens or brand colors; bumping vitepress; debugging build failures (dead links, unresolved imports, missing favicon/logo, YAML frontmatter); or touching the docs CI job.
---

# VitePress docs site (foundry)

The site's structure encodes several non-obvious VitePress/pnpm facts.
Each quirk below was proven by a failing build — re-learning it costs a
build cycle.

## Layout contract

```text
docs/                     # VitePress source dir (srcDir: '..') — markdown stays here
├── index.md              # home page (must live in srcDir: '/')
├── public/               # publicDir — HARDCODED resolve(srcDir, 'public')
├── *.md                  # board, operations, sandbox, walkthrough — consumed in place
├── ui/                   # excluded via srcExclude ['ui/**'] — repo-only working files
└── website/              # project root: machinery only
    ├── package.json      # vitepress exact pin, own lockfile (never go.mod)
    ├── pnpm-workspace.yaml
    ├── .gitignore
    └── .vitepress/
        ├── config.mts
        └── theme/        # theme-without-fonts + brand/{tokens,fonts,base}.css
```

- **No copy/sync step**: pages are read from `docs/` directly. Never
  duplicate markdown into `website/`.
- The landing page must be `docs/index.md` — `srcDir` is the only page
  source; `website/index.md` would never render at `/`.

## Proven quirks

1. **`publicDir` config key does not exist** in VitePress 1.6.4 — it
   hardcodes `resolve(srcDir, 'public')` (verified in dist/node source)
   and silently ignores `publicDir:` in config. With `srcDir: '..'` the
   assets MUST be at `docs/public/`, or favicon/logo vanish from `dist/`
   with no build error (only a live 404 reveals it).
2. **Pages outside the project root don't resolve deps.** Bare imports
   from `docs/*.md` walk up from `docs/` and never reach
   `docs/website/node_modules`. Fix = vue aliases in config's
   `vite.resolve.alias` anchored to `../node_modules/`. Do **not** alias
   `vitepress/*`: the theme (inside the root, resolves normally) needs
   package-exports resolution — aliasing it breaks
   `vitepress/theme-without-fonts` with ENOENT.
3. **pnpm 12 build approval**: trusted build scripts live in
   `pnpm-workspace.yaml` as `allowBuilds: { esbuild: true }`. The older
   `onlyBuiltDependencies:` key and the `pnpm` field in package.json are
   BOTH ignored — install hard-fails `ERR_PNPM_IGNORED_BUILDS` (non-zero
   exit, so CI fails). Approve via `pnpm approve-builds esbuild --yes`.
4. **YAML frontmatter eats colons**: `details: ... FOUNDRY: message ...`
   is a nested-mapping parse error. Quote any frontmatter value
   containing `: ` (contract strings like `FOUNDRY:` always do).
5. **Dead links fail the build** (checker is on by default). Links that
   point outside the source dir (`../README.md`) must become absolute
   GitHub URLs (`https://github.com/allentv/foundry/blob/main/…`).
   Internal links are extensionless and base-prefixed at render time
   (`link: /board`, `href: '/foundry/favicon.svg'` in `head`).
6. **`check-pins` reads the FIRST `version:` line of lint.yml** as the
   golangci-lint pin — the `docs` job must stay after the `lint` job
   (comment in the workflow says so; don't reorder).

## Theme rules (Ember brand)

- **One sheet**: `theme/brand/tokens.css` defines every color once
  (`:root` light + `.dark`), reusing webui's discipline. Docs vars are
  `--fg/--muted/--border/--surface/--accent/--success/--warning/--error`
  plus series `--c1..--c6` (the board's six lane hues). VitePress chrome
  follows via `--vp-c-*: var(--…)` aliases. **No hex literals outside
  the sheet**; assets are SVG-only (`currentColor`, no generated images).
- Fonts are the system stack via `vitepress/theme-without-fonts` —
  zero font files, zero external requests (site promise). Adding a font
  file violates a documented commitment, not just taste.
- `webui/src/styles/tokens.css` shares hex values and the one-sheet rule
  but NOT variable names (`--bg/--panel/--ink` ≠ `--surface/--fg`) and
  must never be imported (it carries base HTML styles).

## Gates

```sh
mise run docs-build          # pnpm --dir docs/website run build — dead links fail it
mise run docs-dev            # http://localhost:5173/foundry/
pnpm --dir docs/website exec vitepress preview   # serves dist at :4173/foundry/
```

CI: `lint.yml` → `docs` job = `pnpm install --frozen-lockfile` +
`pnpm build` in `docs/website`. Unlike `webui/dist`, docs output is
**never committed** — nothing embeds it; CI builds it.

## Adding a page

1. Put the `.md` under `docs/` (not `website/`); H1 first line;
   frontmatter `description` on every page.
2. Add it to `themeConfig.nav` and `sidebar` in
   `website/.vitepress/config.mts` (unlisted pages still build — they
   just have no nav entry).
3. Working/internal docs belong in `srcExclude` (pattern: `ui/**`).
4. Run `mise run docs-build`.
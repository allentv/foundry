import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitepress'

// Pages live outside the project root (srcDir: '..'), so their bare imports
// walk up from docs/ and never reach docs/website/node_modules. Anchor vue
// (the one bare specifier page modules pull in) to the website's own tree.
// The theme sits inside the root and resolves normally — no alias for it.
const nm = (sub: string) =>
  fileURLToPath(new URL(`../node_modules/${sub}`, import.meta.url))

export default defineConfig({
  title: 'foundry',
  description: 'A local-first software factory built for the omp harness',
  // GitHub Pages project site: https://allentv.github.io/foundry/
  base: '/foundry/',
  lastUpdated: true,
  appearance: true,
  sitemap: { hostname: 'https://allentv.github.io/foundry/' },
  // Machinery lives in docs/website/; markdown stays in place at docs/ and
  // is consumed directly (no copy step). Working files stay repo-only.
  srcDir: '..',
  srcExclude: ['ui/**', 'website/**'],
  // VitePress 1.6.4 hardcodes publicDir = resolve(srcDir, 'public') and
  // ignores any `publicDir` config key — so the assets live in docs/public/,
  // not docs/website/public/.
  head: [
    [
      'link',
      {
        rel: 'icon',
        type: 'image/svg+xml',
        href: '/foundry/favicon.svg',
      },
    ],
  ],
  vite: {
    resolve: {
      alias: [
        { find: /^vue$/, replacement: nm('vue') },
        { find: /^vue\/(.*)$/, replacement: nm('vue/') + '$1' },
      ],
    },
  },
  themeConfig: {
    logo: '/logo.svg',
    nav: [
      {
        text: 'Guide',
        items: [
          { text: 'Dashboard / task board', link: '/board' },
          { text: 'Operating foundry', link: '/operations' },
          { text: 'Walkthrough: one feature end-to-end', link: '/go-microservice-walkthrough' },
          { text: 'Sandbox', link: '/sandbox' },
        ],
      },
      { text: 'GitHub', link: 'https://github.com/allentv/foundry' },
    ],
    sidebar: [
      {
        text: 'Operating',
        items: [
          { text: 'Dashboard / task board', link: '/board' },
          { text: 'Operating foundry', link: '/operations' },
          { text: 'Walkthrough: one feature end-to-end', link: '/go-microservice-walkthrough' },
          { text: 'Sandbox (end-to-end)', link: '/sandbox' },
        ],
      },
    ],
    search: { provider: 'local' },
    socialLinks: [
      { icon: 'github', link: 'https://github.com/allentv/foundry' },
    ],
    editLink: {
      pattern: 'https://github.com/allentv/foundry/edit/main/docs/:path',
      text: 'Edit this page on GitHub',
    },
    footer: {
      message: 'Contracts live in openspec/specs — the repo is the source of truth.',
    },
  },
})
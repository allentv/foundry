import type { Board, FSListing, Task } from '../types'

// Relative timestamps computed once at module load so ages rendered via
// formatAge stay stable within a test run (F2/F34/F86 wire fields).
const ago = (days: number) => new Date(Date.now() - days * 864e5).toISOString()

// A picker listing: one plain folder, one checkout with a derived slug,
// one checkout without a usable origin, and a hostile name that must
// render as text.
export const fixtureListing: FSListing = {
  path: '/home/dev',
  truncated: false,
  entries: [
    { name: 'notes', dir: true, checkout: false, slug: null },
    { name: 'api', dir: true, checkout: true, slug: 'acme/api' },
    { name: 'orphan', dir: true, checkout: true, slug: null },
    { name: '<img onerror=alert(1)>', dir: true, checkout: false, slug: null },
  ],
}

// Fixture matching the pinned /api/board wire contract: six columns in
// display order, tasks across columns (In review left empty for the empty
// state), hostile untrusted titles for the rendering-trust tests, and
// drawer children whose fields must never leak onto a card.
export const fixtureBoard: Board = {
  columns: ['Parked', 'Inbox', 'Ready', 'In progress', 'In review', 'Done'],
  targets: ['acme/api', 'acme/web'],
  tasks: [
    {
      id: 'acme/api#7',
      title: 'Waiting on a human',
      column: 'Parked',
      progress: { done: 0, total: 1 },
      createdAt: ago(6),
      children: [],
    },
    {
      id: 'acme/api#10',
      title: 'Ship <script>alert(1)</script> checkout',
      column: 'Inbox',
      progress: { done: 0, total: 2 },
      createdAt: ago(4),
      children: [
        {
          id: '#22',
          repo: 'acme/web',
          title: 'Checkout step',
          column: 'Ready',
          parkReasons: [],
          receipt: '',
          labels: ['factory:ready'],
          prUrl: '',
        },
        {
          id: '#7',
          repo: 'acme/api',
          title: 'Human gate',
          column: 'Parked',
          parkReasons: ['needs a human decision'],
          parkedAt: ago(2),
          receipt: 'approved 2026-12-20',
          labels: ['factory:needs-human'],
          prUrl: '',
        },
      ],
    },
    {
      id: 'acme/api#11',
      title: 'Triage the new issue',
      column: 'Inbox',
      progress: { done: 0, total: 1 },
      createdAt: ago(1),
      children: [],
    },
    {
      id: 'acme/web#1',
      title: 'Draft the API spec',
      column: 'Ready',
      progress: { done: 0, total: 1 },
      createdAt: ago(3),
      children: [],
    },
    {
      id: 'acme/web#2',
      title: 'Wire the router',
      column: 'In progress',
      progress: { done: 1, total: 3 },
      createdAt: ago(5),
      children: [],
    },
    {
      id: 'acme/api#3',
      title: 'Merged feature',
      column: 'Done',
      progress: { done: 1, total: 1 },
      createdAt: ago(9),
      children: [],
    },
  ],
}

// Hostile board: titles and drawer fields carry markup and attribute
// payloads that must render as inert text.
export const hostileBoard: Board = {
  columns: ['Parked', 'Inbox', 'Ready', 'In progress', 'In review', 'Done'],
  targets: ['evil/repo'],
  tasks: [
    {
      id: 'evil/repo#1',
      title: '<script>window.__pwned = true</script>',
      column: 'Inbox',
      progress: { done: 0, total: 1 },
      createdAt: ago(3),
      children: [
        {
          id: '#9',
          repo: 'evil/repo',
          title: 'Risky child',
          column: 'Parked',
          parkReasons: ['<img src=x onerror="window.__pwned = true">'],
          parkedAt: ago(1),
          receipt: '<iframe src=evil.example>',
          labels: ['factory:needs-human'],
          prUrl: '',
        },
      ],
    },
  ],
}

// The fixture task the drawer tests open.
export const drawerTask: Task = fixtureBoard.tasks[1]

// One child per drawer-action state: a plain ready child (no ask), the two
// label-keyed asks, and an In-review child that offers only its PR link.
// Kept out of fixtureBoard so the board-tier counts and empty states stay
// pinned by the existing tests.
export const actionsTask: Task = {
  id: 'acme/api#10',
  title: 'Waiting on a human',
  column: 'Inbox',
  progress: { done: 0, total: 4 },
  createdAt: ago(4),
  children: [
    {
      id: '#22',
      repo: 'acme/web',
      title: 'Checkout step',
      column: 'Ready',
      parkReasons: [],
      receipt: '',
      labels: ['factory:ready'],
      prUrl: '',
    },
    {
      id: '#31',
      repo: 'acme/api',
      title: 'Untested reproduction',
      column: 'Inbox',
      parkReasons: [],
      receipt: 'Is this still reproducible on main?',
      labels: ['factory:needs-info'],
      prUrl: '',
    },
    {
      id: '#33',
      repo: 'acme/api',
      title: 'Flagged upgrade',
      column: 'Inbox',
      parkReasons: [],
      receipt: 'Confirm the report or reproduce it.',
      labels: ['factory:needs-maintainer'],
      prUrl: '',
    },
    {
      id: '#40',
      repo: 'acme/web',
      title: 'Review-ready change',
      column: 'In review',
      parkReasons: [],
      receipt: 'draft PR open',
      labels: ['factory:review'],
      prOpenedAt: ago(2),
      prUrl: 'https://github.com/acme/web/pull/40',
    },
  ],
}

// The Review screen's board: an in-review child per configured repo. The
// second child's pull-request number deliberately differs from its issue
// id, pinning that the review action target comes from the PR URL.
export const reviewBoard: Board = {
  ...fixtureBoard,
  tasks: [
    actionsTask,
    {
      id: 'acme/api#12',
      title: 'Split the parser',
      column: 'Inbox',
      progress: { done: 0, total: 1 },
      createdAt: ago(2),
      children: [
        {
          id: '#33',
          repo: 'acme/api',
          title: 'Parser split',
          column: 'In review',
          parkReasons: [],
          receipt: '',
          labels: ['factory:review'],
          prOpenedAt: ago(1),
          prUrl: 'https://github.com/acme/api/pull/51',
        },
      ],
    },
  ],
}

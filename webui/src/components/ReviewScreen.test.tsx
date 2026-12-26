import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ReviewScreen } from './ReviewScreen'
import { fixtureBoard, reviewBoard } from '../fixtures/board'
import type { Board, Child } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

// Accepted202 mirrors the wire's 202 start payload the mock answers with.
interface Accepted202 {
  ok: boolean
  status: number
  json: () => Promise<{ started: boolean; command: string; log: string }>
}

const ok202 = (n: number): Accepted202 => ({
  ok: true,
  status: 202,
  json: async () => ({ started: true, command: `review ${n}`, log: runLog(n) }),
})

const ago = (days: number) => new Date(Date.now() - days * 864e5).toISOString()

function rowFor(target: string): HTMLElement {
  const row = screen.getByText(target).closest('li')
  if (!row) {
    throw new Error(`no review row for ${target}`)
  }
  return row
}

function listenForNavigate(): unknown[] {
  const seen: unknown[] = []
  window.addEventListener('foundry:navigate', (event) => {
    seen.push((event as CustomEvent).detail)
  })
  return seen
}

// A board with a single in-review child, so tests can shape its fields
// (timestamps, labels) without touching the shared fixtures.
function inReviewBoard(child: Partial<Child>): Board {
  return {
    columns: ['Parked', 'Inbox', 'Ready', 'In progress', 'In review', 'Done'],
    targets: ['acme/api'],
    tasks: [
      {
        id: 'acme/api#12',
        title: 'Split the parser',
        column: 'In review',
        progress: { done: 0, total: 1 },
        children: [
          {
            id: '#33',
            repo: 'acme/api',
            title: 'Parser split',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: ['factory-approved', 'factory:review'],
            prUrl: 'https://github.com/acme/api/pull/51',
            ...child,
          },
        ],
      },
    ],
  }
}

it('names the verbs apart, opens PRs in a new tab, and sorts by repo then PR number', () => {
  render(<ReviewScreen board={reviewBoard} />)

  // F97: acme/api before acme/web even though its task comes second.
  const rows = screen.getAllByRole('listitem')
  expect(rows.map((row) => row.getAttribute('data-target'))).toEqual(['acme/api#51', 'acme/web#40'])

  for (const [target, href] of [
    ['acme/api#51', 'https://github.com/acme/api/pull/51'],
    ['acme/web#40', 'https://github.com/acme/web/pull/40'],
  ]) {
    const row = rowFor(target)
    // F82: the link carries the open verb; the button carries Run review.
    const link = within(row).getByRole('link', { name: 'Open pull request' })
    expect(link.getAttribute('href')).toBe(href)
    // F88: a new tab, so Back doesn't land on the board.
    expect(link.getAttribute('target')).toBe('_blank')
    expect(link.getAttribute('rel')).toBe('noreferrer')
    expect(within(row).getByRole('button', { name: 'Run review' })).not.toBeNull()
  }

  // The row and action target come from the PR URL — the issue id of the
  // second child never renders.
  expect(screen.queryByText('acme/api#33')).toBeNull()

  // F94: the queue size; F91: the actor split; F98: what the verb does
  // and where the verdict lands.
  expect(screen.getByText('2 pull requests awaiting review.')).not.toBeNull()
  expect(screen.getByText('omp reviews the PR; you merge on GitHub.')).not.toBeNull()
  expect(screen.getByText(/Run review asks omp to review the pull request/)).not.toBeNull()

  // F82: no bare "Review" control anywhere on the screen.
  expect(screen.queryByRole('button', { name: 'Review' })).toBeNull()
})

it('explains the empty queue and offers the board as a way out (F85)', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={fixtureBoard} />)
  expect(
    screen.getByText('Nothing awaiting review. Children arrive here when a task opens a draft PR.'),
  ).not.toBeNull()
  expect(screen.queryByText('The review queue is empty.')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Run review' })).toBeNull()
  expect(screen.queryByText(/pull requests awaiting review/)).toBeNull()

  const seen = listenForNavigate()
  fireEvent.click(screen.getByRole('button', { name: 'Open the board' }))
  expect(seen).toEqual(['board'])
  // Navigation costs no request.
  expect(fetchMock).not.toHaveBeenCalled()
})

it('never calls a null board empty: loading first, then an honest failure (F83)', async () => {
  vi.useFakeTimers()

  const { rerender } = render(<ReviewScreen board={null} />)
  expect(screen.getByText('Loading the review queue…')).not.toBeNull()
  expect(screen.queryByText('The review queue is empty.')).toBeNull()
  expect(screen.queryByText(/Nothing awaiting review/)).toBeNull()

  // One poll cycle without data and the screen says so — still never
  // "empty".
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5000)
  })
  expect(screen.getByText(/Couldn't load the review queue/)).not.toBeNull()
  expect(screen.queryByText('The review queue is empty.')).toBeNull()

  // Data arriving clears the failure and shows the real state.
  rerender(<ReviewScreen board={fixtureBoard} />)
  expect(screen.queryByText(/Couldn't load the review queue/)).toBeNull()
  expect(screen.getByText(/Nothing awaiting review/)).not.toBeNull()
})

it('shows the full evidence line: parent, PR age, gate dots (F86)', () => {
  render(<ReviewScreen board={inReviewBoard({ prOpenedAt: ago(2) })} />)
  const row = rowFor('acme/api#51')

  // Parent: title + id from board data; clicking routes to the board —
  // the drawer's selector is App state this screen cannot reach.
  const parent = within(row).getByRole('button', {
    name: 'Split the parser (acme/api#12)',
  })
  const seen = listenForNavigate()
  fireEvent.click(parent)
  expect(seen).toEqual(['board'])

  expect(row.textContent).toContain('opened 2d')

  const gates = within(row).getByRole('img', { name: 'gates: pass, review' })
  expect(gates.querySelectorAll('[data-gate="pass"]')).toHaveLength(1)
  expect(gates.querySelectorAll('[data-gate="review"]')).toHaveLength(1)
})

it('omits the age cue when the wire carries no timestamp (F86)', () => {
  render(<ReviewScreen board={inReviewBoard({ prOpenedAt: undefined })} />)
  const row = rowFor('acme/api#51')
  expect(row.textContent).not.toContain('opened')
  // The rest of the line still renders.
  expect(within(row).getByRole('img', { name: 'gates: pass, review' })).not.toBeNull()
})

it('cancelling the inline confirmation sends no request and restores focus (F87)', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  const row = rowFor('acme/web#40')
  fireEvent.click(within(row).getByRole('button', { name: 'Run review' }))
  expect(within(row).getByText('Run review for acme/web#40?')).not.toBeNull()

  fireEvent.click(within(row).getByRole('button', { name: 'Cancel' }))
  expect(fetchMock).not.toHaveBeenCalled()
  const run = within(row).getByRole('button', { name: 'Run review' })
  expect(document.activeElement).toBe(run)
})

it('announces the confirm as an alertdialog, focuses Confirm, Esc cancels (F87)', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  const row = rowFor('acme/web#40')
  fireEvent.click(within(row).getByRole('button', { name: 'Run review' }))

  const dialog = within(row).getByRole('alertdialog', {
    name: 'Run review for acme/web#40?',
  })
  const confirm = within(dialog).getByRole('button', { name: 'Confirm' })
  expect(document.activeElement).toBe(confirm)

  fireEvent.keyDown(document, { key: 'Escape' })
  expect(within(row).queryByRole('alertdialog')).toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(within(row).getByRole('button', { name: 'Run review' }))
})

it('confirming posts review with the PR number and holds the row until the poll carries the verdict (F84)', async () => {
  const fetchMock = vi.fn().mockResolvedValue(ok202(51))
  vi.stubGlobal('fetch', fetchMock)

  const { rerender } = render(<ReviewScreen board={reviewBoard} />)
  const row = rowFor('acme/api#51')
  fireEvent.click(within(row).getByRole('button', { name: 'Run review' }))
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/review')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/api#51' })

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('Review started for acme/api#51')

  // The row holds, keyed by target, and the verb stays disabled.
  await waitFor(() => expect(within(row).getByText('Review started — see Run')).not.toBeNull())
  expect((row.querySelector('button[data-run]') as HTMLButtonElement | null)?.disabled).toBe(true)

  // The poll carrying new labels (the verdict) lifts the hold.
  const after = JSON.parse(JSON.stringify(reviewBoard)) as Board
  const task = after.tasks.find((candidate) => candidate.id === 'acme/api#12')
  if (task === undefined) {
    throw new Error('fixture task missing')
  }
  task.children[0].labels = ['factory-approved', 'factory:review']
  rerender(<ReviewScreen board={after} />)
  const heldRow = rowFor('acme/api#51')
  expect(within(heldRow).queryByText('Review started — see Run')).toBeNull()
  expect((heldRow.querySelector('button[data-run]') as HTMLButtonElement | null)?.disabled).toBe(
    false,
  )
})

it('surfaces a refusal per row with the GitHub list link and a dismiss (F89, F95)', async () => {
  const reviewUrl = 'https://github.com/acme/api/pulls?q=is%3Aopen+label%3Afactory%3Areview'
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 429,
    json: async () => ({ error: 'Too many reviews are running', backlog: 3, reviewUrl }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  const row = rowFor('acme/web#40')
  fireEvent.click(within(row).getByRole('button', { name: 'Run review' }))
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('Too many reviews are running')
  expect(alert.textContent).toContain('Backlog: 3')

  // F89: the link names GitHub, not this screen's queue, and opens
  // out of the SPA.
  const link = screen.getByRole('link', { name: 'Open GitHub review list' })
  expect(link.getAttribute('href')).toBe(reviewUrl)
  expect(link.getAttribute('target')).toBe('_blank')
  expect(screen.queryByRole('link', { name: 'Open review queue' })).toBeNull()

  // The refusal surfaces on the row itself; the verb stays retryable.
  expect(within(row).getByText(/Review didn't start/)).not.toBeNull()
  expect((row.querySelector('button[data-run]') as HTMLButtonElement | null)?.disabled).toBe(false)

  // F95: the close button dismisses the toast (role stays alert).
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
  expect(screen.queryByRole('alert')).toBeNull()
})

it('runs all reviews sequentially with per-row progress (F90)', async () => {
  const second = Promise.withResolvers<Accepted202>()
  const fetchMock = vi.fn().mockResolvedValueOnce(ok202(51)).mockReturnValueOnce(second.promise)
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  expect(screen.getByText('j/k move · o open · r run review')).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Run review for all (2)' }))
  const dialog = screen.getByRole('alertdialog', {
    name: 'Run review for all 2 pull requests?',
  })
  expect(within(dialog).getByText('Run review for all 2 pull requests?')).not.toBeNull()
  fireEvent.click(within(dialog).getByRole('button', { name: 'Confirm' }))

  // Sequential: the second POST only fires after the first resolves,
  // in sorted order.
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(fetchMock.mock.calls.map((call) => JSON.parse(call[1].body))).toEqual([
    { target: 'acme/api#51' },
    { target: 'acme/web#40' },
  ])

  // Row 1 already holds; row 2 shows its own in-flight state.
  await waitFor(() => {
    expect(within(rowFor('acme/api#51')).getByText('Review started — see Run')).not.toBeNull()
    expect(within(rowFor('acme/web#40')).getByText('Starting review…')).not.toBeNull()
  })
  expect(
    (rowFor('acme/web#40').querySelector('button[data-run]') as HTMLButtonElement | null)?.disabled,
  ).toBe(true)

  second.resolve(ok202(40))
  await waitFor(() => {
    expect(within(rowFor('acme/web#40')).getByText('Review started — see Run')).not.toBeNull()
  })
  expect(
    (rowFor('acme/api#51').querySelector('button[data-run]') as HTMLButtonElement | null)?.disabled,
  ).toBe(true)
  expect(
    (rowFor('acme/web#40').querySelector('button[data-run]') as HTMLButtonElement | null)?.disabled,
  ).toBe(true)
})

it('keeps posting after a refusal and marks the refusing row (F90)', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce({
      ok: false,
      status: 429,
      json: async () => ({ error: 'Factory is busy' }),
    })
    .mockResolvedValueOnce(ok202(40))
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  fireEvent.click(screen.getByRole('button', { name: 'Run review for all (2)' }))
  const dialog = screen.getByRole('alertdialog')
  fireEvent.click(within(dialog).getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(within(rowFor('acme/api#51')).getByText(/Review didn't start/)).not.toBeNull()
  await waitFor(() =>
    expect(within(rowFor('acme/web#40')).getByText('Review started — see Run')).not.toBeNull(),
  )
  expect(screen.getByRole('alert').textContent).toContain('Review started for acme/web#40')
})

it('j moves down, k up, o opens the pull request, r confirms (F90)', () => {
  const openMock = vi.fn()
  vi.stubGlobal('open', openMock)
  vi.stubGlobal('fetch', vi.fn())

  render(<ReviewScreen board={reviewBoard} />)
  const section = screen.getByRole('region', { name: 'Reviews' })

  fireEvent.keyDown(section, { key: 'j' })
  expect(document.activeElement).toBe(
    within(rowFor('acme/api#51')).getByRole('button', { name: 'Run review' }),
  )

  fireEvent.keyDown(document.activeElement as Element, { key: 'j' })
  expect(document.activeElement).toBe(
    within(rowFor('acme/web#40')).getByRole('button', { name: 'Run review' }),
  )

  fireEvent.keyDown(document.activeElement as Element, { key: 'k' })
  expect(document.activeElement).toBe(
    within(rowFor('acme/api#51')).getByRole('button', { name: 'Run review' }),
  )

  fireEvent.keyDown(document.activeElement as Element, { key: 'o' })
  expect(openMock).toHaveBeenCalledWith(
    'https://github.com/acme/api/pull/51',
    '_blank',
    'noreferrer',
  )

  fireEvent.keyDown(document.activeElement as Element, { key: 'r' })
  expect(
    within(rowFor('acme/api#51')).getByRole('alertdialog', {
      name: 'Run review for acme/api#51?',
    }),
  ).not.toBeNull()
})

it('counts in-review children without a usable link instead of dropping them (F96)', () => {
  const board: Board = {
    columns: ['Parked', 'Inbox', 'Ready', 'In progress', 'In review', 'Done'],
    targets: ['acme/api'],
    tasks: [
      {
        id: 'acme/api#12',
        title: 'Split the parser',
        column: 'In review',
        progress: { done: 0, total: 3 },
        children: [
          {
            id: '#33',
            repo: 'acme/api',
            title: 'Parser split',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: ['factory:review'],
            prUrl: 'https://github.com/acme/api/pull/51',
          },
          {
            id: '#34',
            repo: 'acme/api',
            title: 'PR not opened yet',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: [],
            prUrl: '',
          },
          {
            id: '#35',
            repo: 'acme/api',
            title: 'Unparseable link',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: [],
            prUrl: 'https://example.com/not-a-pr',
          },
        ],
      },
    ],
  }

  render(<ReviewScreen board={board} />)
  expect(screen.getByText('1 pull request awaiting review.')).not.toBeNull()
  expect(screen.getAllByRole('listitem')).toHaveLength(1)
  expect(screen.getByText('2 without a link — skipped')).not.toBeNull()
})

it('sorts rows by PR number within a repo (F97)', () => {
  const board: Board = {
    columns: ['Parked', 'Inbox', 'Ready', 'In progress', 'In review', 'Done'],
    targets: ['acme/api', 'acme/web'],
    tasks: [
      {
        id: 'acme/web#1',
        title: 'Parent',
        column: 'In progress',
        progress: { done: 0, total: 3 },
        children: [
          {
            id: '#7',
            repo: 'acme/web',
            title: 'Later PR',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: [],
            prUrl: 'https://github.com/acme/web/pull/7',
          },
          {
            id: '#51',
            repo: 'acme/api',
            title: 'Middle PR',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: [],
            prUrl: 'https://github.com/acme/api/pull/51',
          },
          {
            id: '#3',
            repo: 'acme/api',
            title: 'First PR',
            column: 'In review',
            parkReasons: [],
            receipt: '',
            labels: [],
            prUrl: 'https://github.com/acme/api/pull/3',
          },
        ],
      },
    ],
  }

  render(<ReviewScreen board={board} />)
  const rows = screen.getAllByRole('listitem')
  expect(rows.map((row) => row.getAttribute('data-target'))).toEqual([
    'acme/api#3',
    'acme/api#51',
    'acme/web#7',
  ])
})

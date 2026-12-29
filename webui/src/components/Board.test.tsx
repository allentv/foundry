import { fireEvent, render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { BoardView } from './Board'
import { fixtureBoard } from '../fixtures/board'
import type { Board, Child, Task } from '../types'

function renderBoard(board: Board = fixtureBoard) {
  return render(<BoardView board={board} onSelect={vi.fn()} refresh={vi.fn()} />)
}

function sectionFor(column: string): HTMLElement {
  // F9: the Parked header carries its "needs you" suffix.
  const name = column === 'Parked' ? /^Parked \(needs you\)$/ : column
  const heading = screen.getByRole('heading', { name })
  const section = heading.closest('section')
  if (!section) {
    throw new Error(`no section for column ${column}`)
  }
  return section as HTMLElement
}

it('shows the flow overview strip with per-stage child counts, fetching nothing', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  renderBoard()

  const strip = screen.getByRole('region', { name: 'Flow overview' })
  // fixture children: one Ready (acme/web#22), one Parked (acme/api#7).
  expect(within(strip).getByText('Ready · 1')).not.toBeNull()
  expect(within(strip).getByText('Parked · 1')).not.toBeNull()
  expect(within(strip).getByText('In progress · 0')).not.toBeNull()
  expect(within(strip).getByText('Done · 0')).not.toBeNull()
  // Derived from the payload alone — no request of its own.
  expect(fetchMock).not.toHaveBeenCalled()

  // The strip counts the visible work: filtering to the childless task
  // drops the Ready token back to zero.
  fireEvent.change(screen.getByLabelText('Search tasks'), {
    target: { value: 'Wire the router' },
  })
  expect(within(strip).getByText('Ready · 0')).not.toBeNull()
  expect(within(strip).getByText('Parked · 0')).not.toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
  vi.unstubAllGlobals()
})

function cardFor(task: Task): HTMLElement {
  const id = screen.getByText(task.id)
  const card = id.closest('button')
  if (!card) {
    throw new Error(`no card for ${task.id}`)
  }
  return card as HTMLElement
}

function child(partial: Partial<Child> & { column: string }): Child {
  return {
    id: '#1',
    repo: 'acme/api',
    title: 'Child',
    parkReasons: [],
    receipt: '',
    labels: [],
    prUrl: '',
    ...partial,
  }
}

it('renders the six columns in contract order', () => {
  renderBoard()
  const sections = Array.from(screen.getByRole('main').querySelectorAll('[data-column]'))
  expect(sections.map((s) => s.getAttribute('data-column'))).toEqual(fixtureBoard.columns)
  // The flow overview strip titles itself with an h2 ahead of the lanes;
  // the empty In review lane collapses to a strip (F5), so it carries no
  // heading; every other column keeps its h2.
  const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
  expect(headings).toEqual([
    'Flow overview',
    'Parked (needs you)',
    'Inbox',
    'Ready',
    'In progress',
    'Done',
  ])
})

it('renders every board-tier field: id, title, k/m chip, column placement', () => {
  renderBoard()
  for (const task of fixtureBoard.tasks) {
    const section = sectionFor(task.column)
    const card = cardFor(task)
    expect(card.closest('section')).toBe(section)
    expect(within(card).getByText(task.title)).not.toBeNull()
    const { done, total } = task.progress
    expect(within(card).getByText(`${done}/${total}`)).not.toBeNull()
  }
})

it('shows a per-column task count and the empty-lane strip (F5)', () => {
  renderBoard()
  for (const column of fixtureBoard.columns) {
    if (column === 'In review') {
      continue
    }
    const count = fixtureBoard.tasks.filter((t) => t.column === column).length
    expect(within(sectionFor(column)).getByText(String(count))).not.toBeNull()
  }

  // The empty workflow lane is a 44px expandable strip, not a bare row.
  const strip = screen.getByRole('button', { name: 'In review · 0 — nothing queued' })
  expect(strip.getAttribute('aria-expanded')).toBe('false')
  fireEvent.click(strip)
  expect(strip.getAttribute('aria-expanded')).toBe('true')
  const section = strip.closest('section')
  expect(section).not.toBeNull()
  expect(within(section as HTMLElement).getByText('No tasks')).not.toBeNull()
})

it('never renders child (drawer) data on a card', () => {
  renderBoard()
  for (const task of fixtureBoard.tasks) {
    const card = cardFor(task)
    expect(card.textContent).toContain(task.id)
    expect(card.textContent).toContain(task.title)
    const { done, total } = task.progress
    expect(card.textContent).toContain(`${done}/${total}`)
    // Child rows belong to the drawer: their identity, title, receipt,
    // and park reasons must never reach the card tier.
    for (const c of task.children) {
      if (c.title !== '') {
        expect(card.textContent).not.toContain(c.title)
      }
      if (c.receipt !== '') {
        expect(card.textContent).not.toContain(c.receipt)
      }
      if (c.id !== '') {
        expect(card.textContent).not.toContain(c.id)
      }
      for (const reason of c.parkReasons) {
        if (reason !== '') {
          expect(card.textContent).not.toContain(reason)
        }
      }
    }
  }
})

it('marks the parked lane and its card as needing the user (F1)', () => {
  renderBoard()
  expect(screen.getByRole('heading', { name: /^Parked \(needs you\)$/ })).not.toBeNull()
  const section = sectionFor('Parked')
  const card = within(section).getByRole('button')
  expect(within(card).getByText('Blocked — open for reason')).not.toBeNull()
  expect(within(card).getByText('Action needed')).not.toBeNull()
})

it('shows a mono meta line from the wire timestamps, omitting it when absent (F2)', () => {
  const day = 86_400_000
  const hour = 3_600_000
  const iso = (ms: number) => new Date(Date.now() - ms).toISOString()
  const tasks: Task[] = [
    {
      id: 'acme/api#20',
      title: 'Parked with reason',
      column: 'Parked',
      progress: { done: 0, total: 1 },
      children: [child({ column: 'Parked', parkedAt: iso(2 * day) })],
    },
    {
      id: 'acme/api#21',
      title: 'Merged feature',
      column: 'Done',
      progress: { done: 1, total: 1 },
      children: [child({ column: 'Done', mergedAt: iso(3 * hour) })],
    },
    {
      id: 'acme/api#22',
      title: 'Fresh work',
      column: 'Ready',
      progress: { done: 0, total: 1 },
      children: [],
      createdAt: iso(2 * day),
    },
    {
      id: 'acme/api#23',
      title: 'No stamps',
      column: 'Ready',
      progress: { done: 0, total: 1 },
      children: [],
    },
  ]
  renderBoard({ ...fixtureBoard, tasks })

  expect(screen.getByText('parked 2d')).not.toBeNull()
  expect(screen.getByText('done 3h')).not.toBeNull()
  expect(screen.getByText('aged 2d')).not.toBeNull()
  // No timestamp anywhere on the wire → no invented cue.
  const bare = cardFor(tasks[3])
  expect(bare.textContent).not.toMatch(/aged |parked |done /)
})

it('labels the progress chip with its denominator (F8)', () => {
  renderBoard()
  const chip = screen.getByText('1/3')
  expect(chip.getAttribute('aria-label')).toBe('1 of 3 child tasks done')
  expect(chip.getAttribute('title')).toBe('1 of 3 child tasks done')
})

it('renders unknown-column tasks in a trailing Unclassified lane (F13)', () => {
  const stray: Task = {
    id: 'acme/api#99',
    title: 'Stray task',
    column: 'Archived',
    progress: { done: 0, total: 1 },
    children: [],
  }
  renderBoard({ ...fixtureBoard, tasks: [...fixtureBoard.tasks, stray] })

  const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
  expect(headings.at(-1)).toBe('Unclassified')
  const section = sectionFor('Unclassified')
  expect(within(section).getByText('Stray task')).not.toBeNull()
  expect(within(section).getByText('1')).not.toBeNull()
})

it('collapses empty workflow lanes to strips, keeping Parked and Done full (F5)', () => {
  renderBoard({ columns: fixtureBoard.columns, targets: [], tasks: [] })

  const ready = screen.getByRole('button', { name: 'Ready · 0 — nothing queued' })
  expect(ready.getAttribute('aria-expanded')).toBe('false')
  // The Inbox strip carries the next action.
  const inbox = screen.getByRole('button', { name: 'Inbox · 0 — file work with New task' })
  expect(inbox.getAttribute('aria-expanded')).toBe('false')

  // Parked and Done never collapse, even when empty.
  expect(screen.getByRole('heading', { name: /^Parked \(needs you\)$/ })).not.toBeNull()
  expect(within(sectionFor('Done')).getByText('No tasks')).not.toBeNull()

  fireEvent.click(ready)
  expect(ready.getAttribute('aria-expanded')).toBe('true')
  expect(within(ready.closest('section') as HTMLElement).getByText('No tasks')).not.toBeNull()
  fireEvent.click(ready)
  expect(ready.getAttribute('aria-expanded')).toBe('false')
})

it('filters cards by search text and repo pills (F10)', () => {
  renderBoard()
  const search = screen.getByRole('searchbox', { name: 'Search tasks' })

  // `/` focuses the filter box from anywhere on the board.
  fireEvent.keyDown(window, { key: '/' })
  expect(document.activeElement).toBe(search)

  fireEvent.change(search, { target: { value: 'router' } })
  expect(screen.getByText('Wire the router')).not.toBeNull()
  expect(screen.queryByText('Draft the API spec')).toBeNull()
  fireEvent.change(search, { target: { value: '' } })

  // Repo pills derive from the tasks; clicking one filters, clicking the
  // active pill (its ×) clears it.
  const apiPill = screen.getByRole('button', { name: 'acme/api' })
  fireEvent.click(apiPill)
  expect(apiPill.getAttribute('aria-pressed')).toBe('true')
  expect(screen.getByText('Triage the new issue')).not.toBeNull()
  expect(screen.queryByText('Wire the router')).toBeNull()
  expect(screen.queryByText('acme/web#1')).toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'acme/api' }))
  expect(screen.getByRole('button', { name: 'acme/api' }).getAttribute('aria-pressed')).toBe(
    'false',
  )
  expect(screen.getByText('Wire the router')).not.toBeNull()
})

it('supports j/k card navigation, r refresh, and the ? cheat-sheet (F11)', () => {
  const refresh = vi.fn()
  render(<BoardView board={fixtureBoard} onSelect={vi.fn()} refresh={refresh} />)
  const cards = document.querySelectorAll('[data-task-card]')
  expect(cards.length).toBeGreaterThan(2)

  fireEvent.keyDown(window, { key: 'j' })
  expect(document.activeElement).toBe(cards[0])
  fireEvent.keyDown(window, { key: 'j' })
  expect(document.activeElement).toBe(cards[1])
  fireEvent.keyDown(window, { key: 'k' })
  expect(document.activeElement).toBe(cards[0])
  // Clamped at the top of the board.
  fireEvent.keyDown(window, { key: 'k' })
  expect(document.activeElement).toBe(cards[0])

  fireEvent.keyDown(window, { key: 'r' })
  expect(refresh).toHaveBeenCalledTimes(1)

  fireEvent.keyDown(window, { key: '?' })
  expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).not.toBeNull()
  expect(within(screen.getByRole('dialog')).getByText('j / k')).not.toBeNull()

  fireEvent.keyDown(window, { key: 'Escape' })
  expect(screen.queryByRole('dialog')).toBeNull()
})

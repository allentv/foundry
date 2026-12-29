import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { TaskDrawer } from './TaskDrawer'
import { drawerTask, fixtureBoard } from '../fixtures/board'
import type { Child, Task } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

// Opening the drawer fetches its event history; default that GET to an
// empty success so render-focused tests stay offline. Tests that care
// stub their own fetch inside the test body and win over this one.
beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => ({ events: [] }) }),
  )
})

function StatefulDrawer() {
  const [task, setTask] = useState<Task | null>(drawerTask)
  return <TaskDrawer task={task} onClose={() => setTask(null)} />
}

function rowFor(ref: string): HTMLElement {
  const row = screen.getByText(ref).closest('li')
  if (!row) {
    throw new Error(`no drawer row for ${ref}`)
  }
  return row
}

function child(overrides: Partial<Child> & Pick<Child, 'id' | 'repo'>): Child {
  return {
    title: 'Child',
    column: 'Ready',
    parkReasons: [],
    receipt: '',
    labels: ['factory:ready'],
    prUrl: '',
    ...overrides,
  }
}

it('shows every drawer tier: child ref, column badge, park reasons, receipt', () => {
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  expect(screen.getByText(drawerTask.id)).not.toBeNull()
  expect(screen.getByText(drawerTask.title)).not.toBeNull()

  // Child refs render uniformly as owner/repo#N (F25).
  expect(screen.getByText('acme/web#22')).not.toBeNull()
  expect(screen.queryByText('#22')).toBeNull()
  expect(screen.getByText('acme/api#7')).not.toBeNull()
  expect(screen.getByText('Ready').getAttribute('data-column')).toBe('Ready')

  expect(screen.getByText('Parked').getAttribute('data-column')).toBe('Parked')

  expect(screen.getByRole('heading', { level: 3, name: 'Park reasons' })).not.toBeNull()
  expect(screen.getByText('needs a human decision')).not.toBeNull()
  expect(screen.getByText('approved 2026-12-20')).not.toBeNull()
  expect(screen.getAllByRole('heading', { name: 'Receipt' }).length).toBe(1)
})

it('drops the child ref when a single child repeats the task’s own ref (F25)', () => {
  const solo: Task = {
    id: 'acme/api#7',
    title: 'Solo',
    column: 'Inbox',
    progress: { done: 0, total: 1 },
    children: [child({ id: '#7', repo: 'acme/api' })],
  }
  render(<TaskDrawer task={solo} onClose={vi.fn()} />)

  // Printed once — in the head; the child row does not echo it.
  expect(screen.getAllByText('acme/api#7')).toHaveLength(1)
})

it('shows the empty state for a task without children', () => {
  render(<TaskDrawer task={fixtureBoard.tasks[0]} onClose={vi.fn()} />)
  expect(screen.getByText('No bound children.')).not.toBeNull()
})

it('closes via the close button', () => {
  render(<StatefulDrawer />)
  expect(screen.getByText('acme/web#22')).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Close drawer' }))
  expect(screen.queryByText('acme/web#22')).toBeNull()
})

it('closes on Escape when no confirm step is open', () => {
  render(<StatefulDrawer />)
  expect(screen.getByText('acme/web#22')).not.toBeNull()

  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByText('acme/web#22')).toBeNull()
})

it('one verb across button and confirm, with consequence sublabels (F20/F21)', () => {
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  const readyRow = rowFor('acme/web#22')
  const requeue = within(readyRow).getByRole('button', { name: /^Requeue/ })
  expect(within(requeue).getByText('restart implement')).not.toBeNull()
  expect(requeue.getAttribute('title')).toBe('Restart implement from the issue.')
  fireEvent.click(requeue)
  expect(
    screen.getByText('Requeue this task? It restarts implement from the issue.'),
  ).not.toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

  const retriage = within(readyRow).getByRole('button', { name: /^Re-triage/ })
  expect(within(retriage).getByText('start over from triage')).not.toBeNull()
  expect(retriage.getAttribute('title')).toBe('Start over from triage.')
  fireEvent.click(retriage)
  expect(screen.getByText('Re-triage this task? It starts over from triage.')).not.toBeNull()
})

it('links each park reason to its issue and the ask names where (F23/F31)', () => {
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  const ask = screen.getByText(
    'The factory stopped — address the reason on the issue, then Requeue.',
  )
  // The callout is announced to assistive tech (F31).
  expect(ask.getAttribute('role')).toBe('status')

  const link = screen.getByRole('link', { name: 'Open on the issue' })
  expect(link.getAttribute('href')).toBe('https://github.com/acme/api/issues/7')
  expect(link.getAttribute('rel')).toBe('noreferrer')
})

it('captions the receipt and lifts its first line to a prefix (F24)', () => {
  const task: Task = {
    id: 'acme/api#99',
    title: 'Receipt tier',
    column: 'Inbox',
    progress: { done: 0, total: 1 },
    children: [
      child({
        id: '#50',
        repo: 'acme/api',
        receipt: 'foundry implement acme/api 50\nplan ok\nexit 0',
      }),
    ],
  }
  render(<TaskDrawer task={task} onClose={vi.fn()} />)

  // No park block in this row: the caption takes h3 so the order from the
  // h2 title never skips (F24/F31).
  expect(screen.getByRole('heading', { level: 3, name: 'Receipt' })).not.toBeNull()
  // The command is the prefix line — shown once, not repeated in the pre.
  expect(screen.getAllByText('foundry implement acme/api 50')).toHaveLength(1)
  expect(screen.getByText(/plan ok/)).not.toBeNull()
  expect(screen.getByText(/exit 0/)).not.toBeNull()
})

it('stamps the latest park reason with its age when the wire carries one (F34)', () => {
  const twoAndAHalfDaysAgo = new Date(Date.now() - 2.5 * 24 * 60 * 60 * 1000).toISOString()
  const task: Task = {
    id: 'acme/api#88',
    title: 'Stamped',
    column: 'Parked',
    progress: { done: 0, total: 1 },
    children: [
      child({
        id: '#88',
        repo: 'acme/api',
        column: 'Parked',
        parkReasons: ['needs a human decision'],
        labels: ['factory:needs-human'],
        parkedAt: twoAndAHalfDaysAgo,
      } as Partial<Child> & Pick<Child, 'id' | 'repo'>),
    ],
  }
  render(<TaskDrawer task={task} onClose={vi.fn()} />)
  expect(screen.getByText('latest park reason · 2d ago')).not.toBeNull()
})

it('omits the park stamp when parkedAt is absent (F34)', () => {
  // A parked child without the wire timestamp: the cue is omitted, not
  // invented.
  const unstamped: Task = {
    id: 'acme/api#66',
    title: 'Unstamped',
    column: 'Parked',
    progress: { done: 0, total: 1 },
    children: [
      child({
        id: '#66',
        repo: 'acme/api',
        column: 'Parked',
        parkReasons: ['needs a human decision'],
        labels: ['factory:needs-human'],
      }),
    ],
  }
  render(<TaskDrawer task={unstamped} onClose={vi.fn()} />)
  expect(screen.queryByText(/latest park reason/)).toBeNull()
})

it('a receipt-only task keeps heading order: h2 title, h3 receipt (F31)', () => {
  const task: Task = {
    id: 'acme/api#77',
    title: 'Order',
    column: 'Inbox',
    progress: { done: 0, total: 1 },
    children: [child({ id: '#77', repo: 'acme/api', receipt: 'Is this still reproducible?' })],
  }
  render(<TaskDrawer task={task} onClose={vi.fn()} />)

  expect(screen.getByRole('heading', { level: 2, name: 'Order' })).not.toBeNull()
  expect(screen.getAllByRole('heading', { level: 3, name: 'Receipt' })).toHaveLength(1)
  expect(screen.queryByRole('heading', { level: 4 })).toBeNull()
})

it('offers the footer glossary covering the drawer vocabulary (F29)', () => {
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  const summary = screen.getByText('What do these do?')
  const glossary = summary.closest('details')
  expect(glossary).not.toBeNull()
  expect(glossary?.open).toBe(false)
  for (const term of ['Requeue', 'Re-triage', 'Receipts', 'Park reasons']) {
    expect(glossary?.textContent).toContain(term)
  }
  // Title tooltips ride on the terms themselves (F29).
  const parkTitle = screen.getByRole('heading', { level: 3, name: 'Park reasons' })
  expect(parkTitle.getAttribute('title')).toBe('Why the factory stopped and handed the task back')
})

it('labels the confirm Starting… while the request is out and marks the row started (F27)', async () => {
  const { promise, resolve } = Promise.withResolvers<Response>()
  const fetchMock = vi.fn(() => promise)
  vi.stubGlobal('fetch', fetchMock)

  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)
  const row = rowFor('acme/web#22')
  fireEvent.click(within(row).getByRole('button', { name: /^Requeue/ }))
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  const confirm = within(row).getByRole('button', { name: 'Starting…' })
  expect(confirm.hasAttribute('disabled')).toBe(true)

  resolve({
    ok: true,
    status: 202,
    json: async () => ({ started: true, command: 'c', log: 'l' }),
  } as Response)

  // App exposes no manual refetch, so the drawer carries the started
  // hint locally until the parent's poll lands (F27).
  await waitFor(() => {
    expect(within(row).getByText(/the board updates on its next refresh/)).not.toBeNull()
  })
  expect(within(row).queryByRole('button', { name: /^Requeue/ })).toBeNull()
  // Exactly one POST — the drawer's history GET is not an action call.
  expect(
    fetchMock.mock.calls.filter((call) =>
      String((call as unknown[])[0]).startsWith('/api/board/actions/'),
    ),
  ).toHaveLength(1)
  expect(screen.getByRole('alert').textContent).toContain(
    'Requeue started for acme/web#22 — watch it on the board',
  )
})

it('Enter confirms the pending action with exactly one POST (F28)', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({ started: true, command: 'c', log: 'l' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)
  const row = rowFor('acme/web#22')
  fireEvent.click(within(row).getByRole('button', { name: /^Requeue/ }))

  const confirm = within(row).getByRole('button', { name: 'Confirm' })
  // The confirm swap moved focus to the Confirm control (F28).
  expect(document.activeElement).toBe(confirm)
  fireEvent.keyDown(confirm, { key: 'Enter' })

  await waitFor(() =>
    expect(
      fetchMock.mock.calls.filter(([url]) => String(url).startsWith('/api/board/actions/')),
    ).toHaveLength(1),
  )
  await waitFor(() => expect(screen.getByRole('alert')).not.toBeNull())
  // The key's default (a second, synthesized click) was suppressed —
  // exactly one POST, the history GET excluded.
  expect(
    fetchMock.mock.calls.filter(([url]) => String(url).startsWith('/api/board/actions/')),
  ).toHaveLength(1)
})

it('Escape cancels the confirm step, keeps the dialog, restores focus (F28)', () => {
  render(<StatefulDrawer />)
  const row = rowFor('acme/web#22')
  const requeue = within(row).getByRole('button', { name: /^Requeue/ })
  fireEvent.click(requeue)

  expect(
    screen.getByText('Requeue this task? It restarts implement from the issue.'),
  ).not.toBeNull()

  fireEvent.keyDown(document, { key: 'Escape' })

  // Confirm step gone…
  expect(screen.queryByText('Requeue this task? It restarts implement from the issue.')).toBeNull()
  // …the Radix dialog itself stays open, and focus is back on the
  // invoking button — not <body>.
  expect(screen.getByRole('dialog')).not.toBeNull()
  expect(document.activeElement).toBe(within(row).getByRole('button', { name: /^Requeue/ }))
})

it('fetches the event history on open and again on the next board payload', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: async () => ({ events: [] }),
  })
  vi.stubGlobal('fetch', fetchMock)

  const { rerender } = render(<TaskDrawer task={drawerTask} onClose={vi.fn()} pollRev={0} />)
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const first = String(fetchMock.mock.calls[0][0])
  expect(first).toContain('/api/board/events?')
  expect(first).toContain('repo=acme%2Fapi')
  expect(first).toContain('issue=10')
  expect(first).toContain('children=acme%2Fweb%2322')

  // The next board payload (poll revision) refetches the same history;
  // the drawer owns no timer of its own (design D6).
  rerender(<TaskDrawer task={drawerTask} onClose={vi.fn()} pollRev={1} />)
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(String(fetchMock.mock.calls[1][0])).toBe(first)
})

it('distinguishes a failed history fetch from an empty timeline', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue({ ok: false, status: 500, json: async () => ({}) }),
  )
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  expect(await screen.findByText("Couldn't load the event history.")).not.toBeNull()
  expect(screen.queryByText('No recorded history for this task.')).toBeNull()
})

it('renders an empty history as no recorded history, not a clean timeline', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => ({ events: [] }) }),
  )
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  expect(await screen.findByText('No recorded history for this task.')).not.toBeNull()
  expect(screen.queryByText("Couldn't load the event history.")).toBeNull()
})

it('keeps the loaded timeline and marks a failed refresh', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({ events: [{ ts: new Date().toISOString(), kind: 'label' }] }),
    })
    .mockResolvedValueOnce({ ok: false, status: 500, json: async () => ({}) })
  vi.stubGlobal('fetch', fetchMock)

  const { rerender } = render(<TaskDrawer task={drawerTask} onClose={vi.fn()} pollRev={0} />)
  await screen.findByText('Label change')

  rerender(<TaskDrawer task={drawerTask} onClose={vi.fn()} pollRev={1} />)
  await screen.findByText(/Couldn't refresh the event history/)
  expect(screen.getByText('Label change')).not.toBeNull()
})

it('exposes the graph as ordered text with counts and tokens', async () => {
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  const list = await screen.findByRole('list', { name: 'Flow graph as text' })
  const lines = Array.from(list.querySelectorAll('li'), (li) => li.textContent ?? '')
  expect(lines[0]).toContain('Inbox')
  expect(lines[0]).toContain('task acme/api issue 10')
  expect(lines.join('\n')).toContain('Ready — 1 token: acme/web issue 22')
  expect(lines.join('\n')).toContain('Parked — 1 token: acme/api issue 7')
  expect(lines.join('\n')).toContain('Park reason: needs a human decision')
})

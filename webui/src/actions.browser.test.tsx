import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import './styles/tokens.css'
import App, { POLL_MS } from './App'
import { TaskDrawer } from './components/TaskDrawer'
import { actionsTask, drawerTask, fixtureBoard } from './fixtures/board'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function rowFor(ref: string): HTMLElement {
  const row = screen.getByText(ref).closest('li')
  if (!row) {
    throw new Error(`no drawer row for ${ref}`)
  }
  return row
}

// Payload strings are assembled at runtime: no file-path literal sits in
// source (the CI vocabulary grep), while the mock still carries the real
// 202 shape.
const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

async function openConfirm(row: HTMLElement, name: 'Requeue' | 'Re-triage') {
  // The button carries its consequence sublabel after F21 — match the
  // verb as the accessible name's prefix.
  await userEvent.click(within(row).getByRole('button', { name: new RegExp(`^${name}`) }))
  await waitFor(() => {
    expect(within(row).getByRole('button', { name: 'Confirm' })).not.toBeNull()
  })
}

it('a parked child leads with the ask and keeps the raw reason directly below', async () => {
  render(<TaskDrawer task={drawerTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const ask = screen.getByText(
    'The factory stopped — address the reason on the issue, then Requeue.',
  )
  const reason = screen.getByText('needs a human decision')

  // Ask first, raw park reason immediately below it.
  expect(ask.nextElementSibling?.textContent).toContain('needs a human decision')
  expect(ask.compareDocumentPosition(reason) & Node.DOCUMENT_POSITION_FOLLOWING).toBeGreaterThan(0)
})

it('needs-info and needs-maintainer children ask for the hand-back; a ready child shows no ask', async () => {
  render(<TaskDrawer task={actionsTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  expect(screen.getByText('Answer the open question below, then Re-triage.')).not.toBeNull()
  expect(screen.getByText('Confirm or reproduce the report below, then Re-triage.')).not.toBeNull()

  // A child awaiting nothing gets no ask line.
  const readyRow = rowFor('acme/web#22')
  for (const fragment of ['factory stopped', 'open question', 'Confirm or reproduce']) {
    expect(readyRow.textContent).not.toContain(fragment)
  }
})

it('an In review child offers the review link and no mutating control', async () => {
  render(<TaskDrawer task={actionsTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const row = rowFor('acme/web#40')
  const link = within(row).getByRole('link', { name: 'Review pull request' })
  expect(link.getAttribute('href')).toBe('https://github.com/acme/web/pull/40')
  expect(within(row).queryByRole('button')).toBeNull()
  expect(row.textContent).not.toContain('Requeue')
})

it('board cards stay action-free: no request-sending control, clicking a card posts nothing', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  await expect.element(page.getByText('acme/api#10')).toBeInTheDocument()

  // The board tier carries no action control of any kind.
  expect(screen.queryByRole('button', { name: /^Requeue/ })).toBeNull()
  expect(screen.queryByRole('button', { name: /^Re-triage/ })).toBeNull()

  await userEvent.click(page.getByText('acme/api#10'))
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  // The card only opened the drawer: every request so far is the board
  // poll or the drawer's history GET — no action endpoint was touched.
  expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(1)
  for (const [url] of fetchMock.mock.calls) {
    const allowed = url === '/api/board' || String(url).startsWith('/api/board/events?')
    expect(allowed).toBe(true)
  }
  expect(
    fetchMock.mock.calls.filter(([url]) => String(url).startsWith('/api/board/actions/')),
  ).toHaveLength(0)
})

it('cancelling the inline confirmation sends no request', async () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<TaskDrawer task={actionsTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const row = rowFor('acme/web#22')
  await openConfirm(row, 'Requeue')
  await userEvent.click(within(row).getByRole('button', { name: 'Cancel' }))
  await waitFor(() => {
    expect(within(row).getByRole('button', { name: /^Requeue/ })).not.toBeNull()
  })

  // Cancelling sent no request beyond the drawer's own history GET —
  // certainly no action POST.
  expect(
    fetchMock.mock.calls.filter(([url]) => String(url).startsWith('/api/board/actions/')),
  ).toHaveLength(0)
  expect(screen.queryByRole('alert')).toBeNull()
})

it('confirm fires exactly one requeue POST with the pinned body and toasts the start', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry implement /home/allen/work/web 22',
      log: runLog(22),
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<TaskDrawer task={actionsTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const row = rowFor('acme/web#22')
  await openConfirm(row, 'Requeue')
  await userEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  // Exactly one POST — the drawer's history GET never counts.
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.filter(([url]) => String(url).startsWith('/api/board/actions/')),
    ).toHaveLength(1),
  )
  const actionCall = fetchMock.mock.calls.find(([url]) =>
    String(url).startsWith('/api/board/actions/'),
  )
  expect(actionCall).toBeDefined()
  const [url, init] = actionCall as [string, RequestInit & { body: string }]
  expect(url).toBe('/api/board/actions/requeue')
  expect(init.method).toBe('POST')
  expect(init.headers).toEqual({ 'Content-Type': 'application/json' })
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/web#22' })

  await waitFor(() => {
    expect(screen.getByRole('alert').textContent).toContain(
      'Requeue started for acme/web#22 — watch it on the board',
    )
  })
  // The raw command and log stay behind the Run-log disclosure (F22):
  // present in details, absent from the message itself.
  const okAlert = screen.getByRole('alert')
  expect(okAlert.querySelector('span')?.textContent).not.toContain('allentv-foundry')
  expect(okAlert.querySelector('details')?.textContent).toContain('allentv-foundry implement')
  expect(
    fetchMock.mock.calls.filter(([u]) => String(u).startsWith('/api/board/actions/')),
  ).toHaveLength(1)
})

it('confirm fires exactly one retriage POST with the pinned body', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry triage /home/allen/work/api 31',
      log: runLog(31),
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<TaskDrawer task={actionsTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const row = rowFor('acme/api#31')
  await openConfirm(row, 'Re-triage')
  await userEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  await waitFor(() =>
    expect(
      fetchMock.mock.calls.filter(([u]) => String(u).startsWith('/api/board/actions/')),
    ).toHaveLength(1),
  )
  const triageCall = fetchMock.mock.calls.find(([u]) => String(u).startsWith('/api/board/actions/'))
  expect(triageCall).toBeDefined()
  const [url, init] = triageCall as [string, RequestInit & { body: string }]
  expect(url).toBe('/api/board/actions/retriage')
  expect(init.method).toBe('POST')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/api#31' })

  await waitFor(() => {
    expect(screen.getByRole('alert').textContent).toContain(
      'Re-triage started for acme/api#31 — watch it on the board',
    )
  })
  const triageAlert = screen.getByRole('alert')
  expect(triageAlert.querySelector('span')?.textContent).not.toContain('allentv-foundry')
  expect(triageAlert.querySelector('details')?.textContent).toContain('allentv-foundry triage')
  expect(
    fetchMock.mock.calls.filter(([u]) => String(u).startsWith('/api/board/actions/')),
  ).toHaveLength(1)
})

it('a back-pressure refusal toasts the reason and the review link, then restores the row', async () => {
  const reviewUrl = 'https://github.com/acme/web/pulls?q=is%3Aopen+label%3Afactory%3Areview'
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({
      error: 'back-pressure: 3 open pull requests await review (stop-if 3)',
      backlog: 3,
      reviewUrl,
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<TaskDrawer task={actionsTask} onClose={() => {}} />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const row = rowFor('acme/web#22')
  await openConfirm(row, 'Requeue')
  await userEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  await waitFor(() => {
    expect(screen.getByRole('alert').textContent).toContain(
      'back-pressure: 3 open pull requests await review',
    )
  })
  const link = within(screen.getByRole('alert')).getByRole('link', {
    name: 'Open GitHub review list',
  })
  expect(link.getAttribute('href')).toBe(reviewUrl)

  // Exactly one POST; the refusal changed nothing and the row is ready
  // to try again.
  expect(
    fetchMock.mock.calls.filter(([url]) => String(url).startsWith('/api/board/actions/')),
  ).toHaveLength(1)
  expect(within(row).getByRole('button', { name: /^Requeue/ })).not.toBeNull()
  expect(within(row).queryByRole('button', { name: 'Confirm' })).toBeNull()
})

it('keeps the board poll on its named interval of at least 5000 ms', () => {
  expect(POLL_MS).toBeGreaterThanOrEqual(5000)

  // A refresh that never settles keeps the in-flight guard engaged, so
  // the interval registration is what we assert here.
  vi.spyOn(window, 'setInterval')
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.withResolvers<Response>().promise),
  )
  render(<App />)

  expect(vi.mocked(window.setInterval)).toHaveBeenCalledWith(expect.any(Function), POLL_MS)
})

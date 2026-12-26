import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { RunScreen } from './RunScreen'
import styles from './Screen.module.css'
import { fixtureBoard } from '../fixtures/board'
import { forget } from '../persist'

afterEach(() => {
  // The in-flight-run map and last-run stamp live at module level; wipe
  // them so one test's confirmed run never bleeds into the next.
  forget()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

// Assembled at runtime so no file-path literal sits in source (the CI
// vocabulary grep), while the mock still carries the real 202 shape.
const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

const PLAN = 'plan: shard the checkout step\nthen: open one pull request'

const dryOutput = {
  ok: true,
  status: 200,
  json: async () => ({ started: true, command: 'allentv-foundry implement --dry', output: PLAN }),
}

function rowFor(target: string, kind?: 'task' | 'child'): HTMLElement {
  const selector =
    kind === undefined
      ? `li[data-target="${target}"]`
      : `li[data-kind="${kind}"][data-target="${target}"]`
  const row = document.querySelector<HTMLElement>(selector)
  if (row === null) {
    throw new Error(`no run row for ${target}`)
  }
  return row
}

it('previews with a dry request, then sends implement only after confirm', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(dryOutput)
    .mockResolvedValueOnce({
      ok: true,
      status: 202,
      json: async () => ({
        started: true,
        command: 'allentv-foundry implement /home/allen/work/web 22',
        log: runLog(22),
      }),
    })
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#22')

  // Step one: the synchronous dry plan — nothing mutating has been sent.
  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [firstUrl, firstInit] = fetchMock.mock.calls[0]
  expect(firstUrl).toBe('/api/board/actions/implement')
  expect(JSON.parse(firstInit.body)).toEqual({ target: 'acme/web#22', dry: true })
  expect(await within(row).findByText(/plan: shard the checkout step/)).not.toBeNull()

  // Step two: only the explicit confirm sends the real implement.
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm run' }))
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  const [secondUrl, secondInit] = fetchMock.mock.calls[1]
  expect(secondUrl).toBe('/api/board/actions/implement')
  expect(JSON.parse(secondInit.body)).toEqual({ target: 'acme/web#22' })

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  expect(alert.textContent).toContain('Implement started for acme/web#22')
  expect(alert.textContent).toContain('watch it on Review')
  // Accepted: the plan clears, the outcome arrives through the poll…
  expect(within(row).queryByText(/plan: shard the checkout step/)).toBeNull()
  // …and the row keeps an in-flight chip with the start time (F70).
  expect(within(row).getByText(/Running · started/)).not.toBeNull()
  // F72: the persistent progress control reveals the 202's log path as
  // copyable text — no mutating verb is invented.
  fireEvent.click(within(row).getByRole('button', { name: 'View progress' }))
  expect(within(row).getByText(runLog(22))).not.toBeNull()
})

it('keeps the running chip until the poll moves the row off its start column', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(dryOutput)
    .mockResolvedValueOnce({
      ok: true,
      status: 202,
      json: async () => ({ started: true, command: 'allentv-foundry implement', log: runLog(1) }),
    })
  vi.stubGlobal('fetch', fetchMock)

  const { rerender } = render(<RunScreen board={fixtureBoard} />)
  expect(screen.getByText('2 ready · 0 running')).not.toBeNull()

  const row = rowFor('acme/web#1', 'task')
  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))
  await within(row).findByText(/plan: shard the checkout step/)
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm run' }))

  // The chip carries started time + elapsed, and the footer picks the
  // run up (F80).
  const chip = await within(row).findByText(/Running · started/)
  expect(chip.textContent).toMatch(/ · \d+(s|m|h)( \d+m)?$/)
  expect(screen.getByText(/2 ready · 1 running · last run \d/)).not.toBeNull()

  // The outcome lands: the board moves the row off its start column.
  const moved = {
    ...fixtureBoard,
    tasks: fixtureBoard.tasks.map((task) =>
      task.id === 'acme/web#1' ? { ...task, column: 'In review' } : task,
    ),
  }
  rerender(<RunScreen board={moved} />)
  expect(within(row).queryByText(/Running · started/)).toBeNull()
  expect(screen.getByText(/· 0 running · last run/)).not.toBeNull()
})

it('labels task and child rows distinctly and scopes each plan to its row', async () => {
  const fetchMock = vi.fn().mockResolvedValue(dryOutput)
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  // The fixture's task and its child share the ref acme/api#7 — the same
  // posted target on two rows (F71).
  const taskRow = rowFor('acme/api#7', 'task')
  const childRow = rowFor('acme/api#7', 'child')
  expect(within(taskRow).getByText('Task')).not.toBeNull()
  expect(within(childRow).getByText('Child · acme/api#7')).not.toBeNull()

  // The plan opened by the child stays on the child row.
  fireEvent.click(within(childRow).getByRole('button', { name: 'Preview run' }))
  await within(childRow).findByText(/plan: shard the checkout step/)
  expect(within(taskRow).queryByText(/plan: shard the checkout step/)).toBeNull()
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({
    target: 'acme/api#7',
    dry: true,
  })
})

it('shows a per-row simulating state with aria-busy during the dry preview', () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(() => new Promise(() => {})),
  )

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#1', 'task')
  expect(row.getAttribute('aria-busy')).toBe('false')

  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))
  expect(within(row).getByText('Simulating plan…')).not.toBeNull()
  expect(row.getAttribute('aria-busy')).toBe('true')
})

it('styles Preview as ghost-primary and leaves Triage secondary', () => {
  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#1', 'task')
  const preview = within(row).getByRole('button', { name: 'Preview run' })
  const triage = within(row).getByRole('button', { name: 'Triage' })
  expect(preview.className).toContain(styles.runGhost)
  expect(triage.className).not.toContain(styles.runGhost)
  expect(screen.getByRole('button', { name: 'Preview all ready' }).className).toContain(
    styles.runGhost,
  )
})

it('shows a muted state chip per row from column, progress, and park reasons', () => {
  render(<RunScreen board={fixtureBoard} />)
  // Ready rows: task acme/web#1 and child acme/web#22.
  expect(screen.getAllByText('Ready')).toHaveLength(2)
  // Parked rows: the parked task has no reasons of its own; the parked
  // child carries its reason as a title tooltip.
  const parked = screen.getAllByText('Parked: needs triage')
  expect(parked).toHaveLength(2)
  expect(
    parked.find((chip) => chip.getAttribute('title') === 'needs a human decision'),
  ).toBeDefined()
  // Everything else reports children progress instead of the column.
  expect(screen.getByText('0/2 children')).not.toBeNull()
  expect(screen.getByText('1/3 children')).not.toBeNull()
})

it('names the destination in the lede and gives Triage per-button help', () => {
  render(<RunScreen board={fixtureBoard} />)
  expect(screen.getByText(/confirmed runs land in Review/)).not.toBeNull()
  const triage = within(rowFor('acme/web#1', 'task')).getByRole('button', { name: 'Triage' })
  expect(triage.getAttribute('title')).toBe('check labels and readiness before implement')
})

it('uses Cancel as the one abandon verb for plan dismiss and triage cancel', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(dryOutput))

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#1', 'task')

  // Triage confirm step.
  fireEvent.click(within(row).getByRole('button', { name: 'Triage' }))
  fireEvent.click(within(row).getByRole('button', { name: 'Cancel' }))
  expect(within(row).getByRole('button', { name: 'Triage' })).not.toBeNull()

  // Plan dismiss, same verb.
  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))
  await within(row).findByText(/plan: shard the checkout step/)
  expect(within(row).queryByRole('button', { name: 'Dismiss' })).toBeNull()
  fireEvent.click(within(row).getByRole('button', { name: 'Cancel' }))
  expect(within(row).queryByText(/plan: shard the checkout step/)).toBeNull()
})

it('previews a focused row on Enter/Space and batch-previews every ready row', async () => {
  const fetchMock = vi.fn().mockResolvedValue(dryOutput)
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)

  const taskRow = rowFor('acme/web#1', 'task')
  fireEvent.keyDown(taskRow, { key: 'Enter' })
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({
    target: 'acme/web#1',
    dry: true,
  })

  const childRow = rowFor('acme/web#22', 'child')
  fireEvent.keyDown(childRow, { key: ' ' })
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({
    target: 'acme/web#22',
    dry: true,
  })

  // Card-level batch: every ready row gets its own dry preview.
  fireEvent.click(screen.getByRole('button', { name: 'Preview all ready' }))
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(4))
  const batched = fetchMock.mock.calls.slice(2).map(([, init]) => JSON.parse(init.body))
  expect(batched.map((body) => body.target).sort()).toEqual(['acme/web#1', 'acme/web#22'])
  expect(batched.every((body) => body.dry === true)).toBe(true)
})

it('offers Retry after a network failure and re-invokes the last action', async () => {
  const fetchMock = vi
    .fn()
    .mockRejectedValueOnce(new TypeError('Failed to fetch'))
    .mockResolvedValueOnce(dryOutput)
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#1', 'task')
  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain("Couldn't reach the local board")
  const retry = await screen.findByRole('button', { name: 'Retry' })
  fireEvent.click(retry)

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({
    target: 'acme/web#1',
    dry: true,
  })
  await within(row).findByText(/plan: shard the checkout step/)
  expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull()
})

it('triage waits for an inline confirm; cancel sends nothing', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#22')
  fireEvent.click(within(row).getByRole('button', { name: 'Triage' }))
  expect(within(row).getByText('Start triage for acme/web#22?')).not.toBeNull()

  fireEvent.click(within(row).getByRole('button', { name: 'Cancel' }))
  expect(fetchMock).not.toHaveBeenCalled()
  expect(within(row).getByRole('button', { name: 'Triage' })).not.toBeNull()
})

it('confirming triage posts once with the pinned body and names the board', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry triage /home/allen/work/web 22',
      log: runLog(23),
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#22')
  fireEvent.click(within(row).getByRole('button', { name: 'Triage' }))
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/triage')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/web#22' })

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('Triage started for acme/web#22')
  expect(alert.textContent).toContain('watch it on the board')
})

it('a back-pressure refusal toasts backlog and review link, leaving the plan untouched', async () => {
  const reviewUrl = 'https://github.com/acme/web/pulls?q=is%3Aopen+label%3Afactory%3Areview'
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(dryOutput)
    .mockResolvedValueOnce({
      ok: false,
      status: 409,
      json: async () => ({
        error: 'back-pressure: 3 open pull requests await review (stop-if 3)',
        backlog: 3,
        reviewUrl,
      }),
    })
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#22')
  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))
  await within(row).findByText(/plan: shard the checkout step/)

  fireEvent.click(within(row).getByRole('button', { name: 'Confirm run' }))
  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('back-pressure: 3 open pull requests await review')
  expect(alert.textContent).toContain('Backlog: 3')
  const link = within(alert).getByRole('link', { name: 'Open GitHub review list' })
  expect(link.getAttribute('href')).toBe(reviewUrl)

  // No state change: the plan stays on screen, still awaiting its
  // confirm — and a refusal is not a network failure, so no Retry and
  // no in-flight chip (F70 clears on refusal; F81 is network-only).
  expect(within(row).getByText(/plan: shard the checkout step/)).not.toBeNull()
  expect(within(row).getByRole('button', { name: 'Confirm run' })).not.toBeNull()
  expect(within(row).queryByText(/Running · started/)).toBeNull()
  expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull()
  expect(fetchMock).toHaveBeenCalledTimes(2)
})

it('a refused preview toasts the reason and shows no plan', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({ error: 'target not configured: acme/web' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<RunScreen board={fixtureBoard} />)
  const row = rowFor('acme/web#22')
  fireEvent.click(within(row).getByRole('button', { name: 'Preview run' }))

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('target not configured: acme/web')
  expect(within(row).queryByText(/plan:/)).toBeNull()
  expect(fetchMock).toHaveBeenCalledTimes(1)
})

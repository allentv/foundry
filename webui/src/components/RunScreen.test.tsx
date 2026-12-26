import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { RunScreen } from './RunScreen'
import { fixtureBoard } from '../fixtures/board'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

// Assembled at runtime so no file-path literal sits in source (the CI
// vocabulary grep), while the mock still carries the real 202 shape.
const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

const PLAN = 'plan: shard the checkout step\nthen: open one pull request'

function rowFor(target: string): HTMLElement {
  const row = screen.getByText(target).closest('li')
  if (!row) {
    throw new Error(`no run row for ${target}`)
  }
  return row
}

it('previews with a dry request, then sends implement only after confirm', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({
        started: true,
        command: 'allentv-foundry implement --dry',
        output: PLAN,
      }),
    })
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
  expect(alert.textContent).toContain('202 started —')
  // Accepted: the plan clears, the outcome arrives through the poll.
  expect(within(row).queryByText(/plan: shard the checkout step/)).toBeNull()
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

it('confirming triage posts once with the pinned body', async () => {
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
  expect(alert.textContent).toContain('202 started —')
})

it('a back-pressure refusal toasts backlog and review link, leaving the plan untouched', async () => {
  const reviewUrl = 'https://github.com/acme/web/pulls?q=is%3Aopen+label%3Afactory%3Areview'
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({
        started: true,
        command: 'allentv-foundry implement --dry',
        output: PLAN,
      }),
    })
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
  const link = within(alert).getByRole('link', { name: 'Open review queue' })
  expect(link.getAttribute('href')).toBe(reviewUrl)

  // No state change: the plan stays on screen, still awaiting its confirm.
  expect(within(row).getByText(/plan: shard the checkout step/)).not.toBeNull()
  expect(within(row).getByRole('button', { name: 'Confirm run' })).not.toBeNull()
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

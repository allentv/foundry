import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import App, { POLL_MS } from './App'
import { fixtureBoard } from './fixtures/board'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

it('fetches the board on load and shows the update time', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  expect(await screen.findByText('acme/api#10')).not.toBeNull()
  expect(fetchMock).toHaveBeenCalledWith('/api/board')
  // The freshness line is visible but silent (aria-live="off"), with a
  // green dot (F15); the live region announces the load transition once
  // (F3).
  expect(screen.getByText(/^Auto-updated /)).not.toBeNull()
  expect(screen.getByRole('status').textContent).toBe('Board loaded')
})

it('refreshes on demand from the header button, restarting the poll timer (F12)', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)
  const setIntervalSpy = vi.spyOn(window, 'setInterval')

  render(<App />)
  expect(await screen.findByText('acme/api#10')).not.toBeNull()
  expect(fetchMock).toHaveBeenCalledTimes(1)

  fireEvent.click(screen.getByRole('button', { name: 'Refresh board' }))
  expect(fetchMock).toHaveBeenCalledTimes(2)
  // The manual click re-registered the poll interval (plus the mount one).
  const pollTimers = setIntervalSpy.mock.calls.filter(([, ms]) => ms === POLL_MS)
  expect(pollTimers.length).toBe(2)
})

it('polls on a named interval of at least 5000 ms', () => {
  expect(POLL_MS).toBeGreaterThanOrEqual(5000)

  // A refresh that never settles keeps the in-flight guard engaged, so the
  // interval registration is what we assert here.
  vi.useFakeTimers()
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.withResolvers<Response>().promise),
  )
  const setIntervalSpy = vi.spyOn(window, 'setInterval')
  render(<App />)

  expect(setIntervalSpy).toHaveBeenCalledWith(expect.any(Function), POLL_MS)
})

it('skips a poll while a refresh is still in flight', async () => {
  vi.useFakeTimers()
  const { promise: pending, resolve: settle } = Promise.withResolvers<unknown>()
  const fetchMock = vi.fn(() => pending)
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(POLL_MS)
  })
  expect(fetchMock).toHaveBeenCalledTimes(1)

  settle({ ok: true, json: async () => fixtureBoard })
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  expect(screen.getByText('acme/api#10')).not.toBeNull()
})

it('keeps the last data on screen when a refresh fails', async () => {
  vi.useFakeTimers()
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce({ ok: true, json: async () => fixtureBoard })
    .mockRejectedValueOnce(new Error('offline'))
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  expect(screen.getByText('acme/api#10')).not.toBeNull()

  await act(async () => {
    await vi.advanceTimersByTimeAsync(POLL_MS)
  })
  expect(screen.getByRole('status').textContent).toBe('Refresh failed — showing last data')
  expect(screen.getByText('acme/api#10')).not.toBeNull()
})

it('reports an initial load failure when no data has arrived', async () => {
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))

  render(<App />)
  // Clock and live region both carry the copy; the announcement is the
  // contract. Wait for the TEXT inside the live region — the region
  // element exists from first render, so finding it by role resolves
  // before the announcement lands and races the rejected fetch.
  const region = await screen.findByText('Unable to load the board', {
    selector: '[role="status"]',
  })
  expect(region.getAttribute('role')).toBe('status')
})

it('lands on the board and switches screens through the nav', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  expect(await screen.findByText('acme/api#10')).not.toBeNull()
  expect(screen.getByRole('button', { name: 'Board' }).getAttribute('aria-current')).toBe('page')

  // Five text destinations (F7); the review destination reads "Reviews"
  // (F14) while the screen heading and the lane keep their own names.
  for (const [label, heading] of [
    ['New task', /^New task$/],
    ['Run', /^Run$/],
    ['Reviews', 'Reviews'],
    ['Report', /^Report$/],
  ] as const) {
    fireEvent.click(screen.getByRole('button', { name: label }))
    expect(screen.getByRole('heading', { level: 2, name: heading })).not.toBeNull()
    expect(screen.getByRole('button', { name: label }).getAttribute('aria-current')).toBe('page')
    // The board screen unmounts; no other screen smuggles in a <main>.
    expect(screen.queryByRole('main')).toBeNull()
  }

  // System moved out of the nav to the gear icon at the header right (F7).
  fireEvent.click(screen.getByRole('button', { name: 'System' }))
  expect(screen.getByRole('heading', { level: 2, name: 'System' })).not.toBeNull()
  expect(screen.getByRole('button', { name: 'System' }).getAttribute('aria-current')).toBe('page')
  expect(screen.queryByRole('main')).toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Board' }))
  expect(screen.getByText('acme/api#10')).not.toBeNull()
  expect(screen.queryByRole('heading', { level: 2, name: 'Report' })).toBeNull()

  // Navigation itself triggers no action requests — the only exceptions
  // are the decided auto-runs of read-only verbs when their screen
  // mounts (Report F103/F106, System F116 doctor/version; decided
  // 2026-12-26). A mutating verb would mean navigation acted for the
  // user.
  const readOnlyAutoRuns = [
    '/api/board/actions/report',
    '/api/board/actions/doctor',
    '/api/board/actions/version',
  ]
  const requests = fetchMock.mock.calls.map(([url]) => url as string)
  expect(requests.filter((url) => url === '/api/board/actions/report')).toHaveLength(1)
  for (const url of requests.filter((url) => url.includes('/actions/'))) {
    expect(readOnlyAutoRuns).toContain(url)
  }
})

it('switches screens on the foundry:navigate event', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  expect(await screen.findByText('acme/api#10')).not.toBeNull()

  act(() => {
    window.dispatchEvent(new CustomEvent('foundry:navigate', { detail: 'report' }))
  })
  expect(screen.getByRole('heading', { level: 2, name: 'Report' })).not.toBeNull()

  act(() => {
    window.dispatchEvent(new CustomEvent('foundry:navigate', { detail: 'board' }))
  })
  expect(screen.getByText('acme/api#10')).not.toBeNull()
})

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
  expect(screen.getByRole('status').textContent).toMatch(/^Updated /)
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
  expect(await screen.findByText('Unable to load the board')).not.toBeNull()
})

it('lands on the board and switches screens through the nav', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  expect(await screen.findByText('acme/api#10')).not.toBeNull()
  expect(screen.getByRole('button', { name: 'Board' }).getAttribute('aria-current')).toBe('page')

  for (const label of ['New task', 'Run', 'Review', 'Report', 'System']) {
    fireEvent.click(screen.getByRole('button', { name: label }))
    expect(screen.getByRole('heading', { level: 2, name: label })).not.toBeNull()
    expect(screen.getByRole('button', { name: label }).getAttribute('aria-current')).toBe('page')
    // The board screen unmounts; no other screen smuggles in a <main>.
    expect(screen.queryByRole('main')).toBeNull()
  }

  fireEvent.click(screen.getByRole('button', { name: 'Board' }))
  expect(screen.getByText('acme/api#10')).not.toBeNull()
  expect(screen.queryByRole('heading', { level: 2, name: 'Report' })).toBeNull()

  // Navigation itself sends nothing — every request is still the board read.
  for (const [url] of fetchMock.mock.calls) {
    expect(url).toBe('/api/board')
  }
})

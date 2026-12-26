import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import './styles/tokens.css'
import App from './App'
import { fixtureBoard } from './fixtures/board'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('lands on the board and switches screens through the real nav', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  await expect.element(page.getByText('acme/api#10')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Board' }).getAttribute('aria-current')).toBe('page')

  await userEvent.click(screen.getByRole('button', { name: 'Report' }))
  await expect.element(page.getByRole('heading', { name: 'Report' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Report' }).getAttribute('aria-current')).toBe('page')

  await userEvent.click(screen.getByRole('button', { name: 'Board' }))
  await expect.element(page.getByText('acme/api#10')).toBeInTheDocument()

  // The nav itself never posts — the only extra call is the Report
  // screen's auto-run on mount (F106), which is product behavior, not
  // navigation traffic.
  for (const [url] of fetchMock.mock.calls) {
    expect(url === '/api/board' || url === '/api/board/actions/report').toBe(true)
  }
})

it('cancelling the New task confirmation sends no request through the real pipeline', async () => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => fixtureBoard })
  vi.stubGlobal('fetch', fetchMock)

  render(<App />)
  await expect.element(page.getByRole('button', { name: 'New task' })).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'New task' }))
  await expect.element(page.getByRole('button', { name: 'Create task' })).toBeInTheDocument()

  // The confirm step needs an explicit target and all five fields —
  // nothing is preselected and validation runs before anything sends
  // (F45/F38).
  await userEvent.click(screen.getByRole('button', { name: 'acme/api' }))
  await userEvent.fill(screen.getByLabelText('Title'), 'Add rate limiting')
  await userEvent.fill(screen.getByLabelText('Scope'), 'Bound requests per minute.')
  await userEvent.fill(screen.getByLabelText('Touches'), 'middleware/rate.ts')
  await userEvent.fill(screen.getByLabelText('Exit gate'), 'pnpm test green')
  await userEvent.fill(screen.getByLabelText('Out of scope'), 'Auth changes.')

  await userEvent.click(screen.getByRole('button', { name: 'Create task' }))
  await expect.element(page.getByRole('button', { name: 'Confirm' })).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  await expect.element(page.getByRole('button', { name: 'Create task' })).toBeInTheDocument()

  for (const [url] of fetchMock.mock.calls) {
    expect(url).toBe('/api/board')
  }
  expect(screen.queryByRole('alert')).toBeNull()
})

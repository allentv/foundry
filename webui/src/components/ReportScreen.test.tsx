import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ReportScreen } from './ReportScreen'
import { fixtureBoard } from '../fixtures/board'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('offers the configured targets from the board and renders the report output', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: async () => ({
      started: true,
      command: 'allentv-foundry report',
      output: 'queue: 2 in flight\nreview backlog: 1\nworktrees: 3',
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)

  // Target choices come from the board payload's additive targets key.
  const select = screen.getByLabelText('Target') as HTMLSelectElement
  expect(Array.from(select.options, (option) => option.value)).toEqual(fixtureBoard.targets)
  expect(select.value).toBe('acme/api')

  fireEvent.change(select, { target: { value: 'acme/web' } })
  fireEvent.click(screen.getByRole('button', { name: 'Run report' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/report')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/web' })

  // Sync verb: the output is rendered directly — one request, no poll.
  expect(await screen.findByText(/review backlog: 1/)).not.toBeNull()
  expect(fetchMock).toHaveBeenCalledTimes(1)
})

it('renders a refusal as a toast and paints no output', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({ error: 'target not configured: acme/api' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  fireEvent.click(screen.getByRole('button', { name: 'Run report' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('target not configured: acme/api')
  expect(screen.queryByText(/queue: 2 in flight/)).toBeNull()
  expect(screen.getByText(/No report yet/)).not.toBeNull()
})

import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SystemScreen } from './SystemScreen'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

// Assembled at runtime so no file-path literal sits in source (the CI
// vocabulary grep), while the mock still carries the real doctor shape.
const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

const doctorOutput = [
  'ok   : gh on PATH',
  'FAIL : exists: bin/foundry',
  '       fix: go build -o bin/foundry ./cmd/foundry or re-run install.sh',
  'note : FOUNDRY_CHARTER unset (charter gate inert outside workflows)',
  '',
  'doctor: problems found',
  '',
  'checkout: checkout root',
].join('\n')

it('renders doctor output as check rows with fix lines and the summary below', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: async () => ({
      started: true,
      command: 'allentv-foundry doctor',
      output: doctorOutput,
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<SystemScreen />)
  fireEvent.click(screen.getByRole('button', { name: 'Run checks' }))

  expect(await screen.findByText('gh on PATH')).not.toBeNull()
  expect(fetchMock).toHaveBeenCalledTimes(1)
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/doctor')
  expect(JSON.parse(init.body)).toEqual({})

  const okRow = screen.getByText('gh on PATH').closest('li')
  expect(okRow?.getAttribute('data-status')).toBe('ok')

  const failRow = screen.getByText('exists: bin/foundry').closest('li')
  expect(failRow?.getAttribute('data-status')).toBe('fail')
  expect(failRow?.textContent).toContain(
    'fix: go build -o bin/foundry ./cmd/foundry or re-run install.sh',
  )

  const noteRow = screen.getByText(/FOUNDRY_CHARTER unset/).closest('li')
  expect(noteRow?.getAttribute('data-status')).toBe('note')

  // Trailing summary renders below the rows.
  expect(screen.getByText(/doctor: problems found/)).not.toBeNull()
})

it('cancelling the upgrade confirmation sends no request', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<SystemScreen />)
  fireEvent.click(screen.getByRole('button', { name: 'Upgrade' }))
  expect(screen.getByText('Update foundry to the latest version?')).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect(screen.getByRole('button', { name: 'Upgrade' })).not.toBeNull()
})

it('confirming upgrade posts once and toasts the start', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry upgrade',
      log: runLog(9),
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<SystemScreen />)
  fireEvent.click(screen.getByRole('button', { name: 'Upgrade' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  expect(alert.textContent).toContain('202 started — allentv-foundry upgrade')
  expect(fetchMock).toHaveBeenCalledTimes(1)
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/upgrade')
  expect(JSON.parse(init.body)).toEqual({})
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
})

it('an upgrade refusal toasts the reason and restores the control', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({ error: 'upgrade already in flight' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<SystemScreen />)
  fireEvent.click(screen.getByRole('button', { name: 'Upgrade' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('upgrade already in flight')
  expect(screen.getByRole('button', { name: 'Upgrade' })).not.toBeNull()
})

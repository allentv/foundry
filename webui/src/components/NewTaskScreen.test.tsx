import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { NewTaskScreen } from './NewTaskScreen'
import { fixtureBoard } from '../fixtures/board'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

const FILLED = {
  title: 'Add rate limiting',
  scope: 'Bound requests per minute.',
  touches: 'middleware/rate.ts',
  exitGate: 'pnpm test green',
  outOfScope: 'Auth changes.',
}

function fillForm() {
  fireEvent.change(screen.getByLabelText('Title'), { target: { value: FILLED.title } })
  fireEvent.change(screen.getByLabelText('Scope'), { target: { value: FILLED.scope } })
  fireEvent.change(screen.getByLabelText('Touches'), { target: { value: FILLED.touches } })
  fireEvent.change(screen.getByLabelText('Exit gate'), { target: { value: FILLED.exitGate } })
  fireEvent.change(screen.getByLabelText('Out of scope'), { target: { value: FILLED.outOfScope } })
}

it('cancelling the inline confirmation sends no request and keeps the form', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  expect(screen.getByText(/Create task .* on acme\/api\?/)).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe(FILLED.title)
})

it('confirming posts the four sections to issue and toasts the start', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry issue acme/api "Add rate limiting"',
      log: runLog(1),
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/issue')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/api', ...FILLED })

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  expect(alert.textContent).toContain('202 started —')
  // Accepted: the form clears; the outcome arrives through the poll.
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe('')
  expect((screen.getByLabelText('Scope') as HTMLTextAreaElement).value).toBe('')
})

it('a 409 refusal toasts the reason and leaves the form untouched', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({ error: 'target not configured: acme/api' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('target not configured: acme/api')
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe(FILLED.title)
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
})

it('a 400 refusal over empty sections toasts the reason', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 400,
    json: async () => ({
      error: 'malformed body: scope, touches, exitGate and outOfScope must be non-empty',
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('must be non-empty')
  expect(fetchMock).toHaveBeenCalledTimes(1)
})

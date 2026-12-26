import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { NewTaskScreen } from './NewTaskScreen'
import { fixtureBoard } from '../fixtures/board'
import { forget } from '../persist'

afterEach(() => {
  // The draft lives in page-session memory; isolate every test from
  // whatever the previous one typed (F43).
  forget()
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

// F45: nothing is preselected — every flow that reaches the confirm
// step picks a target explicitly.
function pickTarget(slug = 'acme/api') {
  fireEvent.click(screen.getByRole('button', { name: slug }))
}

it('cancelling the inline confirmation sends no request and keeps the form', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  expect(screen.getByText(/Create task .* on acme\/api\?/)).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe(FILLED.title)
  // Focus returns to the control that opened the step (F42).
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Create task' }))
})

it('all five fields are marked required', () => {
  vi.stubGlobal('fetch', vi.fn())
  render(<NewTaskScreen board={fixtureBoard} />)
  for (const label of ['Title', 'Scope', 'Touches', 'Exit gate', 'Out of scope']) {
    expect((screen.getByLabelText(label) as HTMLInputElement).required).toBe(true)
  }
})

it('Enter in the title field opens the confirm step', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.keyDown(screen.getByLabelText('Title'), { key: 'Enter' })

  expect(screen.getByText(/Create task .* on acme\/api\?/)).not.toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
})

it('opening the confirm focuses Confirm and announces the step', () => {
  vi.stubGlobal('fetch', vi.fn())
  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))

  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Confirm' }))
  const status = screen.getByRole('status')
  expect(status.textContent).toContain('Confirm creating task on acme/api')
  expect(status.textContent).toContain('Escape')
})

it('Escape cancels the confirm and restores focus to Create task', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Confirm' }))

  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.getByRole('status').textContent).toBe('')
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Create task' }))
})

it('Cmd+Enter confirms an open confirm step', async () => {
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
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.keyDown(screen.getByRole('button', { name: 'Confirm' }), {
    key: 'Enter',
    metaKey: true,
  })

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
})

it('client validation blocks an incomplete form with plain-words errors', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))

  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()

  const expected: [string, RegExp][] = [
    ['Title', /Title is empty/],
    ['Scope', /Scope is empty/],
    ['Touches', /Touches is empty/],
    ['Exit gate', /Exit gate is empty/],
    ['Out of scope', /Out of scope is empty/],
  ]
  for (const [label, pattern] of expected) {
    const control = screen.getByLabelText(label)
    const field = control.closest('div')
    // The error sits under its named field and is wired to the control.
    expect(within(field as HTMLElement).getByText(pattern)).not.toBeNull()
    expect(control.getAttribute('aria-invalid')).toBe('true')
    const describedBy = control.getAttribute('aria-describedby')
    expect(describedBy).not.toBeNull()
    expect(document.getElementById(describedBy as string)?.textContent).toMatch(pattern)
  }

  expect(document.activeElement).toBe(screen.getByLabelText('Title'))
  expect(screen.getByRole('status').textContent).toMatch(/Title is empty/)
})

it('a disabled Create states its reason until a target is picked', () => {
  vi.stubGlobal('fetch', vi.fn())
  render(<NewTaskScreen board={fixtureBoard} />)

  const create = screen.getByRole('button', { name: 'Create task' }) as HTMLButtonElement
  expect(create.disabled).toBe(true)
  expect(create.getAttribute('aria-describedby')).toBe('new-task-create-hint')
  expect(screen.getByText('Pick a target to create the task.')).not.toBeNull()
  expect(screen.getByText('choose a target')).not.toBeNull()

  fillForm()
  fireEvent.keyDown(screen.getByLabelText('Title'), { key: 'Enter' })
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  const cell = document.getElementById('new-task-target') as HTMLElement
  expect(within(cell).getByText('Choose a target before creating the task.')).not.toBeNull()
  expect(screen.getByRole('status').textContent).toContain('Choose a target')
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'acme/api' }))
})

it('confirming posts the four sections, toasts plainly with a Board link, clears the draft', async () => {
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

  const view = render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/issue')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/api', ...FILLED })

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  // Plain message first, destination named (F44)…
  expect(alert.textContent).toContain('Task created for acme/api — track it on the board')
  // …the raw command lives only in the Run-log disclosure.
  const details = alert.querySelector('details')
  expect(details).not.toBeNull()
  const withoutLog = (alert.textContent ?? '').replace(details?.textContent ?? '', '')
  expect(withoutLog).not.toContain('allentv-foundry issue')
  expect(screen.getAllByRole('alert')).toHaveLength(1)
  const link = screen.getByRole('link', { name: 'Board' })
  expect(link.getAttribute('href')).toBe('/')
  const seen: unknown[] = []
  const listener = (event: Event) => {
    seen.push((event as CustomEvent).detail)
  }
  window.addEventListener('foundry:navigate', listener)
  fireEvent.click(link)
  window.removeEventListener('foundry:navigate', listener)
  expect(seen).toEqual(['board'])

  // Accepted: the form clears and the draft is forgotten (F43).
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe('')
  view.unmount()
  render(<NewTaskScreen board={fixtureBoard} />)
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe('')
  // Only the draft clears — the chosen target persists.
  expect(screen.getByRole('button', { name: 'acme/api' }).getAttribute('aria-pressed')).toBe('true')
})

it('while sending the confirm reads Creating… and the card is aria-busy', async () => {
  const gate = Promise.withResolvers<unknown>()
  const fetchMock = vi.fn().mockImplementation(() => gate.promise)
  vi.stubGlobal('fetch', fetchMock)

  const view = render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const busyButton = await screen.findByRole('button', { name: 'Creating…' })
  expect(busyButton.querySelector('svg')).not.toBeNull()
  expect(view.container.querySelector('[aria-busy="true"]')).not.toBeNull()

  gate.resolve({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry issue acme/api "Add rate limiting"',
      log: runLog(2),
    }),
  })
  await screen.findByRole('alert')
})

it('a 409 refusal keeps the confirm open with the reason, and Escape closes it', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({ error: 'target not configured: acme/api' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('target not configured: acme/api')
  // F50: the confirm step stays open, keystrokes intact…
  expect(screen.getByRole('button', { name: 'Confirm' })).not.toBeNull()
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe(FILLED.title)
  // …and Escape closes it.
  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect(fetchMock).toHaveBeenCalledTimes(1)
})

it('keeps a single screen-level toast slot through a target removal', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce({
      ok: true,
      status: 202,
      json: async () => ({
        started: true,
        command: 'allentv-foundry issue acme/api "Add rate limiting"',
        log: runLog(3),
      }),
    })
    .mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({
        started: true,
        command: 'allentv-foundry target remove acme/web',
        output: 'acme/web',
      }),
    })
  vi.stubGlobal('fetch', fetchMock)

  render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  fireEvent.click(screen.getByRole('button', { name: 'Create task' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await screen.findByRole('alert')

  fireEvent.click(screen.getByRole('button', { name: 'Remove acme/web' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await waitFor(() =>
    expect(screen.getByRole('alert').textContent).toContain('Target removed — acme/web'),
  )
  // One screen-level slot — the picker never adds a second region (F46).
  expect(screen.getAllByRole('alert')).toHaveLength(1)
})

it('the draft and the chosen target survive a tab switch', () => {
  vi.stubGlobal('fetch', vi.fn())
  const first = render(<NewTaskScreen board={fixtureBoard} />)
  fillForm()
  pickTarget()
  first.unmount()

  render(<NewTaskScreen board={fixtureBoard} />)
  expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe(FILLED.title)
  expect((screen.getByLabelText('Exit gate') as HTMLTextAreaElement).value).toBe(FILLED.exitGate)
  expect(screen.getByRole('button', { name: 'acme/api' }).getAttribute('aria-pressed')).toBe('true')
})

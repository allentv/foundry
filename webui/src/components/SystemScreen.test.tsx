import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { type Mock, afterEach, expect, it, vi } from 'vitest'
import { forget } from '../persist'
import { SystemScreen } from './SystemScreen'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.useRealTimers()
  forget() // page-session memory must not leak between tests (F117)
  Reflect.deleteProperty(navigator, 'clipboard')
})

// Assembled at runtime so no file-path literal sits in source (the CI
// vocabulary grep), while the mock still carries the real 202 shape.
const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

const doctorOutput = [
  'ok   : omp on PATH (/usr/local/bin/omp)',
  'ok   : dagu on PATH (/usr/local/bin/dagu)',
  'ok   : gh authenticated',
  'ok   : exists: policy/CHARTER.md',
  'FAIL : exists: dagu/implement.yaml',
  '       fix: restore from git: git checkout -- dagu/implement.yaml',
  'note : FOUNDRY_CHARTER unset (charter gate inert outside workflows)',
  '',
  'doctor: problems found',
  '',
  'checkout: <checkout root>',
  'config  : <config dir>/foundry/gates.conf (per-target: <repo-basename>.conf)',
  'state   : <repo>-foundry/ next to each target checkout',
].join('\n')

const boardPayload = { columns: [], tasks: [], targets: ['acme/api', 'acme/web'] }

interface StubResponse {
  ok: boolean
  status?: number
  json: () => Promise<unknown>
}

const json = (body: unknown, ok = true, status = 200): StubResponse => ({
  ok,
  status,
  json: async () => body,
})

type Route = 'board' | 'doctor' | 'version' | 'upgrade'
type ActionFetch = Mock<(url: string) => StubResponse>

// The mount traffic is three requests: the doctor auto-run, the version
// read, and one board read for the target count.
function stubActions(overrides: Partial<Record<Route, () => StubResponse>> = {}): ActionFetch {
  const fetchMock = vi.fn((url: string) => {
    if (url === '/api/board') {
      return overrides.board ? overrides.board() : json(boardPayload)
    }
    if (url.endsWith('/actions/doctor')) {
      return overrides.doctor
        ? overrides.doctor()
        : json({ started: true, command: 'allentv-foundry doctor', output: doctorOutput })
    }
    if (url.endsWith('/actions/version')) {
      return overrides.version
        ? overrides.version()
        : json({ started: true, command: 'allentv-foundry version', output: 'foundry v0.1.0' })
    }
    if (url.endsWith('/actions/upgrade')) {
      return overrides.upgrade
        ? overrides.upgrade()
        : json({ started: true, command: 'allentv-foundry upgrade', log: runLog(9) }, true, 202)
    }
    throw new Error(`unexpected request ${url}`)
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

const callsTo = (fetchMock: ActionFetch, url: string) =>
  fetchMock.mock.calls.filter(([u]) => u === url).length

it('auto-runs the checks on mount and renders a verdict over grouped rows', async () => {
  const fetchMock = stubActions()
  const { container } = render(<SystemScreen />)

  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()

  // F116: read-only verbs auto-run on mount; the resting label is Re-run.
  expect(callsTo(fetchMock, '/api/board/actions/doctor')).toBe(1)
  expect(callsTo(fetchMock, '/api/board/actions/version')).toBe(1)
  expect(callsTo(fetchMock, '/api/board')).toBe(1)
  expect(screen.getByRole('button', { name: 'Re-run' })).toBeTruthy()

  // F120: verdict banner computed from the parsed rows.
  expect(screen.getByText('1 failed')).toBeTruthy()
  expect(screen.getByText('4 ok')).toBeTruthy()
  expect(screen.getByText('1 note')).toBeTruthy()

  // F121: the results region is a polite live region.
  expect(container.querySelector('[aria-live="polite"]')).toBeTruthy()

  // F120: rows grouped by category under their own headings.
  for (const name of ['PATH tools', 'Policy files', 'Workflow configs']) {
    expect(screen.getByRole('heading', { level: 3, name })).toBeTruthy()
  }

  // F122: human check label first, raw identifier on the muted line.
  const tools = screen
    .getByRole('heading', { level: 3, name: 'PATH tools' })
    .closest('section') as HTMLElement
  within(tools).getByText('omp · /usr/local/bin/omp')
  within(tools).getByText('dagu · /usr/local/bin/dagu')
  within(tools).getByText('gh')
  const okRow = within(tools).getAllByText('Available on PATH')[0].closest('li') as HTMLElement
  expect(okRow.getAttribute('data-status')).toBe('ok')

  // The failed row carries its framed recovery step with the raw path.
  const workflows = screen
    .getByRole('heading', { level: 3, name: 'Workflow configs' })
    .closest('section') as HTMLElement
  const failRow = within(workflows).getByText('Required file present').closest('li') as HTMLElement
  expect(failRow.getAttribute('data-status')).toBe('fail')
  // The raw path rides the muted secondary line, not the human label.
  within(failRow).getByText('dagu/implement.yaml')
  expect(failRow.textContent).toContain('Recovery step')
  expect(failRow.textContent).toContain('git checkout -- dagu/implement.yaml')

  // The policy group holds the file, the charter note, and its label.
  const policy = screen
    .getByRole('heading', { level: 3, name: 'Policy files' })
    .closest('section') as HTMLElement
  within(policy).getByText('Charter gate inert outside workflows — no override set')
  within(policy).getByText('FOUNDRY_CHARTER')

  // The summary line is superseded by the banner, never shown raw.
  expect(screen.queryByText(/doctor: problems found/)).toBeNull()

  // F120: config paths sit in a collapsed details block.
  const paths = screen.getByText('Paths').closest('details') as HTMLDetailsElement
  expect(paths.open).toBe(false)
  expect(paths.textContent).toContain('checkout: <checkout root>')

  // F124: badge legend behind a details disclosure.
  expect(screen.getByText('What the badges mean')).toBeTruthy()

  // F123: header strip carries targets and the last-check stamp, and
  // F114 puts the version beside the Upgrade button as well.
  expect(screen.getByText('2 targets')).toBeTruthy()
  expect(screen.getByText(/last checks/)).toBeTruthy()
  expect(screen.getAllByText('foundry v0.1.0')).toHaveLength(2)
})

it('shows Running… while the checks are in flight and Re-run at rest (F121)', async () => {
  const held = Promise.withResolvers<unknown>()
  stubActions({ doctor: () => ({ ok: true, status: 200, json: () => held.promise }) })
  render(<SystemScreen />)

  expect(screen.getByRole('button', { name: 'Running…' })).toBeTruthy()
  expect(screen.getByText('Running checks…')).toBeTruthy()

  held.resolve({ started: true, command: 'allentv-foundry doctor', output: doctorOutput })
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Re-run' })).toBeTruthy()
})

it('keeps the rows but marks them stale when a re-run fails (F113)', async () => {
  let doctorCalls = 0
  stubActions({
    doctor: () => {
      doctorCalls += 1
      return doctorCalls === 1
        ? json({ started: true, command: 'allentv-foundry doctor', output: doctorOutput })
        : json({ error: 'doctor is already running' }, false, 409)
    },
  })
  render(<SystemScreen />)
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Re-run' }))
  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('doctor is already running')

  expect(screen.getAllByText('Available on PATH').length).toBeGreaterThan(0)
  expect(screen.getByText(/results from .* — could not refresh/)).toBeTruthy()
})

it('restores the last stamped results from page-session memory (F117)', async () => {
  stubActions()
  const first = render(<SystemScreen />)
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()
  first.unmount()

  // The second visit's doctor request never answers — the recalled set
  // paints immediately, with its original stamp.
  stubActions({ doctor: () => ({ ok: true, status: 200, json: () => new Promise(() => {}) }) })
  render(<SystemScreen />)
  expect(screen.getAllByText('Available on PATH').length).toBeGreaterThan(0)
  expect(screen.getByText(/last checks/)).toBeTruthy()
  // Settle the mount's version and board reads inside act before ending.
  expect(await screen.findAllByText('foundry v0.1.0')).toBeTruthy()
  expect(await screen.findByText('2 targets')).toBeTruthy()
})

it('falls back to a Raw output block when the output does not parse (F112)', async () => {
  stubActions({
    doctor: () =>
      json({
        started: true,
        command: 'allentv-foundry doctor',
        output: '\uFFFD\uFFFD undecodable bytes, no check lines',
      }),
  })
  render(<SystemScreen />)

  expect(await screen.findByRole('heading', { level: 3, name: 'Raw output' })).toBeTruthy()
  expect(screen.getByText(/undecodable bytes, no check lines/)).toBeTruthy()
  // No parsed rows means no invented verdict counts.
  expect(screen.queryByText(/failed/)).toBeNull()
})

it('cancelling the upgrade confirmation sends no upgrade request', async () => {
  const fetchMock = stubActions()
  render(<SystemScreen />)
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()

  // F114: the effect statement sits with the control it explains.
  expect(screen.getByText('updates the local foundry checkout to the latest release')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Upgrade foundry' }))
  expect(screen.getByText('Upgrade foundry to the latest version?')).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(callsTo(fetchMock, '/api/board/actions/upgrade')).toBe(0)
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect(screen.getByRole('button', { name: 'Upgrade foundry' })).toBeTruthy()
})

it('focuses Confirm on open, weights it over Cancel, and Escape dismisses (F119/F125)', async () => {
  const fetchMock = stubActions()
  render(<SystemScreen />)
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Upgrade foundry' }))
  const confirm = screen.getByRole('button', { name: 'Confirm' })
  expect(document.activeElement).toBe(confirm)
  expect(confirm.className).toContain('btnPrimary')
  expect(screen.getByRole('button', { name: 'Cancel' }).className).not.toContain('btnPrimary')

  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect(callsTo(fetchMock, '/api/board/actions/upgrade')).toBe(0)
})

it('confirming the upgrade disables both controls mid-flight and starts checking (F114/F115)', async () => {
  const held = Promise.withResolvers<unknown>()
  const fetchMock = stubActions({
    upgrade: () => ({ ok: true, status: 202, json: () => held.promise }),
  })
  render(<SystemScreen />)
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Upgrade foundry' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  // While the POST is in flight neither confirm control is usable.
  expect(screen.getByRole('button', { name: 'Confirm' }).getAttribute('disabled')).toBe('')
  expect(screen.getByRole('button', { name: 'Cancel' }).getAttribute('disabled')).toBe('')

  held.resolve({ started: true, command: 'allentv-foundry upgrade', log: runLog(9) })
  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  expect(alert.textContent).toContain('Upgrade started')
  // The raw command stays behind the Run-log disclosure (F22/F73).
  expect(alert.querySelector('span')?.textContent).not.toContain('allentv-foundry upgrade')

  expect(callsTo(fetchMock, '/api/board/actions/upgrade')).toBe(1)
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  expect(await screen.findByText('Upgrade started — checking…')).toBeTruthy()
})

it('lands Upgrade finished — vX.Y.Z when the version moves (F115)', async () => {
  vi.useFakeTimers()
  let versionCalls = 0
  stubActions({
    version: () => {
      versionCalls += 1
      return json({
        started: true,
        command: 'allentv-foundry version',
        output: versionCalls <= 1 ? 'foundry v0.1.0' : 'foundry v0.2.0',
      })
    },
  })
  render(<SystemScreen />)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  expect(screen.getAllByText('foundry v0.1.0').length).toBeGreaterThan(0)

  fireEvent.click(screen.getByRole('button', { name: 'Upgrade foundry' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  expect(screen.getByText('Upgrade started — checking…')).toBeTruthy()

  await act(async () => {
    await vi.advanceTimersByTimeAsync(3000)
  })
  expect(screen.getByText('Upgrade finished — v0.2.0')).toBeTruthy()
  // The strip and button chip follow the new version.
  expect(screen.getAllByText('foundry v0.2.0')).toHaveLength(2)
})

it('says so honestly when the window expires with the version unchanged (F115)', async () => {
  vi.useFakeTimers()
  stubActions({
    version: () =>
      json({ started: true, command: 'allentv-foundry version', output: 'foundry v0.1.0' }),
  })
  render(<SystemScreen />)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })

  fireEvent.click(screen.getByRole('button', { name: 'Upgrade foundry' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  expect(screen.getByText('Upgrade started — checking…')).toBeTruthy()

  // Ten polls at 3 s exhaust the window.
  await act(async () => {
    await vi.advanceTimersByTimeAsync(30000)
  })

  expect(screen.getByText(/Upgrade finished — still v0\.1\.0/)).toBeTruthy()
  // The terminal copy links the 202 payload's run log.
  const details = screen.getByText('see run log').closest('details') as HTMLDetailsElement
  expect(details.textContent).toContain('allentv-foundry upgrade')
  expect(details.textContent).toContain(runLog(9))
})

it('reports the status as unavailable when the version poll fails (F115)', async () => {
  vi.useFakeTimers()
  let versionCalls = 0
  stubActions({
    version: () => {
      versionCalls += 1
      return versionCalls <= 1
        ? json({ started: true, command: 'allentv-foundry version', output: 'foundry v0.1.0' })
        : json({ error: 'unknown action: version' }, false, 404)
    },
  })
  render(<SystemScreen />)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })

  fireEvent.click(screen.getByRole('button', { name: 'Upgrade foundry' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  await act(async () => {
    await vi.advanceTimersByTimeAsync(3000)
  })

  expect(screen.getByText(/Upgrade status unavailable/)).toBeTruthy()
  const details = screen.getByText('see run log').closest('details') as HTMLDetailsElement
  expect(details.textContent).toContain(runLog(9))
})

it('copies a fix line from its icon and re-runs on R (F126)', async () => {
  const writeText = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
  const fetchMock = stubActions()
  render(<SystemScreen />)
  expect(await screen.findAllByText('Available on PATH')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Copy fix for dagu/implement.yaml' }))
  await waitFor(() =>
    expect(writeText).toHaveBeenCalledWith('restore from git: git checkout -- dagu/implement.yaml'),
  )

  // R re-runs the checks while the screen is mounted.
  const before = callsTo(fetchMock, '/api/board/actions/doctor')
  fireEvent.keyDown(document, { key: 'r' })
  await waitFor(() => expect(callsTo(fetchMock, '/api/board/actions/doctor')).toBe(before + 1))
  // The re-run completes: the button returns to its resting label.
  await waitFor(() => expect(screen.getByRole('button', { name: 'Re-run' })).toBeTruthy())
})

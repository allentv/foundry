import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ReportScreen, parseReport } from './ReportScreen'
import { fixtureBoard } from '../fixtures/board'
import { forget } from '../persist'

// The CLI report shape (internal/dispatch/report.go): a title line, then
// the three `## ` sections with `label: N open` counts, a draft PR detail
// line, and `path  hash` worktree rows.
const REPORT = [
  '# Foundry in-flight report — 2026-12-25 10:00 UTC',
  '',
  '## Issues',
  '  factory: 12 open',
  '  factory:needs-info: 1 open',
  '  factory:ready: 3 open',
  '',
  '## PRs',
  '  factory:review: 5 open',
  '  #7 [draft] foundry: #42',
  '',
  '## Worktrees',
  '/work/repo  abc1234',
  '/work/repo-foundry/worktrees/job-42  def5678',
  '',
].join('\n')

function okOutput(output: string) {
  return {
    ok: true,
    status: 200,
    json: async () => ({ started: true, command: 'allentv-foundry report', output }),
  }
}

beforeEach(() => {
  // The report cache is module-level (persist.ts); a late keep() from
  // the previous test's final state flush must not leak into the next
  // render — each test starts from an empty cache.
  forget()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  forget()
})

it('auto-runs on mount and renders a stamped, structured report with raw output behind a disclosure', async () => {
  const fetchMock = vi.fn().mockResolvedValue(okOutput(REPORT))
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)

  // Target choices come from the board payload's additive targets key.
  const select = screen.getByLabelText('Target') as HTMLSelectElement
  expect(Array.from(select.options, (option) => option.value)).toEqual(fixtureBoard.targets)
  expect(select.value).toBe('acme/api')

  // Decided 2026-12-26: read-only verb auto-runs on mount (F103/F106).
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/report')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/api' })

  // Structured primary: three labeled sections with count badges (F105).
  expect(await screen.findByText('Issues', { selector: 'h3' })).not.toBeNull()
  expect(screen.getByText('PRs', { selector: 'h3' })).not.toBeNull()
  expect(screen.getByText('Worktrees', { selector: 'h3' })).not.toBeNull()
  expect(screen.getByText('factory:ready')).not.toBeNull()
  expect(screen.getByText('3 open')).not.toBeNull()
  expect(screen.getByText('#7 foundry: #42')).not.toBeNull()
  expect(screen.getByText('draft')).not.toBeNull()
  expect(screen.getByText('/work/repo')).not.toBeNull()
  expect(screen.getByText('abc1234')).not.toBeNull()

  // Raw dump one disclosure away — never the primary reading.
  const raw = screen.getByText('Raw output').closest('details')
  expect(raw?.textContent).toContain('# Foundry in-flight report')

  // Per-target header stamp (F100) and the freshness line (F104).
  expect(screen.getByText(/Report for acme\/api · run at \d{2}:\d{2}:\d{2}/)).not.toBeNull()
  expect(screen.getByText(/generated \d{2}:\d{2}:\d{2} · \d+s ago/)).not.toBeNull()
  expect(screen.queryByText('stale')).toBeNull()
})

it('never shows the previous target’s report under a new target', async () => {
  let settleSecond: ((value: unknown) => void) | undefined
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(okOutput(REPORT))
    .mockImplementationOnce(() => {
      const { promise, resolve } = Promise.withResolvers<unknown>()
      settleSecond = resolve
      return promise
    })
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  expect(await screen.findByText('Issues', { selector: 'h3' })).not.toBeNull()
  expect(screen.getByText(/Report for acme\/api ·/)).not.toBeNull()

  fireEvent.change(screen.getByLabelText('Target'), { target: { value: 'acme/web' } })

  // The old report is gone the instant the target changes…
  expect(screen.queryByText('Issues', { selector: 'h3' })).toBeNull()
  expect(screen.queryByText(/Report for acme\/api/)).toBeNull()
  expect(screen.getByText(/Running the report/)).not.toBeNull()

  // …and the auto-run for the new target is already in flight.
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ target: 'acme/web' })

  settleSecond?.(okOutput('# acme/web report'))
  await waitFor(() => expect(screen.getByText(/Report for acme\/web ·/)).not.toBeNull())
  expect(screen.queryByText(/Report for acme\/api/)).toBeNull()
})

it('shows Running… with a Cancel button while sending and aborts the request on cancel', async () => {
  const fetchMock = vi.fn().mockImplementation((_url: string, init: RequestInit) => {
    const { promise, reject } = Promise.withResolvers<Response>()
    init.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    return promise
  })
  vi.stubGlobal('fetch', fetchMock)

  const { container } = render(<ReportScreen board={fixtureBoard} />)
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))

  const cancel = screen.getByRole<HTMLButtonElement>('button', { name: 'Cancel' })
  expect(cancel.disabled).toBe(false)
  expect(screen.getByText('Running…')).not.toBeNull()
  const region = container.querySelector('#report-output')
  expect(region?.getAttribute('aria-busy')).toBe('true')

  fireEvent.click(cancel)
  await waitFor(() =>
    expect((fetchMock.mock.calls[0][1] as RequestInit).signal?.aborted).toBe(true),
  )
  await waitFor(() =>
    // Label-agnostic on purpose: a cached report for this target shows
    // 'Re-run'; the contract here is that the button is usable again.
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: /Run report|Re-run/ }).disabled,
    ).toBe(false),
  )
  expect(screen.queryByText('Running…')).toBeNull()
  expect(region?.getAttribute('aria-busy')).toBe('false')
  // A cancelled run is not a failure — no error toast.
  expect(screen.queryByRole('alert')).toBeNull()
})

it('announces the completed report through a status region', async () => {
  const fetchMock = vi.fn().mockResolvedValue(okOutput(REPORT))
  vi.stubGlobal('fetch', fetchMock)

  const { container } = render(<ReportScreen board={fixtureBoard} />)
  await screen.findByText('Issues', { selector: 'h3' })

  const status = screen.getByRole('status')
  expect(status.textContent).toContain('Report ready for acme/api')
  expect(container.querySelector('#report-output')?.getAttribute('aria-busy')).toBe('false')
})

it('aborts the in-flight run when the screen unmounts', async () => {
  let signal: AbortSignal | null | undefined
  const fetchMock = vi.fn().mockImplementation((_url: string, init: RequestInit) => {
    const { promise, reject } = Promise.withResolvers<Response>()
    signal = init.signal
    init.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    return promise
  })
  vi.stubGlobal('fetch', fetchMock)

  const { unmount } = render(<ReportScreen board={fixtureBoard} />)
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  expect(signal?.aborted).toBe(false)

  unmount()
  expect(signal?.aborted).toBe(true)
})

it('re-renders the cached report on return and offers Re-run', async () => {
  const fetchMock = vi.fn().mockResolvedValue(okOutput(REPORT))
  vi.stubGlobal('fetch', fetchMock)

  const first = render(<ReportScreen board={fixtureBoard} />)
  await first.findByText('Issues', { selector: 'h3' })
  first.unmount()
  fetchMock.mockClear()

  render(<ReportScreen board={fixtureBoard} />)
  // The cached snapshot paints synchronously — no empty flash (F103)…
  expect(screen.getByText('Issues', { selector: 'h3' })).not.toBeNull()
  expect(screen.getByText(/Report for acme\/api ·/)).not.toBeNull()
  // …the mount auto-run refreshes it (F106)…
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  // …and the button reads Re-run once the run settles (F106).
  const button = await screen.findByRole<HTMLButtonElement>('button', { name: 'Re-run' })
  expect(button.disabled).toBe(false)
})

it('flags a report older than 60 seconds stale with a one-click re-run', async () => {
  const base = Date.now()
  const nowSpy = vi.spyOn(Date, 'now').mockReturnValue(base)
  const fetchMock = vi.fn().mockResolvedValue(okOutput(REPORT))
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  await screen.findByText('Issues', { selector: 'h3' })
  expect(screen.queryByText('stale')).toBeNull()

  nowSpy.mockReturnValue(base + 61_000)
  await waitFor(() => expect(screen.getByText('stale')).not.toBeNull(), { timeout: 4000 })
  expect(screen.getByText(/generated \d{2}:\d{2}:\d{2} · 1m ago/)).not.toBeNull()
  // The stale marker carries its own one-click re-run next to the main one.
  expect(screen.getAllByRole('button', { name: 'Re-run' })).toHaveLength(2)
})

it('marks the previous report stale after a failed re-run, with plain-language copy', async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(okOutput(REPORT))
    .mockRejectedValueOnce(new TypeError('Failed to fetch'))
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  await screen.findByText('Issues', { selector: 'h3' })

  fireEvent.click(screen.getByRole('button', { name: 'Re-run' }))
  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain("Couldn't reach the local board — is the dashboard running?")

  // The previous output stays, clearly marked as previous (F110).
  expect(screen.getByText('Issues', { selector: 'h3' })).not.toBeNull()
  expect(
    screen.getByText(/Showing previous report from \d{2}:\d{2} — re-run failed/),
  ).not.toBeNull()
  expect(screen.getByText('stale')).not.toBeNull()
})

it('renders a refusal as a toast and paints no output', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status: 409,
    json: async () => ({ error: 'target not configured: acme/api' }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('target not configured: acme/api')
  expect(screen.queryByText('Issues', { selector: 'h3' })).toBeNull()
  expect(screen.getByText(/No report yet/)).not.toBeNull()
})

it('falls back to raw output when the report cannot be parsed', async () => {
  const fetchMock = vi.fn().mockResolvedValue(okOutput('cannot run report: exit status 1'))
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  const pre = await screen.findByText('cannot run report: exit status 1')
  expect(pre.tagName).toBe('PRE')
  expect(screen.queryByRole('heading', { level: 3 })).toBeNull()
  expect(screen.queryByText('Raw output')).toBeNull()
})

it('names why the run button is disabled while targets load', async () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={null} />)
  const button = screen.getByRole<HTMLButtonElement>('button', { name: 'Run report' })
  expect(button.disabled).toBe(true)
  const describedBy = button.getAttribute('aria-describedby')
  expect(describedBy).not.toBeNull()
  expect(document.getElementById(describedBy ?? '')?.textContent).toBe('Loading targets…')
  expect(fetchMock).not.toHaveBeenCalled()
})

it('points zero-target users at New task instead of a dead end', async () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={{ ...fixtureBoard, targets: [] }} />)
  const button = screen.getByRole<HTMLButtonElement>('button', { name: 'Run report' })
  expect(button.disabled).toBe(true)
  const describedBy = button.getAttribute('aria-describedby')
  expect(describedBy).not.toBeNull()
  expect(document.getElementById(describedBy ?? '')?.textContent).toBe(
    'No targets configured — add one under New task',
  )
  // No misleading "run one" copy for a screen that cannot run one.
  expect(screen.queryByText(/No report yet/)).toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
})

it('contrasts report with run and review under the target select', async () => {
  const fetchMock = vi.fn().mockResolvedValue(okOutput(REPORT))
  vi.stubGlobal('fetch', fetchMock)

  render(<ReportScreen board={fixtureBoard} />)
  const select = screen.getByLabelText('Target')
  expect(select.getAttribute('title')).toContain('Run: start tasks')
  expect(
    screen.getByText(
      /Report is a read-only snapshot — Run starts tasks, Review handles draft pull requests/,
    ),
  ).not.toBeNull()
  // The select itself points at the same hint.
  expect(select.getAttribute('aria-describedby')).toBe('report-hint')
})

it('parses the runner-decorated stdout the CLI actually emits (F105)', () => {
  // What the sync action really captures: the report sits inside the
  // runner transcript, every line tree-prefixed.
  const transcript = [
    'Succeeded · 2026-12-26T14:39:56.991+11:00',
    '',
    'dag: report (6.7s)',
    '│log: /state/dagu/logs/report/dag-run.out',
    '│report (6.7s) [succeeded]',
    '│stdout: /state/report.out',
    '│# Foundry in-flight report — 2026-12-26 03:39 UTC',
    '│## Issues',
    '│factory: 2 open',
    '│factory:needs-info: 1 open',
    '│## PRs',
    '│factory:review: 1 open',
    '│#42 [draft] Add health endpoint',
    '│## Worktrees',
    '│/home/dev/foundry  3f2a1bc',
  ].join('\n')

  const parsed = parseReport(transcript)
  expect(parsed).not.toBeNull()
  expect(parsed?.map((section) => section.title)).toEqual(['Issues', 'PRs', 'Worktrees'])
  expect(parsed?.[0].rows).toEqual([
    { label: 'factory', badge: '2 open' },
    { label: 'factory:needs-info', badge: '1 open' },
  ])
  expect(parsed?.[1].rows[1]).toMatchObject({ label: '#42 Add health endpoint', badge: 'draft' })

  // Unshaped noise still falls back to raw-only rather than a broken
  // layout: no section headings anywhere yields null.
  expect(parseReport('just a failure line: exit status 1')).toBeNull()
})

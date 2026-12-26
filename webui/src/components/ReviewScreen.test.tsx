import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ReviewScreen } from './ReviewScreen'
import { fixtureBoard, reviewBoard } from '../fixtures/board'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const runLog = (n: number) => `/home/allen/.local/state/foundry/runs/${n}.log`

function rowFor(target: string): HTMLElement {
  const row = screen.getByText(target).closest('li')
  if (!row) {
    throw new Error(`no review row for ${target}`)
  }
  return row
}

it('lists in-review pull requests, keyed by the PR number from the URL', () => {
  render(<ReviewScreen board={reviewBoard} />)

  const first = rowFor('acme/web#40')
  const firstLink = within(first).getByRole('link', { name: 'Review pull request' })
  expect(firstLink.getAttribute('href')).toBe('https://github.com/acme/web/pull/40')

  // The second child's issue id is #33 but its PR is #51: the row — and
  // later the action target — come from the pull-request URL.
  const second = rowFor('acme/api#51')
  const secondLink = within(second).getByRole('link', { name: 'Review pull request' })
  expect(secondLink.getAttribute('href')).toBe('https://github.com/acme/api/pull/51')
  expect(screen.queryByText('acme/api#33')).toBeNull()

  expect(screen.getAllByRole('listitem')).toHaveLength(2)
})

it('cancelling the inline confirmation sends no request', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  const row = rowFor('acme/web#40')
  fireEvent.click(within(row).getByRole('button', { name: 'Review' }))
  expect(within(row).getByText('Run review for acme/web#40?')).not.toBeNull()

  fireEvent.click(within(row).getByRole('button', { name: 'Cancel' }))
  expect(fetchMock).not.toHaveBeenCalled()
  expect(within(row).getByRole('button', { name: 'Review' })).not.toBeNull()
})

it('confirming posts review with the PR number as the target', async () => {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 202,
    json: async () => ({
      started: true,
      command: 'allentv-foundry review /home/allen/work/web 51',
      log: runLog(51),
    }),
  })
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={reviewBoard} />)
  const row = rowFor('acme/api#51')
  fireEvent.click(within(row).getByRole('button', { name: 'Review' }))
  fireEvent.click(within(row).getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/board/actions/review')
  expect(JSON.parse(init.body)).toEqual({ target: 'acme/api#51' })

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('202 started —')
})

it('renders the empty state when the backlog is empty', () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)

  render(<ReviewScreen board={fixtureBoard} />)
  expect(screen.getByText('The review queue is empty.')).not.toBeNull()
  expect(screen.queryByRole('button', { name: 'Review' })).toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
})

import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { FolderBrowser } from './FolderBrowser'
import { fixtureListing } from '../fixtures/board'
import type { FSListing } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const okJson = (body: unknown) => ({ ok: true, status: 200, json: async () => body })
const refusal = (body: unknown) => ({ ok: false, status: 409, json: async () => body })

// A listing whose only checkout is not yet configured — the add-flow
// fixture (the shared fixtureListing's checkout is already configured).
const newCheckoutListing: FSListing = {
  path: '/srv',
  truncated: false,
  entries: [{ name: 'repo', dir: true, checkout: true, slug: 'acme/new' }],
}

// openBrowser stubs fetch, queues the bodies for the calls that happen
// during the initial render (the listing GET), and only then mounts —
// the effect fires its fetch synchronously inside render's act.
function openBrowser(...initial: unknown[]) {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  for (const body of initial) {
    fetchMock.mockResolvedValueOnce(okJson(body))
  }
  const onAdded = vi.fn()
  const onOpenChange = vi.fn()
  render(<FolderBrowser open onOpenChange={onOpenChange} onAdded={onAdded} />)
  return { fetchMock, onAdded, onOpenChange }
}

it('lists the home directory with slugs and renders hostile names as text', async () => {
  const { fetchMock } = openBrowser(fixtureListing)

  expect(await screen.findByRole('button', { name: 'api acme/api' })).not.toBeNull()
  expect(screen.getByRole('button', { name: 'notes folder' })).not.toBeNull()
  expect(screen.getAllByText('folder')).toHaveLength(2)
  // A checkout without a usable origin is called out as such.
  expect(screen.getByText('no origin remote')).not.toBeNull()
  // The hostile entry name reaches the DOM as literal text.
  expect(screen.getByText('<img onerror=alert(1)>')).not.toBeNull()
  // Browsing only ever GETs the listing.
  expect(fetchMock).toHaveBeenCalledTimes(1)
  expect(fetchMock.mock.calls[0][0]).toBe('/api/board/fs')
})

it('navigates into folders through the listing endpoint and shows the empty state', async () => {
  const { fetchMock } = openBrowser(fixtureListing)
  fetchMock.mockResolvedValueOnce(
    okJson({ path: '/home/dev/notes', truncated: false, entries: [] }),
  )

  fireEvent.click(await screen.findByRole('button', { name: /notes folder/ }))
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/board/fs?path=${encodeURIComponent('/home/dev/notes')}`,
    ),
  )
  expect(await screen.findByText('This folder is empty.')).not.toBeNull()
})

it('the editable path bar loads an absolute path on Enter', async () => {
  const { fetchMock } = openBrowser(fixtureListing)

  const pathBar = await screen.findByLabelText('Directory path')
  fireEvent.change(pathBar, { target: { value: '/srv' } })
  fireEvent.keyDown(pathBar, { key: 'Enter' })
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(`/api/board/fs?path=${encodeURIComponent('/srv')}`),
  )
})

it('selecting a checkout surfaces the auto-populated slug before any request', async () => {
  const { fetchMock } = openBrowser(fixtureListing)

  fireEvent.click(await screen.findByRole('button', { name: 'api acme/api' }))
  // The slug now shows twice: the entry's badge and the selection
  // footer that precedes any request.
  expect(screen.getAllByText('acme/api')).toHaveLength(2)
  expect(screen.getByText('/home/dev/api')).not.toBeNull()
  expect(screen.getByRole('button', { name: 'Add target' })).not.toBeNull()
  // Nothing mutating was sent while browsing.
  const posts = fetchMock.mock.calls.filter(([url]) => String(url).includes('/actions/'))
  expect(posts).toHaveLength(0)
})

it('cancelling the inline confirmation sends nothing', async () => {
  const { fetchMock, onAdded } = openBrowser(fixtureListing)

  fireEvent.click(await screen.findByRole('button', { name: /api acme\/api/ }))
  fireEvent.click(screen.getByRole('button', { name: 'Add target' }))
  expect(screen.getByText(/Add acme\/api from \/home\/dev\/api\?/)).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByText(/Add acme\/api from/)).toBeNull()
  const posts = fetchMock.mock.calls.filter(([url]) => String(url).includes('/actions/'))
  expect(posts).toHaveLength(0)
  expect(onAdded).not.toHaveBeenCalled()
})

it('confirming posts add-target with the picked path and reports the slug', async () => {
  const { fetchMock, onAdded } = openBrowser(fixtureListing)
  fetchMock.mockResolvedValueOnce(
    okJson({
      started: true,
      command: 'allentv-foundry target add /home/dev/api',
      output: 'acme/api',
    }),
  )

  fireEvent.click(await screen.findByRole('button', { name: /api acme\/api/ }))
  fireEvent.click(screen.getByRole('button', { name: 'Add target' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  await waitFor(() => expect(onAdded).toHaveBeenCalledWith('acme/api'))
  const post = fetchMock.mock.calls.find(([url]) => String(url).includes('/actions/add-target'))
  expect(post).toBeDefined()
  expect(JSON.parse(String(post![1].body))).toEqual({ path: '/home/dev/api' })
  // Closing is the parent's concern (TargetPicker's onAdded flips the
  // open prop) — covered in TargetPicker.test.tsx.
})

it('a 409 refusal toasts inside the dialog and keeps it open', async () => {
  const { fetchMock, onAdded } = openBrowser(newCheckoutListing)
  fetchMock.mockResolvedValueOnce(refusal({ error: 'already configured: /srv/repo' }))

  fireEvent.click(await screen.findByRole('button', { name: /repo acme\/new/ }))
  fireEvent.click(screen.getByRole('button', { name: 'Add target' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('already configured: /srv/repo')
  expect(onAdded).not.toHaveBeenCalled()
  expect(screen.getByRole('dialog')).not.toBeNull()
})

it('a checkout without an origin remote cannot be added', async () => {
  const { fetchMock, onAdded } = openBrowser(fixtureListing)

  fireEvent.click(await screen.findByRole('button', { name: /orphan no origin/ }))
  expect(screen.getByText(/no origin remote, so foundry cannot derive/)).not.toBeNull()
  expect(screen.queryByRole('button', { name: 'Add target' })).toBeNull()
  const posts = fetchMock.mock.calls.filter(([url]) => String(url).includes('/actions/'))
  expect(posts).toHaveLength(0)
  expect(onAdded).not.toHaveBeenCalled()
})

it('an unreadable folder shows the recovery error', async () => {
  const { fetchMock } = openBrowser()
  fetchMock.mockResolvedValueOnce({ ok: false, status: 404, json: async () => ({}) })

  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('Cannot read that folder')
  expect(alert.textContent).toContain('absolute directory')
})

import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { FolderBrowser } from './FolderBrowser'
import { fixtureListing } from '../fixtures/board'
import { forget } from '../persist'
import type { FSListing } from '../types'

beforeEach(() => {
  // The recents strip is session memory — every test starts without it.
  forget('folderBrowser.recents')
})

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
  const view = render(<FolderBrowser open onOpenChange={onOpenChange} onAdded={onAdded} />)
  return { fetchMock, onAdded, onOpenChange, ...view }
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
  // F64: the empty state also suggests the way out.
  expect(await screen.findByText(/This folder is empty\./)).not.toBeNull()
  expect(screen.getByText(/Press Up or check the path\./)).not.toBeNull()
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
  // The slug now shows three times: the entry's badge, the recents
  // strip (the pick seeded it), and the selection footer that
  // precedes any request.
  expect(screen.getAllByText('acme/api')).toHaveLength(3)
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

it('after a failed load, Up derives from the attempted path (F56)', async () => {
  const { fetchMock } = openBrowser(fixtureListing)
  fetchMock.mockResolvedValueOnce({ ok: false, status: 404, json: async () => ({}) })

  fireEvent.click(await screen.findByRole('button', { name: /notes folder/ }))
  await screen.findByRole('alert')

  // The bar holds the directory that failed, and Up its parent — not
  // the stale listing's parent ('/').
  expect((screen.getByLabelText('Directory path') as HTMLInputElement).value).toBe(
    '/home/dev/notes',
  )
  const up = screen.getByRole('button', { name: 'Up' }) as HTMLButtonElement
  expect(up.disabled).toBe(false)
  fireEvent.click(up)
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(`/api/board/fs?path=${encodeURIComponent('/home/dev')}`),
  )
})

it('a selected checkout offers an Open control that enters it (F57)', async () => {
  const { fetchMock } = openBrowser(fixtureListing)

  const notes = await screen.findByRole('button', { name: 'notes folder' })
  // Navigable rows carry the chevron affordance.
  expect(notes.querySelector('svg')).not.toBeNull()
  // Checkouts only gain the Open control once picked.
  expect(screen.queryByRole('button', { name: 'Open api' })).toBeNull()

  fetchMock.mockResolvedValueOnce(okJson({ path: '/home/dev/api', truncated: false, entries: [] }))
  fireEvent.click(screen.getByRole('button', { name: 'api acme/api' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Open api' }))

  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/board/fs?path=${encodeURIComponent('/home/dev/api')}`,
    ),
  )
  // Entering the checkout clears the selection behind it.
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Open api' })).toBeNull())
})

it('breadcrumb segments load their prefix and mark the current one (F58)', async () => {
  const { fetchMock } = openBrowser(fixtureListing)
  fetchMock.mockResolvedValueOnce(okJson({ path: '/home', truncated: false, entries: [] }))

  const crumbs = within(await screen.findByRole('navigation', { name: 'Breadcrumb' }))
  expect(crumbs.getAllByRole('button').map((button) => button.textContent)).toEqual([
    '/',
    'home',
    'dev',
  ])
  expect(crumbs.getByRole('button', { name: 'dev' }).getAttribute('aria-current')).toBe('true')

  fireEvent.click(crumbs.getByRole('button', { name: 'home' }))
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(`/api/board/fs?path=${encodeURIComponent('/home')}`),
  )
})

it('type-ahead jumps focus to the first matching row (F58)', async () => {
  openBrowser(fixtureListing)
  const dialog = await screen.findByRole('dialog')

  fireEvent.keyDown(dialog, { key: 'n' })
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'notes folder' }))

  // 'na' matches nothing, so the buffer restarts at this keystroke.
  fireEvent.keyDown(dialog, { key: 'a' })
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'api acme/api' }))
})

it('picking a checkout seeds a recents strip that survives remount (F58)', async () => {
  const { fetchMock, unmount } = openBrowser(fixtureListing)

  fireEvent.click(await screen.findByRole('button', { name: 'api acme/api' }))
  const strip = await screen.findByRole('list', { name: 'Recent checkouts' })

  fetchMock.mockResolvedValueOnce(okJson(fixtureListing))
  fireEvent.click(within(strip).getByRole('button', { name: 'acme/api' }))
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/board/fs?path=${encodeURIComponent('/home/dev/api')}`,
    ),
  )

  // Session memory: a fresh mount recalls the strip without a new pick.
  unmount()
  fetchMock.mockResolvedValueOnce(okJson(fixtureListing))
  render(<FolderBrowser open onOpenChange={vi.fn()} onAdded={vi.fn()} />)
  expect(await screen.findByRole('list', { name: 'Recent checkouts' })).not.toBeNull()
})

it('scrolling pages entries at offset and reports the true total (F59)', async () => {
  const paged: FSListing & { total: number } = {
    path: '/big',
    truncated: true,
    total: 5,
    entries: [
      { name: 'a', dir: true, checkout: false, slug: null },
      { name: 'b', dir: true, checkout: false, slug: null },
    ],
  }
  const { fetchMock } = openBrowser(paged)

  const list = await screen.findByRole('list', { name: 'Folder entries' })
  expect(screen.getByText('5 entries, showing 2')).not.toBeNull()

  fetchMock.mockResolvedValueOnce(
    okJson({
      path: '/big',
      truncated: false,
      total: 5,
      entries: [
        { name: 'c', dir: true, checkout: false, slug: null },
        { name: 'd', dir: true, checkout: false, slug: null },
        { name: 'e', dir: true, checkout: false, slug: null },
      ],
    }),
  )
  fireEvent.scroll(list)

  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/board/fs?path=${encodeURIComponent('/big')}&offset=2`,
    ),
  )
  expect(await screen.findByText('e')).not.toBeNull()
  // Everything is shown now — the count line retires.
  expect(screen.queryByText(/entries, showing/)).toBeNull()
})

it('configured targets badge on board and block the duplicate confirm (F60)', async () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  fetchMock.mockResolvedValueOnce(okJson(fixtureListing))
  render(<FolderBrowser open onOpenChange={vi.fn()} onAdded={vi.fn()} configured={['acme/api']} />)

  const api = await screen.findByRole('button', { name: 'api acme/api' })
  expect(within(api).getByText('on board')).not.toBeNull()

  fireEvent.click(api)
  expect(screen.getByText(/already on this board/)).not.toBeNull()
  expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
  const add = screen.getByRole('button', { name: 'Add target' }) as HTMLButtonElement
  expect(add.disabled).toBe(true)

  const posts = fetchMock.mock.calls.filter(([url]) => String(url).includes('/actions/'))
  expect(posts).toHaveLength(0)
})

it('wires the footer hint as describedby and marks the picked row aria-current (F62)', async () => {
  openBrowser(fixtureListing)
  const dialog = await screen.findByRole('dialog')

  const describedBy = dialog.getAttribute('aria-describedby')
  expect(describedBy).not.toBeNull()
  expect(document.getElementById(describedBy as string)?.textContent).toContain(
    'Select a git checkout',
  )

  // Navigation rows stay plain buttons — no pressed-toggle framing.
  const notes = await screen.findByRole('button', { name: 'notes folder' })
  expect(notes.getAttribute('aria-pressed')).toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'api acme/api' }))
  expect(screen.getByRole('button', { name: 'api acme/api' }).getAttribute('aria-current')).toBe(
    'true',
  )
  expect(document.getElementById(describedBy as string)?.textContent).toContain('/home/dev/api')
})

it('opens focused on the path input with its text pre-selected (F63)', async () => {
  openBrowser(fixtureListing)

  const pathBar = (await screen.findByLabelText('Directory path')) as HTMLInputElement
  expect(document.activeElement).toBe(pathBar)
  await waitFor(() => {
    expect(pathBar.value).toBe('/home/dev')
    expect(pathBar.selectionStart).toBe(0)
    expect(pathBar.selectionEnd).toBe('/home/dev'.length)
  })
})

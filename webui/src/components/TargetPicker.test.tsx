import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { useAction } from '../action'
import { TargetPicker } from './TargetPicker'
import { Toast } from './Toast'
import type { FSListing } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const okJson = (body: unknown) => ({ ok: true, status: 200, json: async () => body })
const refusal = (body: unknown, status = 409) => ({
  ok: false,
  status,
  json: async () => body,
})

const listing: FSListing = {
  path: '/srv',
  truncated: false,
  entries: [{ name: 'repo', dir: true, checkout: true, slug: 'acme/new' }],
}

function stubFetch() {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

it('renders one pressed pill per target and reports selection', () => {
  stubFetch()
  const onChange = vi.fn()
  render(<TargetPicker targets={['acme/api', 'acme/web']} value="acme/api" onChange={onChange} />)
  const api = screen.getByRole('button', { name: 'acme/api' })
  const web = screen.getByRole('button', { name: 'acme/web' })
  expect(api.getAttribute('aria-pressed')).toBe('true')
  expect(web.getAttribute('aria-pressed')).toBe('false')

  fireEvent.click(web)
  expect(onChange).toHaveBeenCalledWith('acme/web')
  expect(screen.getByRole('button', { name: 'Add target…' })).not.toBeNull()
})

it('an empty target list shows the empty state with the add affordance', () => {
  stubFetch()
  render(<TargetPicker targets={[]} value="" onChange={vi.fn()} />)
  expect(screen.getByText(/No target configured yet/)).not.toBeNull()
  expect(screen.getByRole('button', { name: 'Add target…' })).not.toBeNull()
})

it('cancelling a removal sends nothing and keeps the chips', () => {
  const fetchMock = stubFetch()
  render(<TargetPicker targets={['acme/api', 'acme/web']} value="acme/api" onChange={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: 'Remove acme/web' }))
  expect(screen.getByText(/Remove acme\/web from this board\?/)).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByText(/Remove acme\/web/)).toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
  expect(screen.getByRole('button', { name: 'acme/web' })).not.toBeNull()
})

it('confirming a removal posts remove-target with the slug and toasts the output', async () => {
  const fetchMock = stubFetch()
  fetchMock.mockResolvedValueOnce(
    okJson({
      started: true,
      command: 'allentv-foundry target remove /src/web',
      output: '/src/web',
    }),
  )
  render(<TargetPicker targets={['acme/api', 'acme/web']} value="acme/api" onChange={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: 'Remove acme/web' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  expect(alert.textContent).toContain('Target removed — /src/web')
  expect(JSON.parse(String(fetchMock.mock.calls[0][1].body))).toEqual({
    target: 'acme/web',
  })
})

it('a 409 removal refusal toasts the reason and leaves the picker unchanged', async () => {
  const fetchMock = stubFetch()
  fetchMock.mockResolvedValueOnce(refusal({ error: 'cannot remove the last configured target' }))
  render(<TargetPicker targets={['acme/api']} value="acme/api" onChange={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: 'Remove acme/api' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('error')
  expect(alert.textContent).toContain('cannot remove the last configured target')
  expect(screen.getByRole('button', { name: 'acme/api' })).not.toBeNull()
})

it('add flow: browser → confirm → 200 toasts, and the chip list follows the poll', async () => {
  const fetchMock = stubFetch()
  fetchMock.mockResolvedValueOnce(okJson(listing)).mockResolvedValueOnce(
    okJson({
      started: true,
      command: 'allentv-foundry target add /srv/repo',
      output: 'acme/new',
    }),
  )
  const onChange = vi.fn()
  const { rerender } = render(
    <TargetPicker targets={['acme/api']} value="acme/api" onChange={onChange} />,
  )

  fireEvent.click(screen.getByRole('button', { name: 'Add target…' }))
  fireEvent.click(await screen.findByRole('button', { name: /repo acme\/new/ }))
  fireEvent.click(screen.getByRole('button', { name: 'Add target' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  const alert = await screen.findByRole('alert')
  expect(alert.getAttribute('data-kind')).toBe('ok')
  expect(alert.textContent).toContain('Target added — acme/new')
  expect(JSON.parse(String(fetchMock.mock.calls[1][1].body))).toEqual({
    path: '/srv/repo',
  })
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

  // The board's poll delivers the new target set; the chips follow.
  rerender(<TargetPicker targets={['acme/api', 'acme/new']} value="acme/api" onChange={onChange} />)
  expect(screen.getByRole('button', { name: 'acme/new' })).not.toBeNull()
})

it('with nothing picked it shows the choose-a-target placeholder', () => {
  stubFetch()
  render(<TargetPicker targets={['acme/api', 'acme/web']} value="" onChange={vi.fn()} />)
  expect(screen.getByText('choose a target')).not.toBeNull()
  expect(screen.getByRole('button', { name: 'acme/api' }).getAttribute('aria-pressed')).toBe(
    'false',
  )
  expect(screen.getByRole('button', { name: 'acme/web' }).getAttribute('aria-pressed')).toBe(
    'false',
  )
})

it('a picker given the screen slot adds no toast region of its own', async () => {
  const fetchMock = stubFetch()
  fetchMock.mockResolvedValueOnce(refusal({ error: 'cannot remove the last configured target' }))

  function Screen() {
    const action = useAction()
    return (
      <>
        <button
          type="button"
          onClick={() => action.setToast({ kind: 'ok', text: 'Task created for acme/web' })}
        >
          seed toast
        </button>
        <TargetPicker action={action} targets={['acme/api']} value="acme/api" onChange={vi.fn()} />
        <Toast toast={action.toast} />
      </>
    )
  }

  render(<Screen />)
  fireEvent.click(screen.getByRole('button', { name: 'seed toast' }))
  expect(screen.getAllByRole('alert')).toHaveLength(1)

  fireEvent.click(screen.getByRole('button', { name: 'Remove acme/api' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await waitFor(() =>
    expect(screen.getByRole('alert').textContent).toContain(
      'cannot remove the last configured target',
    ),
  )
  // The refusal replaced the seeded toast in the single screen slot —
  // the picker itself rendered no second role="alert" region.
  expect(screen.getAllByRole('alert')).toHaveLength(1)
})

import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import '../styles/tokens.css'
import { TaskDrawer } from './TaskDrawer'
import { drawerTask } from '../fixtures/board'
import type { Task } from '../types'

afterEach(cleanup)

// One actionable child, its own ref — a single Requeue control for the
// real key pipeline to exercise (F28).
const soloTask: Task = {
  id: 'acme/api#99',
  title: 'Escape confirm',
  column: 'Inbox',
  progress: { done: 0, total: 1 },
  children: [
    {
      id: '#51',
      repo: 'acme/api',
      title: 'Child',
      column: 'Ready',
      parkReasons: [],
      receipt: '',
      labels: ['factory:ready'],
      prUrl: '',
    },
  ],
}

function SoloDrawer() {
  const [task, setTask] = useState<Task | null>(soloTask)
  return <TaskDrawer task={task} onClose={() => setTask(null)} />
}

function FocusHarness() {
  const [task, setTask] = useState<Task | null>(drawerTask)
  return (
    <>
      <button type="button">outside</button>
      <TaskDrawer task={task} onClose={() => setTask(null)} />
    </>
  )
}

it('traps keyboard focus inside the drawer through the real event pipeline', async () => {
  render(<FocusHarness />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  const dialog = page.getByRole('dialog').element()
  // Auto-focus lands inside the real dialog on open.
  await waitFor(() => {
    expect(dialog.contains(document.activeElement)).toBe(true)
  })

  // Steal focus outside the dialog: the real focus trap must pull it back.
  // (Radix's modal dialog aria-hides everything else, so the query must
  // include hidden elements — real behavior jsdom tests never see.)
  screen.getByRole('button', { name: 'outside', hidden: true }).focus()
  await waitFor(() => {
    expect(dialog.contains(document.activeElement)).toBe(true)
  })

  // Trusted Tab key presses (CDP): focus must never escape the dialog,
  // whether Radix wraps it or the browser cycles it.
  for (let i = 0; i < 8; i++) {
    await userEvent.keyboard('{Tab}')
    expect(dialog.contains(document.activeElement)).toBe(true)
  }
})

it('closes the drawer on a real Escape key press', async () => {
  render(<FocusHarness />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()
  expect(screen.getByText('acme/web#22')).not.toBeNull()

  await userEvent.keyboard('{Escape}')

  await expect.element(page.getByRole('dialog')).not.toBeInTheDocument()
  expect(screen.queryByText('acme/web#22')).toBeNull()
})

it('Escape cancels a pending confirm without closing the dialog (F28)', async () => {
  render(<SoloDrawer />)
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: /^Requeue/ }))
  expect(
    screen.getByText('Requeue this task? It restarts implement from the issue.'),
  ).not.toBeNull()

  await userEvent.keyboard('{Escape}')

  // The confirm step cancelled…
  expect(screen.queryByText('Requeue this task? It restarts implement from the issue.')).toBeNull()
  // …the Radix dialog stays, and focus is back on the invoking button.
  await expect.element(page.getByRole('dialog')).toBeInTheDocument()
  await waitFor(() => {
    expect(document.activeElement?.textContent).toContain('Requeue')
  })
})

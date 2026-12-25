import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { expect, it, vi } from 'vitest'
import { TaskDrawer } from './TaskDrawer'
import { drawerTask, fixtureBoard } from '../fixtures/board'
import type { Task } from '../types'

function StatefulDrawer() {
  const [task, setTask] = useState<Task | null>(drawerTask)
  return <TaskDrawer task={task} onClose={() => setTask(null)} />
}

it('shows every drawer tier: child id, repo, column badge, park reasons, receipt', () => {
  render(<TaskDrawer task={drawerTask} onClose={vi.fn()} />)

  expect(screen.getByText(drawerTask.id)).not.toBeNull()
  expect(screen.getByText(drawerTask.title)).not.toBeNull()

  expect(screen.getByText('#22')).not.toBeNull()
  expect(screen.getByText('acme/web')).not.toBeNull()
  expect(screen.getByText('Ready').getAttribute('data-column')).toBe('Ready')

  expect(screen.getByText('#7')).not.toBeNull()
  expect(screen.getByText('Parked').getAttribute('data-column')).toBe('Parked')

  expect(screen.getByText('Park reasons')).not.toBeNull()
  expect(screen.getByText('needs a human decision')).not.toBeNull()
  expect(screen.getByText('approved 2026-12-20')).not.toBeNull()
})

it('shows the empty state for a task without children', () => {
  render(<TaskDrawer task={fixtureBoard.tasks[0]} onClose={vi.fn()} />)
  expect(screen.getByText('No bound children.')).not.toBeNull()
})

it('closes via the close button', () => {
  render(<StatefulDrawer />)
  expect(screen.getByText('#22')).not.toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Close drawer' }))
  expect(screen.queryByText('#22')).toBeNull()
})

it('closes on Escape', () => {
  render(<StatefulDrawer />)
  expect(screen.getByText('#22')).not.toBeNull()

  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByText('#22')).toBeNull()
})

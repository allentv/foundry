import { render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { BoardView } from './Board'
import { fixtureBoard } from '../fixtures/board'

function renderBoard() {
  return render(<BoardView board={fixtureBoard} onSelect={vi.fn()} />)
}

function sectionFor(column: string): HTMLElement {
  const heading = screen.getByRole('heading', { name: column })
  const section = heading.closest('section')
  if (!section) {
    throw new Error(`no section for column ${column}`)
  }
  return section as HTMLElement
}

it('renders the six columns in contract order', () => {
  renderBoard()
  const headings = screen.getAllByRole('heading', { level: 2 })
  expect(headings.map((h) => h.textContent)).toEqual(fixtureBoard.columns)
})

it('renders every board-tier field: id, title, k/m chip, column placement', () => {
  renderBoard()
  for (const task of fixtureBoard.tasks) {
    const section = sectionFor(task.column)
    const id = within(section).getByText(task.id)
    const card = id.closest('button')
    if (!card) {
      throw new Error(`no card for ${task.id}`)
    }
    expect(within(card).getByText(task.title)).not.toBeNull()
    const { done, total } = task.progress
    expect(within(card).getByText(`${done}/${total}`)).not.toBeNull()
  }
})

it('shows a per-column task count and the empty state', () => {
  renderBoard()
  for (const column of fixtureBoard.columns) {
    const count = fixtureBoard.tasks.filter((t) => t.column === column).length
    expect(within(sectionFor(column)).getByText(String(count))).not.toBeNull()
  }
  expect(within(sectionFor('In review')).getByText('No tasks')).not.toBeNull()
})

it('never renders child (drawer) data on a card', () => {
  renderBoard()
  for (const task of fixtureBoard.tasks) {
    const section = sectionFor(task.column)
    const id = within(section).getByText(task.id)
    const card = id.closest('button')
    if (!card) {
      throw new Error(`no card for ${task.id}`)
    }
    // Exactly id + title + k/m — any child field (repo, park reason,
    // receipt, child id/title) would break this equality.
    const { done, total } = task.progress
    expect(card.textContent).toBe(`${task.id}${task.title}${done}/${total}`)
  }
})

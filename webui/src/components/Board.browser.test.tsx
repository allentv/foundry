import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import '../styles/tokens.css'
import { BoardView } from './Board'
import { fixtureBoard } from '../fixtures/board'

afterEach(cleanup)

function columnSections(): HTMLElement[] {
  const sections: HTMLElement[] = []
  for (const heading of screen.getAllByRole('heading', { level: 2 })) {
    const section = heading.closest('section')
    if (!section) {
      throw new Error(`no section for ${heading.textContent}`)
    }
    sections.push(section as HTMLElement)
  }
  return sections
}

it('lays the six columns out as one real flex row in contract order', () => {
  render(<BoardView board={fixtureBoard} onSelect={() => {}} />)

  // A real layout engine: the board is a flex row...
  const board = screen.getByRole('main')
  expect(getComputedStyle(board).display).toBe('flex')

  const sections = columnSections()
  expect(sections.map((s) => s.dataset.column)).toEqual(fixtureBoard.columns)

  const boxes = sections.map((section) => section.getBoundingClientRect())
  for (const box of boxes) {
    expect(box.height).toBeGreaterThan(0)
    // Real min-width / fixed column width applied by the stylesheet.
    expect(box.width).toBeGreaterThanOrEqual(200)
  }

  // Single row: every column starts at the same vertical offset (no wrap).
  for (const box of boxes) {
    expect(Math.abs(box.top - boxes[0].top)).toBeLessThanOrEqual(1)
  }

  // Contract order left-to-right with the stylesheet's 12px flex gap
  // between neighbors, and equal widths (flex-grow share or fixed basis).
  for (let i = 1; i < boxes.length; i++) {
    const gap = boxes[i].left - boxes[i - 1].right
    expect(gap).toBeGreaterThan(11)
    expect(gap).toBeLessThan(13)
    expect(Math.abs(boxes[i].width - boxes[0].width)).toBeLessThanOrEqual(1)
  }
})

it('applies the real stylesheet: column accent colors and stacked lists', () => {
  render(<BoardView board={fixtureBoard} onSelect={() => {}} />)

  // Accent colors from Board.module.css cascade onto the headings only in a
  // real CSS pipeline (css modules + attribute selectors + computed style).
  const accentByColumn: Record<string, string> = {
    Parked: 'rgb(125, 78, 0)', // #7d4e00
    Inbox: 'rgb(66, 74, 83)', // #424a53
    Ready: 'rgb(5, 80, 174)', // #0550ae
    'In progress': 'rgb(130, 80, 223)', // #8250df
    'In review': 'rgb(10, 108, 116)', // #0a6c74
    Done: 'rgb(17, 99, 41)', // #116329
  }
  for (const [name, color] of Object.entries(accentByColumn)) {
    const heading = screen.getByRole('heading', { name })
    expect(getComputedStyle(heading).color).toBe(color)
    expect(getComputedStyle(heading).fontSize).toBe('13px')
  }

  // Card lists stack vertically inside each column.
  const heading = screen.getByRole('heading', { name: 'Ready' })
  const list = heading.parentElement?.nextElementSibling
  expect(list).not.toBeNull()
  expect(getComputedStyle(list as Element).display).toBe('flex')
  expect(getComputedStyle(list as Element).flexDirection).toBe('column')

  // The empty column renders the styled empty state.
  const empty = screen.getByText('No tasks')
  expect(getComputedStyle(empty).fontSize).toBe('12px')
})

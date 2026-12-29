import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { userEvent } from 'vitest/browser'
import '../styles/tokens.css'
import { BoardView } from './Board'
import { fixtureBoard } from '../fixtures/board'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function columnSections(): HTMLElement[] {
  const board = screen.getByRole('main')
  return Array.from(board.querySelectorAll<HTMLElement>('[data-column]'))
}

function renderFixture() {
  return render(<BoardView board={fixtureBoard} onSelect={() => {}} refresh={() => {}} />)
}

it('renders the flow overview counts with zero network requests', () => {
  const fetchMock = vi.fn(() => {
    throw new Error('the flow strip must derive from the payload alone')
  })
  vi.stubGlobal('fetch', fetchMock)
  renderFixture()

  const strip = screen.getByRole('region', { name: 'Flow overview' })
  expect(within(strip).getByText('Ready · 1')).not.toBeNull()
  expect(within(strip).getByText('Parked · 1')).not.toBeNull()
  expect(within(strip).getByText('In progress · 0')).not.toBeNull()
  expect(fetchMock).not.toHaveBeenCalled()
})

it('lays the six columns out as one real flex row in contract order', () => {
  renderFixture()

  // A real layout engine: the board stacks toolbar over one flex row...
  const board = screen.getByRole('main')
  expect(getComputedStyle(board).display).toBe('flex')

  const sections = columnSections()
  expect(sections.map((s) => s.dataset.column)).toEqual(fixtureBoard.columns)

  const boxes = sections.map((section) => section.getBoundingClientRect())
  for (const box of boxes) {
    expect(box.height).toBeGreaterThan(0)
    // Real min-width applied by the stylesheet.
    expect(box.width).toBeGreaterThanOrEqual(200)
  }

  // Single row: every column starts at the same vertical offset (no wrap).
  for (const box of boxes) {
    expect(Math.abs(box.top - boxes[0].top)).toBeLessThanOrEqual(1)
  }

  for (let i = 1; i < boxes.length; i++) {
    const gap = boxes[i].left - boxes[i - 1].right
    if (sections[i - 1].dataset.column === 'Parked') {
      // F9: 12px gap + the 1px vertical divider + 12px gap after Parked.
      expect(gap).toBeGreaterThan(23)
      expect(gap).toBeLessThan(27)
    } else {
      expect(gap).toBeGreaterThan(11)
      expect(gap).toBeLessThan(13)
    }
    // Equal widths (flex-grow share or fixed basis).
    expect(Math.abs(boxes[i].width - boxes[0].width)).toBeLessThanOrEqual(1)
  }

  // The divider sits between Parked and Inbox.
  const divider = sections[0].nextElementSibling
  expect(divider?.tagName).toBe('DIV')
  expect(divider?.getAttribute('aria-hidden')).toBe('true')
  expect(sections[1].dataset.column).toBe('Inbox')
  // ...and it stretches to the lane height.
  expect((divider as HTMLElement).getBoundingClientRect().height).toBeGreaterThanOrEqual(
    boxes[0].height - 1,
  )
})

it('applies the real stylesheet: lane accents, Parked wash, lane heights', () => {
  renderFixture()

  // F9: one accent family for every workflow header; Parked keeps its
  // warn-tone heading (F6/F17 tokens, no raw hex in the stylesheet).
  const headingColor: Record<string, string> = {
    Parked: 'rgb(125, 78, 0)',
    Inbox: 'rgb(9, 105, 218)',
    Ready: 'rgb(9, 105, 218)',
    'In progress': 'rgb(9, 105, 218)',
    Done: 'rgb(9, 105, 218)',
  }
  for (const [name, color] of Object.entries(headingColor)) {
    const heading = screen.getByRole('heading', {
      name: name === 'Parked' ? /^Parked \(needs you\)$/ : name,
    })
    expect(getComputedStyle(heading).color).toBe(color)
    expect(getComputedStyle(heading).fontSize).toBe('13px')
  }

  // F6: the Parked lane's amber header wash.
  const parkedHeading = screen.getByRole('heading', { name: /^Parked \(needs you\)$/ })
  const parkedHead = parkedHeading.parentElement as HTMLElement
  expect(getComputedStyle(parkedHead).backgroundColor).toBe('rgb(255, 248, 197)')

  // F6: lanes fill the viewport void — min-height: calc(100vh - 140px),
  // measured within the scrollbar-tolerance band either vh resolution gives.
  const minH = parseFloat(getComputedStyle(columnSections()[0]).minHeight)
  expect(minH).toBeGreaterThanOrEqual(document.documentElement.clientHeight - 141)
  expect(minH).toBeLessThanOrEqual(window.innerHeight - 140)

  // F5: the empty workflow lane rests at exactly 44px and expands on click.
  const review = columnSections().find((s) => s.dataset.column === 'In review')
  if (!review) {
    throw new Error('no In review section')
  }
  const restHeight = review.getBoundingClientRect().height
  expect(restHeight).toBeGreaterThanOrEqual(44)
  expect(restHeight).toBeLessThan(46)
  fireEvent.click(within(review).getByRole('button'))
  expect(review.getBoundingClientRect().height).toBeGreaterThan(restHeight)

  // Empty state inside the expanded lane, at the 12px floor.
  const empty = within(review).getByText('No tasks')
  expect(getComputedStyle(empty).fontSize).toBe('12px')

  // Card lists stack vertically inside each populated column.
  const heading = screen.getByRole('heading', { name: 'Ready' })
  const list = heading.parentElement?.nextElementSibling
  expect(list).not.toBeNull()
  expect(getComputedStyle(list as Element).display).toBe('flex')
  expect(getComputedStyle(list as Element).flexDirection).toBe('column')
})

it('reveals the card chevron on hover and rings keyboard focus (F16, F4)', async () => {
  renderFixture()

  const card = document.querySelector<HTMLElement>('[data-task-card]')
  if (!card) {
    throw new Error('no card')
  }
  const chevron = card.querySelector('svg')?.parentElement
  expect(chevron).not.toBeNull()
  expect(getComputedStyle(chevron as Element).opacity).toBe('0')
  await userEvent.hover(card)
  expect(getComputedStyle(chevron as Element).opacity).toBe('1')

  // Keyboard focus lands on the first card after tabbing past the filter
  // row, and it carries the real outline (not a border-only hint).
  await userEvent.tab() // search box
  await userEvent.tab() // acme/api pill
  await userEvent.tab() // acme/web pill
  await userEvent.tab() // first card
  expect(document.activeElement).toBe(card)
  const ring = getComputedStyle(card)
  expect(ring.outlineStyle).toBe('solid')
  expect(ring.outlineWidth).toBe('2px')
  expect(ring.outlineColor).toBe('rgb(9, 105, 218)')
})

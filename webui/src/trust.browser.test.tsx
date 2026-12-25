import { cleanup, render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'
import { BoardView } from './components/Board'
import { TaskDrawer } from './components/TaskDrawer'
import { hostileBoard } from './fixtures/board'

afterEach(cleanup)

it('keeps hostile script/onerror payloads inert in a real DOM', () => {
  const { container } = render(<BoardView board={hostileBoard} onSelect={() => {}} />)
  expect(container.textContent).toContain('<script>window.__pwned = true</script>')
  expect(container.querySelector('script, img, iframe, [onerror]')).toBeNull()

  render(<TaskDrawer task={hostileBoard.tasks[0]} onClose={() => {}} />)
  const dialog = screen.getByRole('dialog')
  expect(dialog.textContent).toContain('<img src=x onerror="window.__pwned = true">')
  expect(dialog.textContent).toContain('<iframe src=evil.example>')
  expect(dialog.querySelector('script, img, iframe, [onerror]')).toBeNull()

  // Nothing executed: the real page never ran the payload.
  expect(Reflect.get(window, '__pwned')).toBeUndefined()
})

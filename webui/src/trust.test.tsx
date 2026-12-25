import { render } from '@testing-library/react'
import { expect, it } from 'vitest'
import { BoardView } from './components/Board'
import { TaskDrawer } from './components/TaskDrawer'
import { hostileBoard } from './fixtures/board'

// Assembled at runtime so this test file itself never contains the banned
// usage as a contiguous literal.
const bannedUsage = ['dangerously', 'SetInnerHTML'].join('')

const sourceFiles = import.meta.glob('./**/*.{ts,tsx,css}', {
  eager: true,
  query: '?raw',
  import: 'default',
})

it('renders hostile titles and drawer fields as inert text', () => {
  const { container } = render(<BoardView board={hostileBoard} onSelect={() => {}} />)
  expect(container.textContent).toContain('<script>window.__pwned = true</script>')
  expect(container.querySelector('script, img, iframe, [onerror]')).toBeNull()

  render(<TaskDrawer task={hostileBoard.tasks[0]} onClose={() => {}} />)
  expect(document.body.textContent).toContain('<img src=x onerror="window.__pwned = true">')
  expect(document.body.textContent).toContain('<iframe src=evil.example>')
  expect(document.body.querySelector('script, img, iframe, [onerror]')).toBeNull()

  expect(Reflect.get(window, '__pwned')).toBeUndefined()
})

it('contains no raw-HTML escape hatch anywhere in the source tree', () => {
  const offenders = Object.entries(sourceFiles)
    .filter(([, code]) => typeof code === 'string' && code.includes(bannedUsage))
    .map(([file]) => file)
  expect(offenders).toEqual([])
})

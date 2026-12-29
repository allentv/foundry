import { render } from '@testing-library/react'
import { expect, it } from 'vitest'
// @ts-expect-error — webui ships no node types; vitest runs on node, and
// the color-literal check needs the stylesheet's text, which vitest's
// CSS stubbing does not hand to a `?raw` import.
import { readFileSync as readCSS } from 'node:fs'
import { StageGraph } from './StageGraph'
import { FLOW_STAGES, UNCLASSIFIED } from '../flow'
import { fixtureBoard } from '../fixtures/board'
import type { Child, Task } from '../types'

// acme/api#10: one child in Ready, one in Parked, the task itself in
// Inbox (the weakest-child column) — the overlay's full matrix.
const graphTask = fixtureBoard.tasks[1]

it('pins the node set to the board column vocabulary', () => {
  // The client-side topology may not drift from the server's columns.
  expect([...FLOW_STAGES].sort()).toEqual([...fixtureBoard.columns].sort())

  const { container } = render(<StageGraph task={graphTask} />)
  const svg = container.querySelector('svg')
  expect(svg).not.toBeNull()
  const rendered = svg?.textContent ?? ''
  for (const stage of FLOW_STAGES) {
    expect(rendered).toContain(stage)
  }
  // No unknown columns in this payload — no Unclassified node either.
  expect(rendered).not.toContain(UNCLASSIFIED)
})

it('overlays one token per child on its stage and the task on its column', () => {
  const { container } = render(<StageGraph task={graphTask} />)

  const inbox = container.querySelector('[data-stage="Inbox"]')
  expect(inbox?.querySelectorAll('[data-token="task"]')).toHaveLength(1)
  expect(inbox?.querySelectorAll('[data-token="child"]')).toHaveLength(0)

  const ready = container.querySelector('[data-stage="Ready"]')
  expect(ready?.querySelectorAll('[data-token="child"]')).toHaveLength(1)

  const parked = container.querySelector('[data-stage="Parked"]')
  expect(parked?.querySelectorAll('[data-token="child"]')).toHaveLength(1)

  // The parked child's park-reason line shows on the graph itself.
  expect(container.textContent).toContain('Park: needs a human decision')
})

it('renders an Unclassified node for a column it does not know', () => {
  const unknownChild: Child = {
    id: '#9',
    repo: 'acme/api',
    title: 'From the future',
    column: 'Future lane',
    parkReasons: [],
    receipt: '',
    labels: [],
    prUrl: '',
  }
  const task: Task = {
    id: 'acme/api#5',
    title: 'Version skew',
    column: 'Inbox',
    progress: { done: 0, total: 1 },
    children: [unknownChild],
  }
  const { container } = render(<StageGraph task={task} />)

  const unknown = container.querySelector(`[data-stage="${UNCLASSIFIED}"]`)
  expect(unknown).not.toBeNull()
  expect(unknown?.querySelectorAll('[data-token="child"]')).toHaveLength(1)
  // Every declared stage is still present — nothing fell off.
  for (const stage of FLOW_STAGES) {
    expect(container.textContent).toContain(stage)
  }
})

it('exposes the flow as ordered text with counts and tokens', () => {
  const { getByRole } = render(<StageGraph task={graphTask} />)
  const list = getByRole('list', { name: 'Flow graph as text' })
  const lines = Array.from(list.querySelectorAll('li'), (li) => li.textContent ?? '')
  expect(lines[0]).toContain('Inbox')
  expect(lines[0]).toContain('task acme/api issue 10')
  expect(lines.join('\n')).toContain('Ready — 1 token: acme/web issue 22')
  expect(lines.join('\n')).toContain('Parked — 1 token: acme/api issue 7')
  expect(lines.join('\n')).toContain('Park reason: needs a human decision')
})

it('styles only with token colors — no hardcoded color literals', () => {
  // vitest runs with the webui package as cwd (the test script pins it).
  const css = readCSS('src/components/StageGraph.module.css', 'utf8')
  expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b/)
  expect(css).not.toMatch(/\brgba?\(/)
  expect(css).not.toMatch(/\bhsla?\(/)
})

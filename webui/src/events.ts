// The drawer's executed-event history: one GET per board payload while
// the drawer is open (design D6 — no independent timer; the app's
// ≥5 s poll is the only clock). The endpoint projects journal entries
// to {ts, kind}; anything else is the server's refusal shape.
import type { Task } from './types'

export interface BoardEvent {
  ts: string
  kind: string
}

// Factory-vocabulary labels for the endpoint's whitelisted kinds; an
// unknown kind projects to "event" server-side and lands here as
// "Event".
export const EVENT_LABEL: Record<string, string> = {
  comment: 'Comment',
  label: 'Label change',
  verdict: 'Verdict',
  escalation: 'Escalated',
  event: 'Event',
}

// eventsPath builds the query for one task: the root issue plus the
// bound children the drawer already holds. A child whose ref repeats
// the root (a task of one) is dropped so its journal is read once.
export function eventsPath(task: Task): string | null {
  const cut = task.id.lastIndexOf('#')
  if (cut < 0) {
    return null
  }
  const repo = task.id.slice(0, cut)
  const issue = task.id.slice(cut + 1)
  const seen = new Set<string>([task.id])
  const children: string[] = []
  for (const child of task.children) {
    const ref = `${child.repo}${child.id}`
    if (seen.has(ref)) {
      continue
    }
    seen.add(ref)
    children.push(ref)
  }
  const query = new URLSearchParams({ repo, issue })
  if (children.length > 0) {
    query.set('children', children.join(','))
  }
  return `/api/board/events?${query.toString()}`
}

// fetchEvents resolves the task's projected history; a non-2xx answer
// or a body without an events array throws so the drawer can render
// its honest failure state instead of an invented timeline.
export async function fetchEvents(task: Task): Promise<BoardEvent[]> {
  const path = eventsPath(task)
  if (path === null) {
    return []
  }
  const response = await fetch(path)
  if (!response.ok) {
    throw new Error(`HTTP ${response.status}`)
  }
  const body = (await response.json()) as { events?: BoardEvent[] }
  if (!Array.isArray(body.events)) {
    throw new Error('malformed event history')
  }
  return body.events
}

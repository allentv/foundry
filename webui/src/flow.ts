// The declared factory flow, client-side (design D1): the graph
// topology is exactly factory-board's column vocabulary in transition
// order. FLOW_STAGES is pinned to the board payload's columns by test —
// a stage the server invents later reaches the graph only as
// Unclassified, never as a silently missing node.
import type { Task } from './types'

// Flow order: intake → readiness → claim → open review PR → merged,
// with Parked reachable from any stage and resumable.
export const FLOW_STAGES = ['Inbox', 'Ready', 'In progress', 'In review', 'Done', 'Parked'] as const

export type FlowStage = (typeof FLOW_STAGES)[number]

// The bucket for any column name outside the vocabulary (version
// skew) — the graph's twin of the board's Unclassified lane (F13).
export const UNCLASSIFIED = 'Unclassified'

export function isFlowStage(name: string): name is FlowStage {
  return (FLOW_STAGES as readonly string[]).includes(name)
}

// stageCounts tallies bound children per stage across tasks (spec: the
// flow overview strip counts children, not cards).
export function stageCounts(tasks: Task[]): Map<string, number> {
  const counts = new Map<string, number>()
  for (const task of tasks) {
    for (const child of task.children) {
      const stage = isFlowStage(child.column) ? child.column : UNCLASSIFIED
      counts.set(stage, (counts.get(stage) ?? 0) + 1)
    }
  }
  return counts
}

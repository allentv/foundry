// The pinned /api/board wire contract. Every key is always present in the
// response; these types are how untrusted fields reach components as text
// or (prUrl) an href.

export interface Progress {
  done: number
  total: number
}

export interface Child {
  id: string
  repo: string
  title: string
  column: string
  parkReasons: string[]
  receipt: string
  labels: string[]
  prUrl: string
}

export interface Task {
  id: string
  title: string
  column: string
  progress: Progress
  children: Child[]
}

export interface Board {
  columns: string[]
  tasks: Task[]
}

// The /api/board/actions/* wire: a 202 start confirmation (factory
// vocabulary only) or a refusal reason — back-pressure adds the backlog
// size and the review-list URL as the next step.
export interface ActionStarted {
  started: boolean
  command: string
  log: string
}

export interface ActionRefusal {
  error: string
  backlog?: number
  reviewUrl?: string
}

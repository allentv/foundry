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
  // Additive key (add-ui-mode): sorted slugs of the configured targets,
  // the New task and Report screens' target choices — no second read
  // endpoint exists.
  targets: string[]
}

// The /api/board/actions/* wire: a 202 start confirmation (factory
// vocabulary only) or a refusal reason — back-pressure adds the backlog
// size and the review-list URL as the next step.
export interface ActionStarted {
  started: boolean
  command: string
  log: string
  // Present on the synchronous verbs (report, doctor, dry-run): the
  // captured output the screen renders directly instead of polling.
  output?: string
}

export interface ActionRefusal {
  error: string
  backlog?: number
  reviewUrl?: string
}

// The read-only directory listing behind the onboarding picker (the
// one GET that is navigation, never board or target data): names as
// data, checkouts marked with the slug derived from their origin
// remote (null when no usable origin exists).
export interface FSEntry {
  name: string
  dir: boolean
  checkout: boolean
  slug: string | null
}

export interface FSListing {
  path: string
  truncated: boolean
  entries: FSEntry[]
}

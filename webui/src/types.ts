// The pinned /api/board wire contract. Every core key is always present
// in the response; the additive timestamp fields are omitempty on the
// wire (optional here) — these types are how untrusted fields reach
// components as text or (prUrl) an href.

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
  // RFC3339 timestamps, omitempty on the wire (F34 park age, F86 PR age):
  // parkedAt is the latest park-reason comment time while parked;
  // prOpenedAt the linked PR's creation; mergedAt the linked PR's merge.
  parkedAt?: string
  prOpenedAt?: string
  mergedAt?: string
}

export interface Task {
  id: string
  title: string
  column: string
  progress: Progress
  children: Child[]
  // RFC3339 creation time of the root issue, omitempty on the wire
  // (F2 card meta line: "parked 2d" / "done 3h" from task timestamps).
  createdAt?: string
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

// The pinned /api/board wire contract. Every key is always present in the
// response; these types are how untrusted fields reach components as text.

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

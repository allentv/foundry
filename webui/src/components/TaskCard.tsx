import styles from './TaskCard.module.css'
import { formatAge } from '../time'
import type { Task } from '../types'

interface TaskCardProps {
  task: Task
  onSelect: (task: Task) => void
}

// F2: the mono meta line — the column picks which wire timestamp tells the
// age story ('parked 2d' from the parked child's parkedAt, 'done 3h' from
// the children's mergedAt, 'aged 2d' from the task's createdAt). Missing
// timestamps yield null so the card simply omits the cue instead of
// inventing one.
function latestOf(stamps: (string | undefined)[]): string | undefined {
  let latest: string | undefined
  for (const stamp of stamps) {
    if (stamp !== undefined && (latest === undefined || Date.parse(stamp) > Date.parse(latest))) {
      latest = stamp
    }
  }
  return latest
}

function metaLine(task: Task): string | null {
  let word: string
  let at: string | undefined
  if (task.column === 'Parked') {
    word = 'parked'
    at = latestOf(
      task.children.filter((child) => child.column === 'Parked').map((child) => child.parkedAt),
    )
  } else if (task.column === 'Done') {
    word = 'done'
    at = latestOf(task.children.map((child) => child.mergedAt))
  } else {
    word = 'aged'
    at = task.createdAt
  }
  const age = formatAge(at)
  return age === null ? null : `${word} ${age}`
}

// A board-tier card shows id, title, the k/m progress chip, and the two
// state cues the critique pins: the parked card's reason line + "Action
// needed" pill (F1) and the relative-age meta line (F2) — child rows
// live only in the drawer.
export function TaskCard({ task, onSelect }: TaskCardProps) {
  const { done, total } = task.progress
  const complete = total > 0 && done >= total
  const parked = task.column === 'Parked'
  const chipLabel = `${done} of ${total} child tasks done`
  const meta = metaLine(task)
  return (
    <button
      type="button"
      data-task-card=""
      className={parked ? `${styles.card} ${styles.cardParked}` : styles.card}
      onClick={() => onSelect(task)}
    >
      <span className={styles.idRow}>
        <span className={styles.id}>{task.id}</span>
        {parked && <span className={styles.pill}>Action needed</span>}
      </span>
      <span className={styles.row}>
        <span className={styles.title}>{task.title}</span>
        <span
          className={complete ? `${styles.chip} ${styles.chipDone}` : styles.chip}
          role="img"
          title={chipLabel}
          aria-label={chipLabel}
        >
          {done}/{total}
        </span>
        {/* F16: clickability signal — hover/focus here, always on at touch widths. */}
        <span className={styles.chevron} aria-hidden="true">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" focusable="false">
            <path d="M10 6 8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z" />
          </svg>
        </span>
      </span>
      {parked && <span className={styles.park}>Blocked — open for reason</span>}
      {meta && <span className={styles.meta}>{meta}</span>}
    </button>
  )
}

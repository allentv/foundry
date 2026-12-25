import styles from './TaskCard.module.css'
import type { Task } from '../types'

interface TaskCardProps {
  task: Task
  onSelect: (task: Task) => void
}

// A board-tier card shows exactly id, title, and the k/m progress chip —
// child rows live only in the drawer.
export function TaskCard({ task, onSelect }: TaskCardProps) {
  const { done, total } = task.progress
  const complete = total > 0 && done >= total
  return (
    <button type="button" className={styles.card} onClick={() => onSelect(task)}>
      <span className={styles.id}>{task.id}</span>
      <span className={styles.row}>
        <span className={styles.title}>{task.title}</span>
        <span className={complete ? `${styles.chip} ${styles.chipDone}` : styles.chip}>
          {done}/{total}
        </span>
      </span>
    </button>
  )
}

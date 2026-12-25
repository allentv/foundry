import styles from './Board.module.css'
import { TaskCard } from './TaskCard'
import type { Board, Task } from '../types'

interface BoardViewProps {
  board: Board | null
  onSelect: (task: Task) => void
}

// BoardView renders the six columns in the order the server sent them and
// groups tasks under their column; tasks in unknown columns are dropped,
// exactly like the pinned contract's display grouping.
export function BoardView({ board, onSelect }: BoardViewProps) {
  const columns = board?.columns ?? []
  const byColumn = new Map<string, Task[]>(columns.map((name) => [name, []]))
  for (const task of board?.tasks ?? []) {
    byColumn.get(task.column)?.push(task)
  }

  return (
    <main className={styles.board} aria-label="Task board">
      {columns.map((name) => (
        <Column key={name} name={name} tasks={byColumn.get(name) ?? []} onSelect={onSelect} />
      ))}
    </main>
  )
}

interface ColumnProps {
  name: string
  tasks: Task[]
  onSelect: (task: Task) => void
}

function Column({ name, tasks, onSelect }: ColumnProps) {
  return (
    <section className={styles.column} data-column={name}>
      <div className={styles.columnHead}>
        <h2 className={styles.columnName}>{name}</h2>
        <span className={styles.columnCount}>{tasks.length}</span>
      </div>
      <div className={styles.columnList}>
        {tasks.length === 0 ? (
          <p className={styles.empty}>No tasks</p>
        ) : (
          tasks.map((task) => <TaskCard key={task.id} task={task} onSelect={onSelect} />)
        )}
      </div>
    </section>
  )
}

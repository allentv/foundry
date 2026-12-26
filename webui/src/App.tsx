import { useEffect, useRef, useState } from 'react'
import styles from './App.module.css'
import { BoardView } from './components/Board'
import { NewTaskScreen } from './components/NewTaskScreen'
import { ReportScreen } from './components/ReportScreen'
import { ReviewScreen } from './components/ReviewScreen'
import { RunScreen } from './components/RunScreen'
import { SystemScreen } from './components/SystemScreen'
import { TaskDrawer } from './components/TaskDrawer'
import type { Board, Task } from './types'

// Poll cadence: a named constant, never below 5 seconds (spec floor).
export const POLL_MS = 5000

interface Status {
  message: string
  isError: boolean
}

type ScreenId = 'board' | 'new-task' | 'run' | 'review' | 'report' | 'system'

// The nav shell: the board stays the landing screen, every other entry
// swaps in one screen. The shell owns the board fetch and its poll —
// screens consume the same payload (targets, tasks, children) and post
// their own allowlisted verbs.
const SCREENS: { id: ScreenId; label: string }[] = [
  { id: 'board', label: 'Board' },
  { id: 'new-task', label: 'New task' },
  { id: 'run', label: 'Run' },
  { id: 'review', label: 'Review' },
  { id: 'report', label: 'Report' },
  { id: 'system', label: 'System' },
]

export default function App() {
  const [board, setBoard] = useState<Board | null>(null)
  const [status, setStatus] = useState<Status>({ message: '', isError: false })
  const [screen, setScreen] = useState<ScreenId>('board')
  const [selected, setSelected] = useState<Task | null>(null)
  const inFlight = useRef(false)
  const haveData = useRef(false)

  useEffect(() => {
    async function refresh() {
      // In-flight guard: overlapping polls are skipped, not queued.
      if (inFlight.current) {
        return
      }
      inFlight.current = true
      try {
        const response = await fetch('/api/board')
        if (!response.ok) {
          throw new Error(`HTTP ${response.status}`)
        }
        const data = (await response.json()) as Board
        setBoard(data)
        haveData.current = true
        setStatus({ message: `Updated ${new Date().toLocaleTimeString()}`, isError: false })
      } catch {
        // Failures keep the last data on screen; only the status line changes.
        setStatus({
          message: haveData.current
            ? 'Refresh failed — showing last data'
            : 'Unable to load the board',
          isError: true,
        })
      } finally {
        inFlight.current = false
      }
    }

    void refresh()
    const timer = window.setInterval(() => void refresh(), POLL_MS)
    return () => window.clearInterval(timer)
  }, [])

  return (
    <>
      <header className={styles.header}>
        <h1 className={styles.title}>Factory board</h1>
        <span className={status.isError ? styles.statusError : styles.status} role="status">
          {status.message}
        </span>
      </header>
      <nav className={styles.nav} aria-label="Screens">
        {SCREENS.map(({ id, label }) => (
          <button
            key={id}
            type="button"
            className={styles.navBtn}
            aria-current={screen === id ? 'page' : undefined}
            onClick={() => setScreen(id)}
          >
            {label}
          </button>
        ))}
      </nav>
      {screen === 'board' && (
        <>
          <BoardView board={board} onSelect={setSelected} />
          <TaskDrawer task={selected} onClose={() => setSelected(null)} />
        </>
      )}
      {screen === 'new-task' && <NewTaskScreen board={board} />}
      {screen === 'run' && <RunScreen board={board} />}
      {screen === 'review' && <ReviewScreen board={board} />}
      {screen === 'report' && <ReportScreen board={board} />}
      {screen === 'system' && <SystemScreen />}
    </>
  )
}

import { useCallback, useEffect, useRef, useState } from 'react'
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
// their own allowlisted verbs. Five text destinations (F7): System lives
// behind the gear icon at the header right, and the review destination is
// named "Reviews" so it never collides with the "In review" lane state
// (F14).
const SCREENS: { id: ScreenId; label: string }[] = [
  { id: 'board', label: 'Board' },
  { id: 'new-task', label: 'New task' },
  { id: 'run', label: 'Run' },
  { id: 'review', label: 'Reviews' },
  { id: 'report', label: 'Report' },
]

export default function App() {
  const [board, setBoard] = useState<Board | null>(null)
  // Increments on every successful board fetch — the open drawer's
  // event-history refetch keys off it (no independent timer).
  const [pollRev, setPollRev] = useState(0)
  const [status, setStatus] = useState<Status>({ message: '', isError: false })
  // F15: freshness is a relative age off the last successful fetch, ticked
  // by a 1s render interval; failures keep their own copy and styling.
  const [lastOk, setLastOk] = useState<number | null>(null)
  const [now, setNow] = useState(() => Date.now())
  // Transition-only announcement: load, failure, recovery — never the
  // 5 s poll tick (F3, F111).
  const [announce, setAnnounce] = useState('')
  const [screen, setScreen] = useState<ScreenId>('board')
  const [selected, setSelected] = useState<Task | null>(null)
  const inFlight = useRef(false)
  const haveData = useRef(false)
  const wasError = useRef(false)
  const refreshRef = useRef<() => void>(() => {})
  const timerRef = useRef(0)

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
        const first = !haveData.current
        setBoard(data)
        setPollRev((rev) => rev + 1)
        haveData.current = true
        setStatus({ message: '', isError: false })
        setLastOk(Date.now())
        if (first) {
          setAnnounce('Board loaded')
        } else if (wasError.current) {
          setAnnounce('Refresh recovered — showing live data')
        }
        wasError.current = false
      } catch {
        // Failures keep the last data on screen; only the status line
        // changes — and the transition is announced once, not per poll.
        const message = haveData.current
          ? 'Refresh failed — showing last data'
          : 'Unable to load the board'
        setStatus({ message, isError: true })
        if (!wasError.current) {
          setAnnounce(message)
          wasError.current = true
        }
      } finally {
        inFlight.current = false
      }
    }

    refreshRef.current = () => {
      void refresh()
    }
    void refresh()
    timerRef.current = window.setInterval(() => refreshRef.current(), POLL_MS)
    return () => window.clearInterval(timerRef.current)
  }, [])

  // The visible freshness line ticks once a second; the poll itself stays
  // at POLL_MS (spec floor).
  useEffect(() => {
    const ticker = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(ticker)
  }, [])

  // F12: manual refresh — refetch now and restart the poll timer, hoisted
  // out of the effect so the header button and the `r` shortcut share it.
  const refreshNow = useCallback(() => {
    refreshRef.current()
    window.clearInterval(timerRef.current)
    timerRef.current = window.setInterval(() => refreshRef.current(), POLL_MS)
  }, [])

  // The Review slice's empty-state affordance navigates by event.
  useEffect(() => {
    function onNavigate(event: Event) {
      const to = (event as CustomEvent<ScreenId>).detail
      if (to) setScreen(to)
    }
    window.addEventListener('foundry:navigate', onNavigate)
    return () => window.removeEventListener('foundry:navigate', onNavigate)
  }, [])

  const seconds = lastOk === null ? 0 : Math.max(0, Math.floor((now - lastOk) / 1000))

  return (
    <>
      <header className={styles.header}>
        <h1 className={styles.title}>Factory board</h1>
        <span className={status.isError ? styles.statusError : styles.status} aria-live="off">
          {status.isError ? (
            status.message
          ) : lastOk === null ? (
            ''
          ) : (
            <>
              <span className={styles.okDot} aria-hidden="true" />
              {`Auto-updated ${seconds}s ago`}
            </>
          )}
        </span>
        <button
          type="button"
          className={styles.iconBtn}
          aria-label="Refresh board"
          onClick={refreshNow}
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" focusable="false">
            <path d="M17.65 6.35C16.2 4.9 14.21 4 12 4c-4.42 0-7.99 3.58-8 8s3.57 8 8 8c3.73 0 6.84-2.55 7.73-6h-2.08c-.82 2.33-3.04 4-5.65 4-3.31 0-6-2.69-6-6s2.69-6 6-6c1.66 0 3.14.69 4.22 1.78L13 11h7V4l-2.35 2.35z" />
          </svg>
        </button>
        <button
          type="button"
          className={`${styles.iconBtn} ${styles.gear}`}
          aria-label="System"
          title="System"
          aria-current={screen === 'system' ? 'page' : undefined}
          onClick={() => setScreen('system')}
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" focusable="false">
            <path d="M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58c.18-.14.23-.41.12-.61l-1.92-3.32c-.12-.22-.37-.29-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54c-.04-.24-.24-.41-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96c-.22-.08-.47 0-.59.22L2.74 8.87c-.12.21-.08.47.12.61l2.03 1.58c-.05.3-.09.63-.09.94s.02.64.07.94l-2.03 1.58c-.18.14-.23.41-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32c.12-.22.07-.47-.12-.61l-2.01-1.58zM12 15.6c-1.98 0-3.6-1.62-3.6-3.6s1.62-3.6 3.6-3.6 3.6 1.62 3.6 3.6-1.62 3.6-3.6 3.6z" />
          </svg>
        </button>
        <span role="status" className={styles.srStatus}>
          {announce}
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
          <BoardView board={board} onSelect={setSelected} refresh={refreshNow} />
          <TaskDrawer task={selected} pollRev={pollRev} onClose={() => setSelected(null)} />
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

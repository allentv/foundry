import { useEffect, useState, type KeyboardEvent } from 'react'
import { useAction, type ActionOutcome } from '../action'
import { keep, recall } from '../persist'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { Board, Progress } from '../types'

// Every task and bound child is a runnable unit: its identity is the
// same owner/repo#N the drawer's actions post. The row key prefixes the
// kind, so a child ref that equals a task id (a task and its child can
// both be acme/api#7) never collides — rows, plans, and in-flight state
// all scope to the key (F71).
interface RunRow {
  key: string
  target: string
  title: string
  kind: 'task' | 'child'
  label: string
  column: string
  state: { text: string; title?: string }
}

// A confirmed run awaiting its outcome: the column it started from (the
// poll moving the row off that column means the outcome landed) plus
// the 202's log path, which View progress reveals as copyable text
// (F70/F72 — the allowlist has no stop verb, so the row monitors the
// run instead of mutating it).
interface RunEntry {
  startedAt: number
  preColumn: string
  log: string
}

// One action flow, remembered for Retry while the last attempt never
// reached the board (F81).
type Flow = () => Promise<ActionOutcome | null>

const RUNNING_KEY = 'run.inflight'
const LAST_RUN_KEY = 'run.lastRun'

// The per-row state chip (F76): parked first because it needs the user,
// then ready, then how far the children are — park reasons ride as a
// tooltip instead of forcing a trip back to the board.
function stateChip(
  kind: 'task' | 'child',
  column: string,
  progress: Progress | null,
  parkReasons: string[],
): { text: string; title?: string } {
  if (column === 'Parked') {
    const text = 'Parked: needs triage'
    return parkReasons.length > 0 ? { text, title: parkReasons.join(' · ') } : { text }
  }
  if (column === 'Ready') {
    return { text: 'Ready' }
  }
  if (kind === 'task' && progress !== null) {
    const { done, total } = progress
    return { text: `${done}/${total} ${total === 1 ? 'child' : 'children'}` }
  }
  return { text: column }
}

function runRows(board: Board | null): RunRow[] {
  const rows: RunRow[] = []
  for (const task of board?.tasks ?? []) {
    rows.push({
      key: `task:${task.id}`,
      target: task.id,
      title: task.title,
      kind: 'task',
      label: 'Task',
      column: task.column,
      state: stateChip(
        'task',
        task.column,
        task.progress,
        task.children.flatMap((child) => child.parkReasons),
      ),
    })
    for (const child of task.children) {
      const ref = `${child.repo}${child.id}`
      rows.push({
        key: `child:${task.id}:${ref}`,
        target: ref,
        title: child.title,
        kind: 'child',
        label: `Child · ${ref}`,
        column: child.column,
        state: stateChip('child', child.column, null, child.parkReasons),
      })
    }
  }
  return rows
}

function clockTime(ms: number): string {
  return new Date(ms).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
}

function elapsedText(ms: number): string {
  const totalSec = Math.max(0, Math.floor(ms / 1000))
  const minutes = Math.floor(totalSec / 60)
  if (totalSec >= 3600) return `${Math.floor(minutes / 60)}h ${minutes % 60}m`
  if (minutes > 0) return `${minutes}m`
  return `${totalSec}s`
}

// Run is the two-step run flow: Preview run requests the synchronous
// dry plan (a read — no confirm), and only the second, explicit Confirm
// run sends the real implement. Triage is direct but confirm-gated. A
// refusal toasts and changes nothing — the plan stays on screen. A
// confirmed run stays on its row as an in-flight chip until the poll
// moves it off its start column (launchpad + monitor, decision
// 2026-12-26).
export function RunScreen({ board }: { board: Board | null }) {
  const [plans, setPlans] = useState<Record<string, string>>({})
  const [triaging, setTriaging] = useState<string | null>(null)
  const [previewing, setPreviewing] = useState<Record<string, boolean>>({})
  const [revealed, setRevealed] = useState<string | null>(null)
  const [retry, setRetry] = useState<Flow | null>(null)
  const [running, setRunning] = useState<Record<string, RunEntry>>(
    () => recall<Record<string, RunEntry>>(RUNNING_KEY) ?? {},
  )
  const [lastRun, setLastRun] = useState<number | undefined>(() => recall<number>(LAST_RUN_KEY))
  const [now, setNow] = useState(() => Date.now())
  const { sending, toast, act } = useAction()

  const rows = runRows(board)
  const readyRows = rows.filter((row) => row.column === 'Ready')
  const runningCount = Object.keys(running).length

  // The in-flight chip ticks its elapsed time while anything runs.
  useEffect(() => {
    if (runningCount === 0) return undefined
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [runningCount])

  // The outcome landed when the poll moves the row off the column it
  // started from (or the row is gone). A null board is only loading, so
  // it never clears anything.
  useEffect(() => {
    if (board === null) return
    setRunning((prev) => {
      if (Object.keys(prev).length === 0) return prev
      const columns = new Map(runRows(board).map((row) => [row.key, row.column]))
      const next: Record<string, RunEntry> = {}
      let changed = false
      for (const [key, entry] of Object.entries(prev)) {
        if (columns.get(key) === entry.preColumn) {
          next[key] = entry
        } else {
          changed = true
        }
      }
      if (!changed) return prev
      keep(RUNNING_KEY, next)
      return next
    })
  }, [board])

  // attempt runs one flow, remembering it for Retry only when the
  // request never reached the board (act() returned null).
  async function attempt(flow: Flow): Promise<void> {
    const outcome = await flow()
    setRetry(() => (outcome === null ? flow : null))
  }

  async function previewFlow(row: RunRow): Promise<ActionOutcome | null> {
    setPreviewing((prev) => ({ ...prev, [row.key]: true }))
    try {
      const outcome = await act('implement', { target: row.target, dry: true })
      if (outcome?.kind === 'output') {
        setPlans((prev) => ({ ...prev, [row.key]: outcome.output }))
      }
      return outcome
    } finally {
      setPreviewing((prev) => {
        if (!prev[row.key]) return prev
        const next = { ...prev }
        delete next[row.key]
        return next
      })
    }
  }

  async function confirmRun(row: RunRow): Promise<ActionOutcome | null> {
    const done = `Implement started for ${row.target} — watch it on Review`
    const outcome = await act('implement', { target: row.target }, done)
    if (outcome?.kind === 'started') {
      setPlans((prev) => {
        if (!(row.key in prev)) return prev
        const next = { ...prev }
        delete next[row.key]
        return next
      })
      const startedAt = Date.now()
      setRunning((prev) => {
        const next = {
          ...prev,
          [row.key]: { startedAt, preColumn: row.column, log: outcome.started.log },
        }
        keep(RUNNING_KEY, next)
        return next
      })
      setLastRun(startedAt)
      keep(LAST_RUN_KEY, startedAt)
      setNow(startedAt)
    }
    return outcome
  }

  async function confirmTriage(row: RunRow): Promise<ActionOutcome | null> {
    const done = `Triage started for ${row.target} — watch it on the board`
    const outcome = await act('triage', { target: row.target }, done)
    setTriaging(null)
    return outcome
  }

  function onRowKeyDown(event: KeyboardEvent<HTMLLIElement>, row: RunRow) {
    if (event.target !== event.currentTarget) return
    if (event.key !== 'Enter' && event.key !== ' ') return
    if (sending || previewing[row.key] === true) return
    event.preventDefault()
    void attempt(() => previewFlow(row))
  }

  function previewAllReady() {
    void Promise.all(readyRows.map((row) => attempt(() => previewFlow(row))))
  }

  const footerParts = [`${readyRows.length} ready`, `${runningCount} running`]
  if (lastRun !== undefined) footerParts.push(`last run ${clockTime(lastRun)}`)

  return (
    <section className={styles.screen} aria-label="Run">
      <h2 className={styles.title}>Run</h2>
      <p className={styles.lede}>
        Preview a task’s simulated plan, then confirm the run; confirmed runs land in Review.
      </p>
      {(toast !== null || retry !== null) && (
        <div className={styles.runRetryRow}>
          <Toast toast={toast} />
          {retry !== null && toast?.kind === 'error' && (
            <button type="button" className={styles.btn} onClick={() => void attempt(retry)}>
              Retry
            </button>
          )}
        </div>
      )}
      <div className={styles.card}>
        {rows.length === 0 ? (
          <p className={styles.empty}>Nothing to run — the board has no tasks yet.</p>
        ) : (
          <ul className={styles.rows}>
            {rows.map((row) => {
              const rowPlan = plans[row.key]
              const triageHere = triaging === row.key
              const entry = running[row.key]
              const simulating = previewing[row.key] === true
              return (
                <li
                  key={row.key}
                  className={styles.rowCard}
                  data-kind={row.kind}
                  data-target={row.target}
                  tabIndex={0}
                  aria-busy={simulating}
                  onKeyDown={(event) => onRowKeyDown(event, row)}
                >
                  <span className={styles.runKind}>{row.label}</span>
                  {row.kind === 'task' && <span className={styles.rowTarget}>{row.target}</span>}
                  <span className={styles.rowTitle}>{row.title}</span>
                  <span className={styles.runState} title={row.state.title}>
                    {row.state.text}
                  </span>
                  {entry !== undefined && (
                    <span className={styles.runRunning}>
                      Running · started {clockTime(entry.startedAt)} ·{' '}
                      {elapsedText(now - entry.startedAt)}
                    </span>
                  )}
                  {triageHere ? (
                    <div className={styles.confirm}>
                      <span>Start triage for {row.target}?</span>
                      <button
                        type="button"
                        className={styles.btn}
                        disabled={sending}
                        onClick={() => void attempt(() => confirmTriage(row))}
                      >
                        Confirm
                      </button>
                      <button
                        type="button"
                        className={styles.btn}
                        onClick={() => setTriaging(null)}
                      >
                        Cancel
                      </button>
                    </div>
                  ) : (
                    <div className={styles.actions}>
                      <button
                        type="button"
                        className={`${styles.btn} ${styles.runGhost}`}
                        disabled={sending}
                        title="Dry-run the plan — nothing runs until you confirm"
                        onClick={() => void attempt(() => previewFlow(row))}
                      >
                        Preview run
                      </button>
                      <button
                        type="button"
                        className={styles.btn}
                        disabled={sending}
                        title="check labels and readiness before implement"
                        onClick={() => setTriaging(row.key)}
                      >
                        Triage
                      </button>
                      {entry !== undefined && (
                        <button
                          type="button"
                          className={styles.btn}
                          aria-expanded={revealed === row.key}
                          onClick={() => setRevealed(revealed === row.key ? null : row.key)}
                        >
                          View progress
                        </button>
                      )}
                      {simulating && (
                        <span className={styles.runSimulating} role="status">
                          Simulating plan…
                        </span>
                      )}
                    </div>
                  )}
                  {entry !== undefined && revealed === row.key && (
                    <div className={styles.runLog}>
                      <span className={styles.runLogLabel}>Run log</span>
                      <code className={styles.runLogPath}>{entry.log}</code>
                    </div>
                  )}
                  {rowPlan !== undefined && (
                    <div className={styles.rowPlan}>
                      <pre className={styles.output}>{rowPlan}</pre>
                      <div className={styles.planActions}>
                        <button
                          type="button"
                          className={`${styles.btn} ${styles.btnPrimary}`}
                          disabled={sending}
                          onClick={() => void attempt(() => confirmRun(row))}
                        >
                          Confirm run
                        </button>
                        <button
                          type="button"
                          className={styles.btn}
                          onClick={() =>
                            setPlans((prev) => {
                              const next = { ...prev }
                              delete next[row.key]
                              return next
                            })
                          }
                        >
                          Cancel
                        </button>
                      </div>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        )}
        {readyRows.length > 0 && (
          <div className={styles.runCardActions}>
            <button
              type="button"
              className={`${styles.btn} ${styles.runGhost}`}
              disabled={sending}
              onClick={previewAllReady}
            >
              Preview all ready
            </button>
          </div>
        )}
        <footer className={styles.runFooter}>{footerParts.join(' · ')}</footer>
      </div>
    </section>
  )
}

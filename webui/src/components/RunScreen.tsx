import { useState } from 'react'
import { useAction } from '../action'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { Board } from '../types'

interface RunRow {
  target: string
  title: string
  kind: 'task' | 'child'
}

interface Plan {
  target: string
  output: string
}

// Every task and bound child is a runnable unit: its identity is the
// same owner/repo#N the drawer's actions post.
function runRows(board: Board | null): RunRow[] {
  const rows: RunRow[] = []
  for (const task of board?.tasks ?? []) {
    rows.push({ target: task.id, title: task.title, kind: 'task' })
    for (const child of task.children) {
      rows.push({ target: `${child.repo}${child.id}`, title: child.title, kind: 'child' })
    }
  }
  return rows
}

// Run is the two-step run flow: Preview run requests the synchronous
// dry plan (a read — no confirm), and only the second, explicit Confirm
// run sends the real implement. Triage is direct but confirm-gated. A
// refusal toasts and changes nothing — the plan stays on screen.
export function RunScreen({ board }: { board: Board | null }) {
  const [plan, setPlan] = useState<Plan | null>(null)
  const [triaging, setTriaging] = useState<string | null>(null)
  const { sending, toast, act } = useAction()

  async function preview(target: string) {
    const outcome = await act('implement', { target, dry: true })
    if (outcome?.kind === 'output') {
      setPlan({ target, output: outcome.output })
    }
  }

  async function confirmRun(target: string) {
    const outcome = await act('implement', { target })
    if (outcome?.kind === 'started') {
      setPlan(null)
    }
  }

  async function confirmTriage(target: string) {
    await act('triage', { target })
    setTriaging(null)
  }

  const rows = runRows(board)

  return (
    <section className={styles.screen} aria-label="Run">
      <h2 className={styles.title}>Run</h2>
      <p className={styles.lede}>
        Preview a task’s simulated plan, then confirm the run; triage is one confirm away.
      </p>
      <Toast toast={toast} />
      <div className={styles.card}>
        {rows.length === 0 ? (
          <p className={styles.empty}>Nothing to run — the board has no tasks yet.</p>
        ) : (
          <ul className={styles.rows}>
            {rows.map((row) => {
              const rowPlan = plan !== null && plan.target === row.target ? plan : null
              const triageHere = triaging === row.target
              return (
                <li key={row.target} className={styles.rowCard} data-kind={row.kind}>
                  <span className={styles.rowTarget}>{row.target}</span>
                  <span className={styles.rowTitle}>{row.title}</span>
                  {triageHere ? (
                    <div className={styles.confirm}>
                      <span>Start triage for {row.target}?</span>
                      <button
                        type="button"
                        className={styles.btn}
                        disabled={sending}
                        onClick={() => void confirmTriage(row.target)}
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
                        className={styles.btn}
                        disabled={sending}
                        onClick={() => void preview(row.target)}
                      >
                        Preview run
                      </button>
                      <button
                        type="button"
                        className={styles.btn}
                        disabled={sending}
                        onClick={() => setTriaging(row.target)}
                      >
                        Triage
                      </button>
                    </div>
                  )}
                  {rowPlan !== null && (
                    <div className={styles.rowPlan}>
                      <pre className={styles.output}>{rowPlan.output}</pre>
                      <div className={styles.planActions}>
                        <button
                          type="button"
                          className={`${styles.btn} ${styles.btnPrimary}`}
                          disabled={sending}
                          onClick={() => void confirmRun(row.target)}
                        >
                          Confirm run
                        </button>
                        <button type="button" className={styles.btn} onClick={() => setPlan(null)}>
                          Dismiss
                        </button>
                      </div>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </section>
  )
}

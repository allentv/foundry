import { useState } from 'react'
import { useAction } from '../action'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { Board } from '../types'

// Report renders the synchronous `report` verb: pick a configured target
// (the board's additive targets key), POST, and paint the returned text.
// It is a read-only verb — no confirm step, no poll; a refusal is a toast.
export function ReportScreen({ board }: { board: Board | null }) {
  const targets = board?.targets ?? []
  const [chosen, setChosen] = useState('')
  const [output, setOutput] = useState<string | null>(null)
  const { sending, toast, act } = useAction()

  const target = targets.includes(chosen) ? chosen : (targets[0] ?? '')

  async function run() {
    const outcome = await act('report', { target })
    if (outcome?.kind === 'output') {
      setOutput(outcome.output)
    }
  }

  return (
    <section className={styles.screen} aria-label="Report">
      <h2 className={styles.title}>Report</h2>
      <p className={styles.lede}>
        The in-flight queue, review backlog, and worktrees for one configured target.
      </p>
      <Toast toast={toast} />
      <div className={styles.card}>
        <div className={styles.row}>
          <label className={styles.label} htmlFor="report-target">
            Target
          </label>
          <select
            id="report-target"
            className={styles.select}
            value={target}
            onChange={(event) => setChosen(event.target.value)}
          >
            {targets.map((slug) => (
              <option key={slug} value={slug}>
                {slug}
              </option>
            ))}
          </select>
          <button
            type="button"
            className={`${styles.btn} ${styles.btnPrimary}`}
            disabled={sending || target === ''}
            onClick={() => void run()}
          >
            Run report
          </button>
        </div>
        {output === null ? (
          <p className={styles.empty}>No report yet — run one to see the current state.</p>
        ) : (
          <pre className={styles.output}>{output}</pre>
        )}
      </div>
    </section>
  )
}

import { useState } from 'react'
import { useAction } from '../action'
import styles from './Screen.module.css'
import { Toast } from './Toast'

interface CheckRow {
  status: 'ok' | 'fail' | 'note'
  text: string
  fix?: string
}

interface DoctorView {
  rows: CheckRow[]
  rest: string
}

// parseDoctor splits the doctor output into check rows (ok/FAIL/note with
// each FAIL's fix line attached to its row) and leaves the trailing
// summary/location lines as plain text below the rows.
function parseDoctor(output: string): DoctorView {
  const rows: CheckRow[] = []
  const rest: string[] = []
  for (const line of output.split('\n')) {
    const head = /^(ok|FAIL|note)\s*:\s*(.*)$/.exec(line)
    if (head !== null) {
      const status = head[1].toLowerCase() as CheckRow['status']
      rows.push({ status, text: head[2] })
      continue
    }
    const fix = /^\s+fix:\s*(.*)$/.exec(line)
    if (fix !== null) {
      const last = rows.at(-1)
      if (last?.status === 'fail') {
        last.fix = fix[1]
      }
      continue
    }
    rest.push(line)
  }
  return { rows, rest: rest.join('\n').replace(/^\n+|\n+$/g, '') }
}

// System renders `doctor` synchronously as check rows with fix lines, and
// keeps `upgrade` — the mutating verb — behind an inline confirm exactly
// like the drawer's action rows.
export function SystemScreen() {
  const [view, setView] = useState<DoctorView | null>(null)
  const [confirming, setConfirming] = useState(false)
  const { sending, toast, act } = useAction()

  async function runChecks() {
    const outcome = await act('doctor', {})
    if (outcome?.kind === 'output') {
      setView(parseDoctor(outcome.output))
    }
  }

  async function upgrade() {
    await act('upgrade', {})
    setConfirming(false)
  }

  return (
    <section className={styles.screen} aria-label="System">
      <h2 className={styles.title}>System</h2>
      <p className={styles.lede}>Environment checks and the self-update action.</p>
      <Toast toast={toast} />
      <div className={styles.card}>
        <div className={styles.row}>
          <button
            type="button"
            className={`${styles.btn} ${styles.btnPrimary}`}
            disabled={sending}
            onClick={() => void runChecks()}
          >
            Run checks
          </button>
          {confirming ? (
            <div className={styles.confirm}>
              <span>Update foundry to the latest version?</span>
              <button
                type="button"
                className={styles.btn}
                disabled={sending}
                onClick={() => void upgrade()}
              >
                Confirm
              </button>
              <button type="button" className={styles.btn} onClick={() => setConfirming(false)}>
                Cancel
              </button>
            </div>
          ) : (
            <button type="button" className={styles.btn} onClick={() => setConfirming(true)}>
              Upgrade
            </button>
          )}
        </div>
        {view === null ? (
          <p className={styles.empty}>Checks have not run yet.</p>
        ) : (
          <>
            <ul className={styles.checks}>
              {view.rows.map((row, i) => (
                <li key={i} className={styles.check} data-status={row.status}>
                  <span className={styles.checkBadge}>{row.status}</span>
                  <span>{row.text}</span>
                  {row.fix !== undefined && <span className={styles.fix}>fix: {row.fix}</span>}
                </li>
              ))}
            </ul>
            {view.rest !== '' && <pre className={styles.output}>{view.rest}</pre>}
          </>
        )}
      </div>
    </section>
  )
}

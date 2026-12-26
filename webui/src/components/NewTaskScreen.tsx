import { useState } from 'react'
import { useAction } from '../action'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { Board } from '../types'

interface FormState {
  title: string
  scope: string
  touches: string
  exitGate: string
  outOfScope: string
}

const EMPTY_FORM: FormState = {
  title: '',
  scope: '',
  touches: '',
  exitGate: '',
  outOfScope: '',
}

// New task renders the four issue-task.md sections plus the title, and
// sends them to the `issue` verb. The button only opens an inline
// confirm — no request until Confirm; a refusal toasts and keeps the
// form exactly as typed; an accepted 202 clears it (the outcome arrives
// through the board's poll).
export function NewTaskScreen({ board }: { board: Board | null }) {
  const targets = board?.targets ?? []
  const [chosen, setChosen] = useState('')
  const [form, setForm] = useState<FormState>(EMPTY_FORM)
  const [confirming, setConfirming] = useState(false)
  const { sending, toast, act } = useAction()

  const target = targets.includes(chosen) ? chosen : (targets[0] ?? '')

  function update(key: keyof FormState, value: string) {
    setForm((prev) => ({ ...prev, [key]: value }))
  }

  async function create() {
    const outcome = await act('issue', { target, ...form })
    setConfirming(false)
    if (outcome?.kind === 'started') {
      setForm(EMPTY_FORM)
    }
  }

  return (
    <section className={styles.screen} aria-label="New task">
      <h2 className={styles.title}>New task</h2>
      <p className={styles.lede}>
        The four issue-task.md sections, filed as one task on a configured target.
      </p>
      <Toast toast={toast} />
      <div className={styles.card}>
        <div className={styles.row}>
          <label className={styles.label} htmlFor="new-task-target">
            Target
          </label>
          <select
            id="new-task-target"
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
          <div className={styles.field}>
            <label className={styles.label} htmlFor="new-task-title">
              Title
            </label>
            <input
              id="new-task-title"
              className={styles.input}
              type="text"
              value={form.title}
              onChange={(event) => update('title', event.target.value)}
            />
          </div>
        </div>
        <div className={styles.field}>
          <label className={styles.label} htmlFor="new-task-scope">
            Scope
          </label>
          <textarea
            id="new-task-scope"
            className={styles.textarea}
            value={form.scope}
            onChange={(event) => update('scope', event.target.value)}
          />
        </div>
        <div className={styles.field}>
          <label className={styles.label} htmlFor="new-task-touches">
            Touches
          </label>
          <textarea
            id="new-task-touches"
            className={styles.textarea}
            value={form.touches}
            onChange={(event) => update('touches', event.target.value)}
          />
        </div>
        <div className={styles.field}>
          <label className={styles.label} htmlFor="new-task-exit-gate">
            Exit gate
          </label>
          <textarea
            id="new-task-exit-gate"
            className={styles.textarea}
            value={form.exitGate}
            onChange={(event) => update('exitGate', event.target.value)}
          />
        </div>
        <div className={styles.field}>
          <label className={styles.label} htmlFor="new-task-out-of-scope">
            Out of scope
          </label>
          <textarea
            id="new-task-out-of-scope"
            className={styles.textarea}
            value={form.outOfScope}
            onChange={(event) => update('outOfScope', event.target.value)}
          />
        </div>
        {confirming ? (
          <div className={styles.confirm}>
            <span>
              Create task “{form.title}” on {target}?
            </span>
            <button
              type="button"
              className={styles.btn}
              disabled={sending}
              onClick={() => void create()}
            >
              Confirm
            </button>
            <button type="button" className={styles.btn} onClick={() => setConfirming(false)}>
              Cancel
            </button>
          </div>
        ) : (
          <div className={styles.row}>
            <button
              type="button"
              className={`${styles.btn} ${styles.btnPrimary}`}
              disabled={sending || target === ''}
              onClick={() => setConfirming(true)}
            >
              Create task
            </button>
          </div>
        )}
      </div>
    </section>
  )
}

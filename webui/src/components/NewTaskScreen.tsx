import { useEffect, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent, MouseEvent } from 'react'
import { useAction } from '../action'
import { useConfirmFocus, useEscConfirm } from '../confirm'
import { forget, keep, recall } from '../persist'
import styles from './Screen.module.css'
import { TargetPicker } from './TargetPicker'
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

// F43: the draft and the chosen target live in page-session memory, so
// a tab switch costs nothing; the draft clears on reload and on a
// successful create.
const DRAFT_KEY = 'new-task:draft'
const TARGET_KEY = 'new-task:target'

type FieldKey = keyof FormState
type Errors = Partial<Record<FieldKey | 'target', string>>

// Where each invalid field sends focus — the target cell wraps the
// picker, so it focuses the first control inside it.
const CONTROL_ID: Record<keyof Errors, string> = {
  title: 'new-task-title',
  target: 'new-task-target',
  scope: 'new-task-scope',
  touches: 'new-task-touches',
  exitGate: 'new-task-exit-gate',
  outOfScope: 'new-task-out-of-scope',
}

function ariaFor(id: string, error: string | undefined) {
  return {
    'aria-invalid': error !== undefined,
    'aria-describedby': error !== undefined ? `${id}-error` : undefined,
  }
}

// The lede links the template by its repo-relative path — truthful
// text, no fake URL (F40).
const LEDE = {
  sections: 'issue-task.md',
  path: 'templates/issue-task.md',
}

// New task renders the four issue-task.md sections plus the title, and
// sends them to the `issue` verb in two steps: validation first (plain
// inline errors, nothing sent), then an inline confirm. Confirm stays
// open on a refusal (F50); an accepted 202 clears the draft (the
// outcome arrives through the board's poll). One form element owns
// Enter / Cmd+Enter, one toast slot owns the screen (F46).
export function NewTaskScreen({ board }: { board: Board | null }) {
  const targets = board?.targets ?? []
  const [chosen, setChosen] = useState(() => recall<string>(TARGET_KEY) ?? '')
  const [form, setForm] = useState<FormState>(() => recall<FormState>(DRAFT_KEY) ?? EMPTY_FORM)
  const [errors, setErrors] = useState<Errors>({})
  const [announce, setAnnounce] = useState('')
  const [confirming, setConfirming] = useState(false)
  const [linkMsg, setLinkMsg] = useState('')
  const { sending, toast, setToast, act } = useAction()
  const confirmRef = useConfirmFocus<HTMLButtonElement>(confirming)
  const createRef = useRef<HTMLButtonElement>(null)
  const restoreFocus = useRef(false)
  // F45: no silent targets[0] — nothing is chosen until the user picks.
  const target = targets.includes(chosen) ? chosen : ''

  // F42: cancelling (button or Esc) hands focus back to the CTA that
  // opened the confirm step.
  useEffect(() => {
    if (confirming || !restoreFocus.current) {
      return
    }
    restoreFocus.current = false
    createRef.current?.focus()
  }, [confirming])

  // F41/F50: Esc cancels the open confirm step — same contract as the
  // Cancel button.
  useEscConfirm(confirming, cancel)

  function clearError(key: keyof Errors) {
    setAnnounce('')
    setErrors((prev) => {
      if (prev[key] === undefined) {
        return prev
      }
      const cleaned = { ...prev }
      delete cleaned[key]
      return cleaned
    })
  }

  function update(key: FieldKey, value: string) {
    const next = { ...form, [key]: value }
    setForm(next)
    keep(DRAFT_KEY, next)
    clearError(key)
  }

  function chooseTarget(slug: string) {
    setChosen(slug)
    keep(TARGET_KEY, slug)
    clearError('target')
  }

  function validate(): Errors {
    const errs: Errors = {}
    if (!form.title.trim()) {
      errs.title = 'Title is empty — add a one-line description.'
    }
    if (target === '') {
      errs.target = 'Choose a target before creating the task.'
    }
    if (!form.scope.trim()) {
      errs.scope = 'Scope is empty — what will this change cover?'
    }
    if (!form.touches.trim()) {
      errs.touches = 'Touches is empty — which files or modules will this change?'
    }
    if (!form.exitGate.trim()) {
      errs.exitGate = 'Exit gate is empty — how do we know this task is done?'
    }
    if (!form.outOfScope.trim()) {
      errs.outOfScope = 'Out of scope is empty — what must this task not change?'
    }
    return errs
  }

  // F38: inline plain-words errors under the named fields, announced
  // once, with focus landing on the first invalid control.
  function reject(errs: Errors) {
    setErrors(errs)
    const first = Object.keys(errs)[0] as keyof Errors
    setAnnounce(errs[first] ?? '')
    const at = document.getElementById(CONTROL_ID[first])
    if (first === 'target') {
      at?.querySelector('button')?.focus()
    } else {
      at?.focus()
    }
  }

  function openConfirm() {
    const errs = validate()
    if (Object.keys(errs).length > 0) {
      reject(errs)
      return
    }
    setErrors({})
    setAnnounce('')
    setConfirming(true)
  }

  async function create() {
    const errs = validate()
    if (Object.keys(errs).length > 0) {
      reject(errs)
      return
    }
    const done = `Task created for ${target} — track it on the board`
    const outcome = await act('issue', { target, ...form }, done)
    if (outcome?.kind !== 'started') {
      // Refusal: the confirm step stays open with the reason toasted
      // (F50) — Esc or Cancel closes it, keystrokes never lost.
      return
    }
    setForm(EMPTY_FORM)
    forget(DRAFT_KEY)
    setErrors({})
    setAnnounce('')
    setLinkMsg(done)
    setConfirming(false)
    restoreFocus.current = true
  }

  function cancel() {
    setConfirming(false)
    setAnnounce('')
    restoreFocus.current = true
  }

  function submitFlow() {
    if (sending) {
      return
    }
    if (confirming) {
      void create()
    } else {
      openConfirm()
    }
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    submitFlow()
  }

  // F41: Enter in a text field submits (textarea keeps its newline),
  // Cmd/Ctrl+Enter confirms wherever focus sits. Preventing default
  // stops the browser's implicit submission from double-firing.
  function onKeyDown(event: KeyboardEvent<HTMLFormElement>) {
    if (event.key !== 'Enter') {
      return
    }
    if (event.metaKey || event.ctrlKey) {
      event.preventDefault()
      submitFlow()
      return
    }
    if ((event.target as HTMLElement).tagName === 'INPUT') {
      event.preventDefault()
      submitFlow()
    }
  }

  // F44: the Board destination beside the success toast — the shell's
  // foundry:navigate event is the in-app navigation channel (the same
  // one Review's way-out uses); the href stays the truthful fallback.
  function goToBoard(event: MouseEvent<HTMLAnchorElement>) {
    event.preventDefault()
    window.dispatchEvent(new CustomEvent('foundry:navigate', { detail: 'board' }))
  }

  const boardLink =
    linkMsg !== '' && toast !== null && toast.kind === 'ok' && toast.text === linkMsg

  return (
    <section className={styles.screen} aria-label="New task">
      <h2 className={styles.title}>New task</h2>
      <p className={styles.lede}>
        The four <code className={styles.ntCode}>{LEDE.sections}</code> sections (template:{' '}
        <span className={styles.ntCode}>{LEDE.path}</span>), filed as one task on a configured
        target.
      </p>
      <form noValidate onSubmit={onSubmit} onKeyDown={onKeyDown}>
        <div className={styles.card} aria-busy={sending}>
          <div className={styles.ntGroup}>
            <h3 className={styles.ntGroupTitle}>Task</h3>
            <div className={styles.ntGrid}>
              <div className={styles.field}>
                <div className={styles.ntLabelRow}>
                  <label className={styles.label} htmlFor="new-task-title">
                    Title
                  </label>
                  <span className={styles.ntReq} aria-hidden="true">
                    *
                  </span>
                </div>
                <input
                  id="new-task-title"
                  className={styles.input}
                  type="text"
                  required
                  placeholder="One line describing the task — e.g. Add rate limiting"
                  value={form.title}
                  onChange={(event) => update('title', event.target.value)}
                  {...ariaFor('new-task-title', errors.title)}
                />
                {errors.title !== undefined && (
                  <p className={styles.ntError} id="new-task-title-error">
                    {errors.title}
                  </p>
                )}
              </div>
              <div className={styles.field} id="new-task-target">
                <TargetPicker
                  action={{ sending, toast, setToast, act }}
                  targets={targets}
                  value={target}
                  onChange={chooseTarget}
                />
                {errors.target !== undefined && (
                  <p className={styles.ntError} id="new-task-target-error">
                    {errors.target}
                  </p>
                )}
              </div>
            </div>
          </div>

          <div className={styles.ntGroup}>
            <h3 className={styles.ntGroupTitle}>issue-task.md sections</h3>
            <div className={styles.ntGrid}>
              <div className={styles.field}>
                <div className={styles.ntLabelRow}>
                  <label className={styles.label} htmlFor="new-task-scope">
                    Scope
                  </label>
                  <span className={styles.ntReq} aria-hidden="true">
                    *
                  </span>
                </div>
                <textarea
                  id="new-task-scope"
                  className={styles.textarea}
                  required
                  placeholder="What this change covers — e.g. Requests per minute on the public API"
                  value={form.scope}
                  onChange={(event) => update('scope', event.target.value)}
                  {...ariaFor('new-task-scope', errors.scope)}
                />
                {errors.scope !== undefined && (
                  <p className={styles.ntError} id="new-task-scope-error">
                    {errors.scope}
                  </p>
                )}
              </div>
              <div className={styles.field}>
                <div className={styles.ntLabelRow}>
                  <label className={styles.label} htmlFor="new-task-touches">
                    Touches
                  </label>
                  <span className={styles.ntReq} aria-hidden="true">
                    *
                  </span>
                </div>
                <textarea
                  id="new-task-touches"
                  className={styles.textarea}
                  required
                  placeholder="Files and modules this change touches — src/, internal/, webui/src/"
                  value={form.touches}
                  onChange={(event) => update('touches', event.target.value)}
                  {...ariaFor('new-task-touches', errors.touches)}
                />
                {errors.touches !== undefined && (
                  <p className={styles.ntError} id="new-task-touches-error">
                    {errors.touches}
                  </p>
                )}
              </div>
              <div className={styles.field}>
                <div className={styles.ntLabelRow}>
                  <label className={styles.label} htmlFor="new-task-exit-gate">
                    Exit gate
                  </label>
                  <span className={styles.ntReq} aria-hidden="true">
                    *
                  </span>
                </div>
                <textarea
                  id="new-task-exit-gate"
                  className={styles.textarea}
                  required
                  placeholder="How we know it's done — e.g. pnpm test green"
                  value={form.exitGate}
                  onChange={(event) => update('exitGate', event.target.value)}
                  {...ariaFor('new-task-exit-gate', errors.exitGate)}
                />
                {errors.exitGate !== undefined && (
                  <p className={styles.ntError} id="new-task-exit-gate-error">
                    {errors.exitGate}
                  </p>
                )}
              </div>
              <div className={styles.field}>
                <div className={styles.ntLabelRow}>
                  <label className={styles.label} htmlFor="new-task-out-of-scope">
                    Out of scope
                  </label>
                  <span className={styles.ntReq} aria-hidden="true">
                    *
                  </span>
                </div>
                <textarea
                  id="new-task-out-of-scope"
                  className={styles.textarea}
                  required
                  placeholder="What this task must not change — e.g. auth and billing"
                  value={form.outOfScope}
                  onChange={(event) => update('outOfScope', event.target.value)}
                  {...ariaFor('new-task-out-of-scope', errors.outOfScope)}
                />
                {errors.outOfScope !== undefined && (
                  <p className={styles.ntError} id="new-task-out-of-scope-error">
                    {errors.outOfScope}
                  </p>
                )}
              </div>
            </div>
          </div>

          <p className={styles.visuallyHidden} role="status">
            {confirming ? `Confirm creating task on ${target}. Press Escape to cancel.` : announce}
          </p>

          <div className={styles.ntActions}>
            <Toast toast={toast} />
            {boardLink && (
              <a className={styles.rowLink} href="/" onClick={goToBoard}>
                Board
              </a>
            )}
            {confirming ? (
              <div className={styles.confirm}>
                <span>
                  Create task “{form.title}” on {target}?
                </span>
                <button
                  ref={confirmRef}
                  type="button"
                  className={styles.btn}
                  disabled={sending}
                  onClick={() => void create()}
                >
                  {sending ? (
                    <>
                      <svg
                        className={styles.ntSpinner}
                        width="14"
                        height="14"
                        viewBox="0 0 16 16"
                        aria-hidden="true"
                        focusable="false"
                      >
                        <circle
                          cx="8"
                          cy="8"
                          r="6"
                          fill="none"
                          stroke="currentColor"
                          strokeWidth="2"
                          strokeLinecap="round"
                          strokeDasharray="12 26"
                        />
                      </svg>{' '}
                      Creating…
                    </>
                  ) : (
                    'Confirm'
                  )}
                </button>
                <button type="button" className={styles.btn} onClick={cancel}>
                  Cancel
                </button>
              </div>
            ) : (
              <>
                <button
                  ref={createRef}
                  type="submit"
                  className={`${styles.btn} ${styles.btnPrimary}`}
                  disabled={sending || target === ''}
                  aria-describedby={target === '' ? 'new-task-create-hint' : undefined}
                >
                  Create task
                </button>
                {target === '' && (
                  <p className={styles.ntHint} id="new-task-create-hint">
                    Pick a target to create the task.
                  </p>
                )}
              </>
            )}
          </div>
        </div>
      </form>
    </section>
  )
}

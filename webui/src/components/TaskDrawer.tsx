import * as Dialog from '@radix-ui/react-dialog'
import { useEffect, useRef, useState } from 'react'
import styles from './TaskDrawer.module.css'
import type { ActionRefusal, ActionStarted, Child, Task } from '../types'

interface TaskDrawerProps {
  task: Task | null
  onClose: () => void
}

type Verb = 'requeue' | 'retriage'

interface Pending {
  target: string
  verb: Verb
}

interface Toast {
  kind: 'ok' | 'error'
  text: string
  reviewUrl?: string
}

// State-keyed ask templates (design #7): one plain-language line derived
// from what the payload already states — never parsed prose. An In-review
// child is not awaiting an ask; its row offers the review link instead.
function askFor(child: Child): string | null {
  if (child.column === 'In review') {
    return null
  }
  if (child.column === 'Parked') {
    return 'The factory stopped — address the reason below, then Requeue.'
  }
  if (child.labels.includes('factory:needs-info')) {
    return 'Answer the open question below, then Re-triage.'
  }
  if (child.labels.includes('factory:needs-maintainer')) {
    return 'Confirm or reproduce the report below, then Re-triage.'
  }
  return null
}

// The drawer is a Radix dialog: focus trap, Escape, and overlay click are
// the primitive's behavior; the child rows are untrusted text rendered as
// JSX expressions only. Action rows add an inline confirm step — only
// Confirm sends the POST, refusals render as a toast, and outcomes arrive
// through the board's existing poll.
export function TaskDrawer({ task, onClose }: TaskDrawerProps) {
  const [pending, setPending] = useState<Pending | null>(null)
  const [toast, setToast] = useState<Toast | null>(null)
  const [sending, setSending] = useState(false)
  // Bumped when the drawer moves to another task (or closes) and when a
  // request starts: a response from an abandoned visit never paints the
  // current one.
  const visit = useRef(0)

  const taskId = task?.id ?? null
  useEffect(() => {
    visit.current++
    setPending(null)
    setToast(null)
    setSending(false)
  }, [taskId])

  async function fire(verb: Verb, target: string) {
    const mine = ++visit.current
    setSending(true)
    try {
      const response = await fetch(`/api/board/actions/${verb}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ target }),
      })
      if (response.ok) {
        const started = (await response.json()) as ActionStarted
        if (visit.current !== mine) return
        setToast({
          kind: 'ok',
          text: `202 started — ${started.command} (run log: ${started.log})`,
        })
      } else {
        const refusal = (await response.json().catch(() => null)) as ActionRefusal | null
        if (visit.current !== mine) return
        setToast({
          kind: 'error',
          text: refusal?.error ?? `HTTP ${response.status}`,
          reviewUrl: refusal?.reviewUrl,
        })
      }
    } catch (err) {
      if (visit.current !== mine) return
      const message = err instanceof Error ? err.message : String(err)
      setToast({ kind: 'error', text: `Action request failed — ${message}` })
    } finally {
      if (visit.current === mine) {
        setSending(false)
        setPending(null)
      }
    }
  }

  return (
    <Dialog.Root
      open={task !== null}
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className={styles.overlay} />
        <Dialog.Content className={styles.drawer} aria-describedby={undefined}>
          {task && (
            <>
              <div className={styles.head}>
                <div>
                  <span className={`${styles.id} ${styles.mono}`}>{task.id}</span>
                  <Dialog.Title className={styles.title}>{task.title}</Dialog.Title>
                </div>
                <Dialog.Close className={styles.close} aria-label="Close drawer">
                  &times;
                </Dialog.Close>
              </div>
              {toast && (
                <div className={styles.toast} data-kind={toast.kind} role="alert">
                  <span className={styles.toastText}>{toast.text}</span>
                  {toast.reviewUrl && (
                    <a className={styles.toastLink} href={toast.reviewUrl} rel="noreferrer">
                      Open review queue
                    </a>
                  )}
                </div>
              )}
              <div className={styles.body}>
                {task.children.length === 0 ? (
                  <p className={styles.empty}>No bound children.</p>
                ) : (
                  <ul className={styles.children}>
                    {task.children.map((child) => {
                      // The child's own identity is its repo plus number
                      // ref — exactly what the action endpoints take.
                      const target = `${child.repo}${child.id}`
                      const ask = askFor(child)
                      const confirmFor =
                        pending !== null && pending.target === target ? pending : null
                      return (
                        <li key={target} className={styles.child}>
                          <div className={styles.childHead}>
                            <span className={`${styles.childId} ${styles.mono}`}>{child.id}</span>
                            <span className={styles.childRepo}>{child.repo}</span>
                            <span className={styles.badge} data-column={child.column}>
                              {child.column}
                            </span>
                          </div>
                          {ask !== null && <p className={styles.ask}>{ask}</p>}
                          {child.parkReasons.length > 0 && (
                            <div className={styles.park}>
                              <h4 className={styles.parkTitle}>Park reasons</h4>
                              <ul>
                                {child.parkReasons.map((reason) => (
                                  <li key={reason}>{reason}</li>
                                ))}
                              </ul>
                            </div>
                          )}
                          {child.receipt.trim() !== '' && (
                            <pre className={styles.receipt}>{child.receipt}</pre>
                          )}
                          {child.column === 'In review' ? (
                            child.prUrl !== '' && (
                              <a className={styles.reviewLink} href={child.prUrl} rel="noreferrer">
                                Review pull request
                              </a>
                            )
                          ) : confirmFor ? (
                            <div className={styles.confirm}>
                              <span>
                                Start {confirmFor.verb === 'requeue' ? 'implement' : 'triage'} for{' '}
                                {target}?
                              </span>
                              <button
                                type="button"
                                className={styles.actionBtn}
                                disabled={sending}
                                onClick={() => void fire(confirmFor.verb, target)}
                              >
                                Confirm
                              </button>
                              <button
                                type="button"
                                className={styles.actionBtn}
                                onClick={() => setPending(null)}
                              >
                                Cancel
                              </button>
                            </div>
                          ) : (
                            <div className={styles.actions}>
                              <button
                                type="button"
                                className={styles.actionBtn}
                                disabled={sending}
                                onClick={() => setPending({ target, verb: 'requeue' })}
                              >
                                Requeue
                              </button>
                              <button
                                type="button"
                                className={styles.actionBtn}
                                disabled={sending}
                                onClick={() => setPending({ target, verb: 'retriage' })}
                              >
                                Re-triage
                              </button>
                            </div>
                          )}
                        </li>
                      )
                    })}
                  </ul>
                )}
              </div>
            </>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

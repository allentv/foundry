import * as Dialog from '@radix-ui/react-dialog'
import { useEffect, useRef, useState } from 'react'
import screenStyles from './Screen.module.css'
import styles from './TaskDrawer.module.css'
import { postAction } from '../action'
import type { ToastState } from '../action'
import { useConfirmFocus, useEscConfirm } from '../confirm'
import { EVENT_LABEL, fetchEvents } from '../events'
import type { BoardEvent } from '../events'
import { formatAge } from '../time'
import { StageGraph } from './StageGraph'
import type { Child, Task } from '../types'

interface TaskDrawerProps {
  task: Task | null
  onClose: () => void
  // Bumped by the shell on every successful board payload: the event
  // history refetch rides that poll — there is no timer of its own.
  pollRev?: number
}

type Verb = 'requeue' | 'retriage'

interface Pending {
  target: string
  verb: Verb
}

// One verb across button, confirm, and toast (F20): the confirm prompt
// restates the clicked verb plus its consequence, in the same words the
// button sublabel and the start toast use.
const CONFIRM_PROMPT: Record<Verb, string> = {
  requeue: 'Requeue this task? It restarts implement from the issue.',
  retriage: 'Re-triage this task? It starts over from triage.',
}

const VERB_LABEL: Record<Verb, string> = { requeue: 'Requeue', retriage: 'Re-triage' }

// State-keyed ask templates (design #7): one plain-language line derived
// from what the payload already states — never parsed prose. An In-review
// child is not awaiting an ask; its row offers the review link instead.
function askFor(child: Child): string | null {
  if (child.column === 'In review') {
    return null
  }
  if (child.column === 'Parked') {
    // The reasons live on the issue, not in the drawer (F23): the ask
    // names where addressing happens, and each reason links there.
    return 'The factory stopped — address the reason on the issue, then Requeue.'
  }
  if (child.labels.includes('factory:needs-info')) {
    return 'Answer the open question below, then Re-triage.'
  }
  if (child.labels.includes('factory:needs-maintainer')) {
    return 'Confirm or reproduce the report below, then Re-triage.'
  }
  return null
}

// The park-reason destination derived from the child's own row data (F23):
// owner/repo + issue number — the same ref the actions take, hosted on
// GitHub. The fixed host prefix keeps untrusted repo text in the path.
function issueUrl(child: Child): string {
  return `https://github.com/${child.repo}/issues/${child.id.replace(/^#/, '')}`
}

// The drawer is a Radix dialog: focus trap, Escape, and overlay click are
// the primitive's behavior; the child rows are untrusted text rendered as
// JSX expressions only. Action rows add an inline confirm step — only
// Confirm sends the POST, refusals render as a toast, and outcomes arrive
// through the board's existing poll.
export function TaskDrawer({ task, onClose, pollRev = 0 }: TaskDrawerProps) {
  const [pending, setPending] = useState<Pending | null>(null)
  const [toast, setToast] = useState<ToastState | null>(null)
  const [sending, setSending] = useState(false)
  // The executed-event history: null until the first response lands,
  // so absent data renders as loading, never as an empty timeline.
  const [events, setEvents] = useState<BoardEvent[] | null>(null)
  const [historyError, setHistoryError] = useState(false)
  // Targets started but not yet reflected by the poll (F27): App exposes
  // no manual board refresh, so the drawer marks its own row started and
  // lets the parent's 5 s poll update the badge.
  const [started, setStarted] = useState<Set<string>>(new Set())
  // Bumped when the drawer moves to another task (or closes) and when a
  // request starts: a response from an abandoned visit never paints the
  // current one.
  const visit = useRef(0)
  // The history fetch's own guard, independent of visit: a poll tick
  // must not invalidate an in-flight action response (or vice versa).
  const eventsVisit = useRef(0)
  // The confirm swap unmounts the invoking action button; remember which
  // one to refocus when the confirm is cancelled (F28).
  const invoke = useRef<{ target: string; verb: Verb } | null>(null)
  const confirmRef = useConfirmFocus<HTMLButtonElement>(pending !== null)
  // Escape cancels the confirm step (F28); Dialog.Content's escape guard
  // below keeps the dialog itself open while the step is pending.
  useEscConfirm(pending !== null, () => setPending(null))

  const taskId = task?.id ?? null
  useEffect(() => {
    visit.current++
    invoke.current = null
    setPending(null)
    setToast(null)
    setSending(false)
    setStarted(new Set())
    setEvents(null)
    setHistoryError(false)
  }, [taskId])

  // Fetch the history when the drawer opens and again on each board
  // payload while it stays open (design D6: the shell's poll is the
  // only clock). Failure keeps any loaded timeline and marks the
  // refresh; it never fabricates entries.
  useEffect(() => {
    if (task === null) {
      return
    }
    const mine = ++eventsVisit.current
    fetchEvents(task).then(
      (list) => {
        if (eventsVisit.current !== mine) {
          return
        }
        setEvents(list)
        setHistoryError(false)
      },
      () => {
        if (eventsVisit.current !== mine) {
          return
        }
        setHistoryError(true)
      },
    )
  }, [task, pollRev])

  // After the confirm step closes (cancel, Escape, or a completed
  // request), restore focus to the invoking action button if it is back
  // on screen — never to <body> (F28).
  useEffect(() => {
    if (pending !== null) {
      return
    }
    const wanted = invoke.current
    if (wanted === null) {
      return
    }
    invoke.current = null
    for (const element of document.querySelectorAll('button[data-verb]')) {
      const button = element as HTMLButtonElement
      if (button.dataset.verb === wanted.verb && button.dataset.target === wanted.target) {
        button.focus()
        break
      }
    }
  }, [pending])

  async function fire(verb: Verb, target: string) {
    const mine = ++visit.current
    setSending(true)
    try {
      // Shared POST contract (F30): postAction owns the fetch, the
      // refusal body, and the 202 shape; the visit guard and the local
      // toast are the drawer's only additions.
      const outcome = await postAction(verb, { target })
      if (visit.current !== mine) {
        return
      }
      if (outcome.kind === 'refusal') {
        setToast({
          kind: 'error',
          text: outcome.refusal?.error ?? `Factory refused (${outcome.status})`,
          backlog: outcome.refusal?.backlog,
          reviewUrl: outcome.refusal?.reviewUrl,
        })
      } else if (outcome.kind === 'started') {
        // One verb across button, confirm, and toast (F20/F22): the
        // clicked verb, the target, the destination. The raw command and
        // log stay behind the Run-log disclosure.
        setToast({
          kind: 'ok',
          text: `${VERB_LABEL[verb]} started for ${target} — watch it on the board`,
          details: { command: outcome.started.command, log: outcome.started.log },
        })
        setStarted((previous) => new Set(previous).add(target))
      }
      // outcome.kind === 'output' cannot occur: requeue/retriage are
      // detached verbs that always answer with the start payload.
    } catch {
      if (visit.current !== mine) {
        return
      }
      setToast({
        kind: 'error',
        text: "Couldn't reach the local board — is the dashboard running?",
      })
    } finally {
      if (visit.current === mine) {
        setSending(false)
        setPending(null)
      }
    }
  }

  function openConfirm(target: string, verb: Verb) {
    invoke.current = { target, verb }
    setPending({ target, verb })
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
        <Dialog.Content
          className={styles.drawer}
          aria-describedby={undefined}
          onEscapeKeyDown={(event) => {
            // With a confirm step open, Escape cancels the step; the
            // dialog stays (F28). useEscConfirm performs the cancel.
            if (pending !== null) {
              event.preventDefault()
            }
          }}
        >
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
                  {toast.backlog !== undefined && (
                    <span className={styles.toastMeta}>Backlog: {toast.backlog}</span>
                  )}
                  {toast.reviewUrl && (
                    <a className={styles.toastLink} href={toast.reviewUrl} rel="noreferrer">
                      Open GitHub review list
                    </a>
                  )}
                  {toast.details && (
                    <details className={styles.toastDetails}>
                      <summary>Run log</summary>
                      <code>{toast.details.command}</code>
                      <code>{toast.details.log}</code>
                    </details>
                  )}
                </div>
              )}
              <div className={styles.body}>
                <section className={styles.historySection}>
                  <h3 className={styles.sectionTitle}>Flow</h3>
                  <StageGraph task={task} />
                </section>
                <section className={styles.historySection}>
                  <h3 className={styles.sectionTitle}>Event history</h3>
                  {events === null ? (
                    historyError ? (
                      <p className={styles.historyError} role="status">
                        Couldn&apos;t load the event history.
                      </p>
                    ) : (
                      <p className={styles.historyPending} role="status">
                        Loading event history…
                      </p>
                    )
                  ) : (
                    <>
                      {events.length === 0 ? (
                        <p className={styles.historyEmpty}>No recorded history for this task.</p>
                      ) : (
                        <ol className={styles.history}>
                          {events.map((event, index) => (
                            <li
                              key={`${event.ts}-${event.kind}-${index}`}
                              className={styles.historyRow}
                            >
                              <span className={styles.historyKind}>
                                {EVENT_LABEL[event.kind] ?? 'Event'}
                              </span>
                              <time className={styles.historyMeta} dateTime={event.ts}>
                                {formatAge(event.ts) ?? event.ts}
                              </time>
                            </li>
                          ))}
                        </ol>
                      )}
                      {historyError && (
                        <p className={styles.historyError} role="status">
                          Couldn&apos;t refresh the event history — showing the last loaded history.
                        </p>
                      )}
                    </>
                  )}
                </section>
                {task.children.length === 0 ? (
                  <p className={styles.empty}>No bound children.</p>
                ) : (
                  <ul className={styles.children}>
                    {task.children.map((child) => {
                      // The child's own identity is its repo plus number
                      // ref — exactly what the action endpoints take,
                      // shown uniformly as owner/repo#N (F25).
                      const target = `${child.repo}${child.id}`
                      // A lone child repeating the task's own ref would
                      // print it twice; the head already carries it (F25).
                      const showRef = !(task.children.length === 1 && target === task.id)
                      const ask = askFor(child)
                      const confirmFor =
                        pending !== null && pending.target === target ? pending : null
                      const childStarted = started.has(target)
                      const age = formatAge(child.parkedAt)
                      // Receipt header (F24): the first line is the
                      // command/exit-code prefix; everything after it
                      // stays in the pre. No first line → 'Receipt'.
                      const receiptLines = child.receipt.split('\n')
                      const carriesCommand = receiptLines[0].trim() !== ''
                      const receiptPrefix = carriesCommand ? receiptLines[0] : 'Receipt'
                      const receiptBody = carriesCommand
                        ? receiptLines.slice(1).join('\n')
                        : child.receipt
                      return (
                        <li key={target} className={styles.child}>
                          <div className={styles.childHead}>
                            {showRef && (
                              <span className={`${styles.childRef} ${styles.mono}`}>{target}</span>
                            )}
                            <span className={styles.badge} data-column={child.column}>
                              {child.column}
                            </span>
                          </div>
                          {ask !== null && (
                            <p className={styles.ask} role="status">
                              {ask}
                            </p>
                          )}
                          {child.parkReasons.length > 0 && (
                            <div className={styles.park}>
                              <div className={styles.parkHead}>
                                <h3
                                  className={styles.parkTitle}
                                  title="Why the factory stopped and handed the task back"
                                >
                                  Park reasons
                                </h3>
                                {age !== null && (
                                  <span className={styles.parkStamp}>
                                    latest park reason · {age === 'just now' ? age : `${age} ago`}
                                  </span>
                                )}
                              </div>
                              <ul>
                                {child.parkReasons.map((reason) => (
                                  <li key={reason}>
                                    {reason}{' '}
                                    <a
                                      className={styles.parkLink}
                                      href={issueUrl(child)}
                                      target="_blank"
                                      rel="noreferrer"
                                    >
                                      Open on the issue
                                    </a>
                                  </li>
                                ))}
                              </ul>
                            </div>
                          )}
                          {child.receipt.trim() !== '' && (
                            <div className={styles.receiptBlock}>
                              {/* h4 under the park h3; h3 when this row has
                                  no park block — heading order never skips
                                  (F24/F31). */}
                              {child.parkReasons.length > 0 ? (
                                <h4
                                  className={styles.parkTitle}
                                  title="What the factory ran at this step and how it ended"
                                >
                                  Receipt
                                </h4>
                              ) : (
                                <h3
                                  className={styles.parkTitle}
                                  title="What the factory ran at this step and how it ended"
                                >
                                  Receipt
                                </h3>
                              )}
                              <span className={styles.receiptPrefix}>{receiptPrefix}</span>
                              {receiptBody.trim() !== '' && (
                                <pre className={styles.receipt}>{receiptBody}</pre>
                              )}
                            </div>
                          )}
                          {child.column === 'In review' ? (
                            child.prUrl !== '' && (
                              <a className={styles.reviewLink} href={child.prUrl} rel="noreferrer">
                                Review pull request
                              </a>
                            )
                          ) : childStarted ? (
                            <p className={styles.startedHint}>
                              Started — the board updates on its next refresh.
                            </p>
                          ) : confirmFor ? (
                            <div className={styles.confirm}>
                              <span>{CONFIRM_PROMPT[confirmFor.verb]}</span>
                              <button
                                type="button"
                                ref={confirmRef}
                                className={styles.actionBtn}
                                disabled={sending}
                                onClick={() => void fire(confirmFor.verb, target)}
                                onKeyDown={(event) => {
                                  // Enter confirms from the focused
                                  // control; preventDefault keeps the
                                  // browser's own click from doubling the
                                  // POST (F28).
                                  if (event.key === 'Enter') {
                                    event.preventDefault()
                                    if (!sending) {
                                      void fire(confirmFor.verb, target)
                                    }
                                  }
                                }}
                              >
                                {sending ? 'Starting…' : 'Confirm'}
                              </button>
                              <button
                                type="button"
                                className={styles.actionBtn}
                                disabled={sending}
                                onClick={() => setPending(null)}
                              >
                                Cancel
                              </button>
                            </div>
                          ) : (
                            <div className={styles.actions}>
                              <button
                                type="button"
                                className={`${styles.actionBtn} ${screenStyles.actionBtnPrimary}`}
                                data-verb="requeue"
                                data-target={target}
                                title="Restart implement from the issue."
                                disabled={sending}
                                onClick={() => openConfirm(target, 'requeue')}
                              >
                                <span className={styles.actionName}>Requeue</span>
                                <span className={styles.actionSub}>restart implement</span>
                              </button>
                              <button
                                type="button"
                                className={styles.actionBtn}
                                data-verb="retriage"
                                data-target={target}
                                title="Start over from triage."
                                disabled={sending}
                                onClick={() => openConfirm(target, 'retriage')}
                              >
                                <span className={styles.actionName}>Re-triage</span>
                                <span className={styles.actionSub}>start over from triage</span>
                              </button>
                            </div>
                          )}
                        </li>
                      )
                    })}
                  </ul>
                )}
              </div>
              <details className={styles.glossary}>
                <summary>What do these do?</summary>
                <dl>
                  <dt>Requeue</dt>
                  <dd>Restarts implement from the issue, where the task stopped.</dd>
                  <dt>Re-triage</dt>
                  <dd>
                    Starts over from triage — checks labels and readiness before implement runs
                    again.
                  </dd>
                  <dt>Receipts</dt>
                  <dd>What the factory ran at that step and how it ended.</dd>
                  <dt>Park reasons</dt>
                  <dd>Why the factory stopped and handed the task back to you.</dd>
                </dl>
              </details>
            </>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

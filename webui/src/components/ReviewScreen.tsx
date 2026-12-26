import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { useAction } from '../action'
import type { ToastState } from '../action'
import { useConfirmFocus, useEscConfirm } from '../confirm'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import { formatAge } from '../time'
import type { Board, Child, Task } from '../types'

// One awaiting-review row: the PR-keyed action target (the PR number
// comes from the URL, which can differ from the issue id), the child it
// was built from, and the parent task the evidence line points back to.
interface ReviewItem {
  target: string
  repo: string
  pr: number
  title: string
  prUrl: string
  child: Child
  parent: Task
}

// Gate vocabulary → the three dot states the evidence line shows
// (F86): pass / review / needs-human — the same queue/verdict label
// subset the wire carries.
type GateState = 'pass' | 'review' | 'needs-human'

const GATE_STATE: Record<string, GateState> = {
  'factory:ready': 'pass',
  'factory-approved': 'pass',
  'factory:review': 'review',
  'factory:needs-human': 'needs-human',
  'factory:needs-info': 'needs-human',
  'factory:needs-maintainer': 'needs-human',
  'factory-request-changes': 'needs-human',
}

const GATE_WORD: Record<GateState, string> = {
  pass: 'pass',
  review: 'review',
  'needs-human': 'needs a human',
}

// The review backlog: children sitting in In review with a parseable
// pull-request URL, sorted by repo then PR number (F97). In-review
// children without a usable link are counted for the footer instead of
// being silently dropped (F96).
function reviewItems(board: Board | null): { items: ReviewItem[]; skipped: number } {
  const items: ReviewItem[] = []
  let skipped = 0
  for (const task of board?.tasks ?? []) {
    for (const child of task.children) {
      if (child.column !== 'In review') {
        continue
      }
      const pr = child.prUrl === '' ? null : /\/pull\/(\d+)/.exec(child.prUrl)
      if (pr === null) {
        skipped += 1
        continue
      }
      items.push({
        target: `${child.repo}#${pr[1]}`,
        repo: child.repo,
        pr: Number(pr[1]),
        title: child.title,
        prUrl: child.prUrl,
        child,
        parent: task,
      })
    }
  }
  items.sort((a, b) => (a.repo === b.repo ? a.pr - b.pr : a.repo < b.repo ? -1 : 1))
  return { items, skipped }
}

// A row's hold is keyed by this label signature: when the poll carries
// a different signature, the verdict arrived and the hold lifts (F84).
const labelsSig = (child: Child) => child.labels.join('\u0000')

// board === null means "the poll hasn't delivered yet". The screen can't
// see the header's error state, so after one poll cycle without data it
// reports its own failure — never "empty" (F83).
const LOAD_GRACE_MS = 5000

function navigateBoard() {
  window.dispatchEvent(new CustomEvent('foundry:navigate', { detail: 'board' }))
}

// Review lists the awaiting-review pull requests behind the same
// confirm→POST→refusal→202 contract every screen obeys, with a per-row
// hold after 202 (F84), a sequential batch runner (F90), and three
// honest non-data states: loading skeleton, empty with a Board way out,
// and a load failure (F83/F85).
export function ReviewScreen({ board }: { board: Board | null }) {
  const [confirming, setConfirming] = useState<string | null>(null)
  const [batchConfirm, setBatchConfirm] = useState(false)
  const [batching, setBatching] = useState(false)
  // Per-row transient state: 'starting' while its POST is in flight,
  // 'refused' when it didn't start — each row carries its own outcome.
  const [rowStates, setRowStates] = useState<Record<string, 'starting' | 'refused'>>({})
  // target → labels signature captured at the 202, held until the poll
  // brings a different signature (the verdict) or the row leaves.
  const [holds, setHolds] = useState<Record<string, string>>({})
  const [loadFailed, setLoadFailed] = useState(false)
  const { sending, toast, setToast, act } = useAction()
  const { items, skipped } = reviewItems(board)

  const listRef = useRef<HTMLUListElement>(null)
  const batchBtnRef = useRef<HTMLButtonElement>(null)
  const focusAfter = useRef<string | null>(null)
  const rowConfirmRef = useConfirmFocus<HTMLButtonElement>(confirming !== null)
  const batchConfirmRef = useConfirmFocus<HTMLButtonElement>(batchConfirm)
  useEscConfirm(confirming !== null || batchConfirm, cancelActive)

  useEffect(() => {
    if (board !== null) {
      setLoadFailed(false)
      return
    }
    const timer = window.setTimeout(() => setLoadFailed(true), LOAD_GRACE_MS)
    return () => window.clearTimeout(timer)
  }, [board])

  // Focus restore after a confirm resolves or cancels (F87): the
  // confirm's buttons are gone by then, so the row is re-focused once
  // the step it left is actually closed.
  useEffect(() => {
    if (confirming !== null || batchConfirm || batching) {
      return
    }
    const want = focusAfter.current
    if (want === null) {
      return
    }
    focusAfter.current = null
    if (want === 'batch') {
      batchBtnRef.current?.focus()
      return
    }
    focusRow(want)
  })

  function rowElement(target: string): HTMLElement | null {
    const list = listRef.current
    if (list === null) {
      return null
    }
    for (const node of Array.from(list.children)) {
      const el = node as HTMLElement
      if (el.dataset.target === target) {
        return el
      }
    }
    return null
  }

  // Focus a row's own verb button, or its pull-request link when the
  // verb is held or disabled. Shared by j/k and by the focus restore
  // after a confirm step (F87).
  function focusRow(target: string) {
    const row = rowElement(target)
    if (row === null) {
      return
    }
    const run = row.querySelector<HTMLButtonElement>('button[data-run]')
    if (run !== null && !run.disabled) {
      run.focus()
      return
    }
    row.querySelector<HTMLAnchorElement>('a')?.focus()
  }

  function cancelActive() {
    if (batchConfirm) {
      focusAfter.current = 'batch'
      setBatchConfirm(false)
      return
    }
    if (confirming !== null) {
      focusAfter.current = confirming
      setConfirming(null)
    }
  }

  async function review(target: string) {
    const item = items.find((candidate) => candidate.target === target) ?? null
    setRowStates((prev) => ({ ...prev, [target]: 'starting' }))
    const outcome = await act('review', { target }, `Review started for ${target} — see Run`)
    if (outcome?.kind === 'started') {
      setRowStates((prev) => {
        const next = { ...prev }
        delete next[target]
        return next
      })
      if (item !== null) {
        setHolds((prev) => ({ ...prev, [target]: labelsSig(item.child) }))
      }
    } else {
      setRowStates((prev) => ({ ...prev, [target]: 'refused' }))
    }
    focusAfter.current = target
    setConfirming(null)
  }

  async function runAll() {
    const plan = items
    setBatchConfirm(false)
    focusAfter.current = 'batch'
    setBatching(true)
    setRowStates((prev) => {
      const next = { ...prev }
      for (const item of plan) {
        next[item.target] = 'starting'
      }
      return next
    })
    try {
      // Sequential posts with per-row progress: each row resolves to
      // its own hold or refusal before the next one starts (F90).
      for (const item of plan) {
        const outcome = await act(
          'review',
          { target: item.target },
          `Review started for ${item.target} — see Run`,
        )
        if (outcome?.kind === 'started') {
          setHolds((prev) => ({ ...prev, [item.target]: labelsSig(item.child) }))
          setRowStates((prev) => {
            const next = { ...prev }
            delete next[item.target]
            return next
          })
        } else {
          setRowStates((prev) => ({ ...prev, [item.target]: 'refused' }))
        }
      }
    } finally {
      setBatching(false)
    }
  }

  // j/k move between rows, o opens the focused row's pull request,
  // r opens its confirm — the model the hint line advertises (F90).
  function handleKeyDown(event: KeyboardEvent<HTMLElement>) {
    if (event.metaKey || event.ctrlKey || event.altKey) {
      return
    }
    const target = event.target
    if (
      target instanceof HTMLInputElement ||
      target instanceof HTMLTextAreaElement ||
      target instanceof HTMLSelectElement
    ) {
      return
    }
    const row = target instanceof Element ? target.closest('li') : null
    const current =
      row instanceof HTMLElement && row.dataset.target !== undefined
        ? items.findIndex((item) => item.target === row.dataset.target)
        : -1
    if (event.key === 'j' || event.key === 'k') {
      if (items.length === 0) {
        return
      }
      event.preventDefault()
      const delta = event.key === 'j' ? 1 : -1
      const next =
        current < 0
          ? delta > 0
            ? 0
            : items.length - 1
          : Math.min(items.length - 1, Math.max(0, current + delta))
      focusRow(items[next].target)
      return
    }
    if (current < 0) {
      return
    }
    const item = items[current]
    if (event.key === 'o') {
      event.preventDefault()
      window.open(item.prUrl, '_blank', 'noreferrer')
      return
    }
    if (event.key === 'r') {
      if (
        confirming !== null ||
        batchConfirm ||
        batching ||
        sending ||
        rowStates[item.target] === 'starting' ||
        holds[item.target] === labelsSig(item.child)
      ) {
        return
      }
      event.preventDefault()
      setConfirming(item.target)
    }
  }

  // This screen's toast: the back-pressure link renders here as its own
  // line with the GitHub name (F89); Toast.tsx's label is not ours to
  // change, so the reviewUrl rides outside it.
  let toastView: ToastState | null = toast
  let ghUrl: string | undefined
  if (toast !== null) {
    const { reviewUrl, ...rest } = toast
    toastView = rest
    ghUrl = reviewUrl
  }

  return (
    <section className={styles.screen} aria-label="Reviews" onKeyDown={handleKeyDown}>
      <h2 className={styles.title}>Reviews</h2>
      <div className={styles.revHead}>
        {items.length > 0 && (
          <p className={styles.revCount}>
            {items.length} pull request{items.length === 1 ? '' : 's'} awaiting review.
          </p>
        )}
        <p className={styles.lede}>omp reviews the PR; you merge on GitHub.</p>
        <p className={styles.revHint}>
          Run review asks omp to review the pull request; the verdict lands on the pull request on
          GitHub.
        </p>
      </div>
      {toastView !== null && (
        <div className={styles.revToastWrap}>
          <Toast toast={toastView} onDismiss={() => setToast(null)} />
          {ghUrl !== undefined && (
            <a className={styles.rowLink} href={ghUrl} target="_blank" rel="noreferrer">
              Open GitHub review list
            </a>
          )}
        </div>
      )}
      {board === null ? (
        loadFailed ? (
          <p className={styles.revError}>
            Couldn&apos;t load the review queue — the board keeps retrying.
          </p>
        ) : (
          <>
            <div className={styles.revSkeleton} aria-hidden="true">
              <span className={styles.revSkeletonLine} />
              <span className={styles.revSkeletonLine} />
            </div>
            <p className={styles.empty}>Loading the review queue…</p>
          </>
        )
      ) : items.length === 0 ? (
        <>
          <div className={styles.revEmpty}>
            <p className={styles.empty}>
              Nothing awaiting review. Children arrive here when a task opens a draft PR.
            </p>
            <button type="button" className={styles.btn} onClick={navigateBoard}>
              Open the board
            </button>
          </div>
          {skipped > 0 && <p className={styles.revFoot}>{skipped} without a link — skipped</p>}
        </>
      ) : (
        <>
          <div className={styles.revToolbar}>
            {batchConfirm ? (
              <div
                className={styles.confirm}
                role="alertdialog"
                aria-label={`Run review for all ${items.length} pull requests?`}
              >
                <span>Run review for all {items.length} pull requests?</span>
                <button
                  ref={batchConfirmRef}
                  type="button"
                  className={styles.btn}
                  disabled={sending}
                  onClick={() => void runAll()}
                >
                  Confirm
                </button>
                <button type="button" className={styles.btn} onClick={cancelActive}>
                  Cancel
                </button>
              </div>
            ) : (
              <button
                ref={batchBtnRef}
                type="button"
                className={`${styles.btn} ${styles.btnPrimary}`}
                disabled={sending || batching || confirming !== null}
                onClick={() => setBatchConfirm(true)}
              >
                Run review for all ({items.length})
              </button>
            )}
            <span className={styles.revHints}>j/k move · o open · r run review</span>
          </div>
          <div className={styles.card}>
            <ul ref={listRef} className={styles.rows}>
              {items.map((item) => {
                const status = rowStates[item.target]
                const held = holds[item.target] === labelsSig(item.child)
                const busy = sending || batching || status === 'starting'
                const otherConfirm = confirming !== null && confirming !== item.target
                const gates = Array.from(
                  new Set(
                    item.child.labels
                      .map((label) => GATE_STATE[label])
                      .filter((state): state is GateState => state !== undefined),
                  ),
                )
                const age = formatAge(item.child.prOpenedAt)
                return (
                  <li
                    key={item.target}
                    className={styles.rowCard}
                    data-kind="pr"
                    data-target={item.target}
                  >
                    <span className={styles.rowTarget}>{item.target}</span>
                    <span className={styles.rowTitle}>{item.title}</span>
                    {status === 'starting' && (
                      <span className={styles.revState} data-kind="busy">
                        Starting review…
                      </span>
                    )}
                    {held && (
                      <span className={styles.revState} data-kind="wait">
                        Review started — see Run
                      </span>
                    )}
                    {status === 'refused' && (
                      <span className={styles.revState} data-kind="bad">
                        Review didn&apos;t start — see the message above
                      </span>
                    )}
                    <a
                      className={styles.rowLink}
                      href={item.prUrl}
                      target="_blank"
                      rel="noreferrer"
                    >
                      Open pull request
                      <svg
                        className={styles.revLinkIcon}
                        width="12"
                        height="12"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        aria-hidden="true"
                        focusable="false"
                      >
                        <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                        <polyline points="15 3 21 3 21 9" />
                        <line x1="10" y1="14" x2="21" y2="3" />
                      </svg>
                    </a>
                    {confirming === item.target ? (
                      <div
                        className={styles.confirm}
                        role="alertdialog"
                        aria-label={`Run review for ${item.target}?`}
                      >
                        <span>Run review for {item.target}?</span>
                        <button
                          ref={rowConfirmRef}
                          type="button"
                          className={styles.btn}
                          disabled={sending}
                          onClick={() => void review(item.target)}
                        >
                          Confirm
                        </button>
                        <button type="button" className={styles.btn} onClick={cancelActive}>
                          Cancel
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        data-run=""
                        className={`${styles.btn} ${styles.btnPrimary}`}
                        disabled={busy || held || otherConfirm || batchConfirm}
                        aria-busy={status === 'starting'}
                        onClick={() => setConfirming(item.target)}
                      >
                        Run review
                      </button>
                    )}
                    <span className={styles.revEvidence}>
                      <button type="button" className={styles.revParent} onClick={navigateBoard}>
                        <span aria-hidden="true">← </span>
                        {item.parent.title} ({item.parent.id})
                      </button>
                      {age !== null && (
                        <>
                          <span aria-hidden="true">·</span>
                          <span>opened {age}</span>
                        </>
                      )}
                      {gates.length > 0 && (
                        <>
                          <span aria-hidden="true">·</span>
                          <span
                            className={styles.revGates}
                            role="img"
                            aria-label={`gates: ${gates
                              .map((state) => GATE_WORD[state])
                              .join(', ')}`}
                          >
                            gates
                            {gates.map((state) => (
                              <span
                                key={state}
                                className={styles.revDot}
                                data-gate={state}
                                aria-hidden="true"
                              />
                            ))}
                          </span>
                        </>
                      )}
                    </span>
                  </li>
                )
              })}
            </ul>
            {skipped > 0 && <p className={styles.revFoot}>{skipped} without a link — skipped</p>}
          </div>
        </>
      )}
    </section>
  )
}

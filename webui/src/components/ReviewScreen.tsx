import { useState } from 'react'
import { useAction } from '../action'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { Board } from '../types'

interface ReviewItem {
  target: string
  repo: string
  title: string
  prUrl: string
}

// The review backlog straight from board data: children sitting in
// In review with a pull request. The action target carries the PR number
// from the pull-request URL, which can differ from the issue id.
function reviewItems(board: Board | null): ReviewItem[] {
  const items: ReviewItem[] = []
  for (const task of board?.tasks ?? []) {
    for (const child of task.children) {
      if (child.column !== 'In review' || child.prUrl === '') {
        continue
      }
      const pr = /\/pull\/(\d+)/.exec(child.prUrl)
      if (pr === null) {
        continue
      }
      items.push({
        target: `${child.repo}#${pr[1]}`,
        repo: child.repo,
        title: child.title,
        prUrl: child.prUrl,
      })
    }
  }
  return items
}

// Review lists the awaiting-review pull requests and gates the `review`
// verb behind the same inline confirm the drawer uses; an empty backlog
// renders its own state.
export function ReviewScreen({ board }: { board: Board | null }) {
  const [confirming, setConfirming] = useState<string | null>(null)
  const { sending, toast, act } = useAction()

  async function review(target: string) {
    await act('review', { target })
    setConfirming(null)
  }

  const items = reviewItems(board)

  return (
    <section className={styles.screen} aria-label="Review">
      <h2 className={styles.title}>Review</h2>
      <p className={styles.lede}>Pull requests awaiting the factory’s review.</p>
      <Toast toast={toast} />
      <div className={styles.card}>
        {items.length === 0 ? (
          <p className={styles.empty}>The review queue is empty.</p>
        ) : (
          <ul className={styles.rows}>
            {items.map((item) => (
              <li key={item.target} className={styles.rowCard} data-kind="pr">
                <span className={styles.rowTarget}>{item.target}</span>
                <span className={styles.rowTitle}>{item.title}</span>
                <a className={styles.rowLink} href={item.prUrl} rel="noreferrer">
                  Review pull request
                </a>
                {confirming === item.target ? (
                  <div className={styles.confirm}>
                    <span>Run review for {item.target}?</span>
                    <button
                      type="button"
                      className={styles.btn}
                      disabled={sending}
                      onClick={() => void review(item.target)}
                    >
                      Confirm
                    </button>
                    <button
                      type="button"
                      className={styles.btn}
                      onClick={() => setConfirming(null)}
                    >
                      Cancel
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    className={`${styles.btn} ${styles.btnPrimary}`}
                    disabled={sending}
                    onClick={() => setConfirming(item.target)}
                  >
                    Review
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  )
}

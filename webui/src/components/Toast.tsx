import styles from './Screen.module.css'
import type { ToastState } from '../action'

// The synchronous refusal/start toast every screen renders: the reason as
// text, the back-pressure backlog as text, the review queue as a link —
// the same vocabulary the drawer's toast carries.
export function Toast({ toast }: { toast: ToastState | null }) {
  if (toast === null) {
    return null
  }
  return (
    <div className={styles.toast} data-kind={toast.kind} role="alert">
      <span className={styles.toastText}>{toast.text}</span>
      {toast.backlog !== undefined && (
        <span className={styles.toastMeta}>Backlog: {toast.backlog}</span>
      )}
      {toast.reviewUrl !== undefined && (
        <a className={styles.toastLink} href={toast.reviewUrl} rel="noreferrer">
          Open review queue
        </a>
      )}
    </div>
  )
}

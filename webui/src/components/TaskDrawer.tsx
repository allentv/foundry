import * as Dialog from '@radix-ui/react-dialog'
import styles from './TaskDrawer.module.css'
import type { Task } from '../types'

interface TaskDrawerProps {
  task: Task | null
  onClose: () => void
}

// The drawer is a Radix dialog: focus trap, Escape, and overlay click are
// the primitive's behavior; the child rows are untrusted text rendered as
// JSX expressions only.
export function TaskDrawer({ task, onClose }: TaskDrawerProps) {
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
              <div className={styles.body}>
                {task.children.length === 0 ? (
                  <p className={styles.empty}>No bound children.</p>
                ) : (
                  <ul className={styles.children}>
                    {task.children.map((child) => (
                      <li key={child.id} className={styles.child}>
                        <div className={styles.childHead}>
                          <span className={`${styles.childId} ${styles.mono}`}>{child.id}</span>
                          <span className={styles.childRepo}>{child.repo}</span>
                          <span className={styles.badge} data-column={child.column}>
                            {child.column}
                          </span>
                        </div>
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
                      </li>
                    ))}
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

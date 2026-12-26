import { useId, useState } from 'react'
import { useAction } from '../action'
import type { ActionOutcome, ToastState } from '../action'
import { FolderBrowser } from './FolderBrowser'
import styles from './Screen.module.css'
import { Toast } from './Toast'

// The screen-level slot a screen hands its TargetPicker (F46): one
// sending flag, one toast state, one act() — so add/remove outcomes
// land in the screen's single role="alert" region instead of a second
// one owned by the picker.
export interface ActionSlot {
  sending: boolean
  toast: ToastState | null
  setToast: (toast: ToastState | null) => void
  act: (verb: string, body: Record<string, unknown>, done?: string) => Promise<ActionOutcome | null>
}

interface TargetPickerProps {
  targets: string[]
  value: string
  onChange: (slug: string) => void
  // F46: screens pass their slot in; rendered standalone, the picker
  // keeps a private one of its own.
  action?: ActionSlot
}

// TargetPicker is the New task screen's target chooser: one pill per
// configured target (selected via aria-pressed, removed behind the
// inline confirm), plus the "Add target…" affordance that opens the
// folder browser. Both mutations obey the confirm-refusal-poll
// contract: cancel sends nothing, refusals toast without changing the
// chip list, and an accepted add/remove surfaces its success toast
// immediately while the chip list itself follows the board's poll.
// With no `action` prop the picker owns a private toast slot; screens
// pass theirs in so the screen keeps exactly one (F46).
export function TargetPicker({ targets, value, onChange, action }: TargetPickerProps) {
  const labelId = useId()
  const hintId = useId()
  const [removing, setRemoving] = useState<string | null>(null)
  const [browserOpen, setBrowserOpen] = useState(false)
  const local = useAction()
  const { sending, toast, setToast, act } = action ?? local
  // F45: until the user picks, nothing is selected — the placeholder
  // says so instead of a silent first-target default.
  const choosing = targets.length > 0 && value === ''

  async function remove(slug: string) {
    const outcome = await act('remove-target', { target: slug })
    setRemoving(null)
    if (outcome?.kind === 'output') {
      setToast({ kind: 'ok', text: `Target removed — ${outcome.output}` })
    }
  }

  return (
    <div className={styles.field}>
      <span className={styles.label} id={labelId}>
        Target
      </span>
      {action === undefined && <Toast toast={toast} />}
      {targets.length === 0 && (
        <p className={styles.empty}>No target configured yet — add one to file tasks.</p>
      )}
      {choosing && (
        <p className={styles.ntHint} id={hintId}>
          choose a target
        </p>
      )}
      <ul
        className={styles.picker}
        aria-labelledby={labelId}
        aria-describedby={choosing ? hintId : undefined}
      >
        {targets.map((slug) => (
          <li key={slug} className={styles.chipItem}>
            <button
              type="button"
              className={styles.chip}
              aria-pressed={value === slug}
              disabled={sending}
              onClick={() => onChange(slug)}
            >
              {slug}
            </button>
            <button
              type="button"
              className={`${styles.chipRemove} ${styles.ntChipRemove}`}
              aria-label={`Remove ${slug}`}
              disabled={sending}
              onClick={() => setRemoving(slug)}
            >
              &times;
            </button>
          </li>
        ))}
        <li className={styles.chipItem}>
          <button
            type="button"
            className={`${styles.chip} ${styles.chipAdd}`}
            disabled={sending}
            onClick={() => setBrowserOpen(true)}
          >
            Add target…
          </button>
        </li>
      </ul>

      {removing !== null && (
        <div className={styles.confirm}>
          <span>Remove {removing} from this board?</span>
          <button
            type="button"
            className={styles.btn}
            disabled={sending}
            onClick={() => void remove(removing)}
          >
            Confirm
          </button>
          <button type="button" className={styles.btn} onClick={() => setRemoving(null)}>
            Cancel
          </button>
        </div>
      )}

      <FolderBrowser
        open={browserOpen}
        onOpenChange={setBrowserOpen}
        configured={targets}
        onAdded={(slug) => {
          setBrowserOpen(false)
          setToast({ kind: 'ok', text: `Target added — ${slug}` })
        }}
      />
    </div>
  )
}

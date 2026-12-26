import { useEffect, useRef } from 'react'

// The confirm-swap focus contract (F28, F42, F87): opening a confirm
// step moves focus to its Confirm control — the clicked button has
// unmounted, and focus must never fall to <body>. Cancelling restores
// focus to the invoking control.
export function useConfirmFocus<T extends HTMLElement>(open: boolean) {
  const ref = useRef<T>(null)
  useEffect(() => {
    if (open) {
      ref.current?.focus()
    }
  }, [open])
  return ref
}

// Escape cancels an open confirm step, everywhere it appears (F41,
// F50, F87, F125). Bound only while the step is open.
export function useEscConfirm(open: boolean, cancel: () => void) {
  const onCancel = useRef(cancel)
  onCancel.current = cancel
  useEffect(() => {
    if (!open) {
      return
    }
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.stopPropagation()
        onCancel.current()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [open])
}

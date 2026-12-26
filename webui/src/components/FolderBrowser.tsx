import * as Dialog from '@radix-ui/react-dialog'
import { useCallback, useEffect, useState } from 'react'
import { fetchListing, useAction } from '../action'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { FSEntry, FSListing } from '../types'

interface FolderBrowserProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  // onAdded carries the derived slug of an accepted add: the picker
  // owns the success toast (the dialog closes with the request).
  onAdded: (slug: string) => void
}

// childPath joins a listing dir and an entry name; the server Cleans
// what it receives, so no client-side normalization is needed.
function childPath(parent: string, name: string): string {
  return `${parent === '/' ? '' : parent}/${name}`
}

// parentPath is the Up target, derived client-side from the listing.
function parentPath(current: string): string | null {
  const trimmed = current.replace(/\/+$/, '')
  if (trimmed === '' || trimmed === '/') {
    return null
  }
  const idx = trimmed.lastIndexOf('/')
  return idx <= 0 ? '/' : trimmed.slice(0, idx)
}

// FolderBrowser is the onboarding picker's browser: a Radix dialog
// (focus trap, Escape, overlay — the drawer's own primitive) over the
// read-only listing endpoint. Browsing only ever GETs; the mutating
// `add-target` POST happens solely behind the inline confirm, and a
// refusal toasts inside the dialog with the picker unchanged (spec:
// "Onboarding a target from the New task screen").
export function FolderBrowser({ open, onOpenChange, onAdded }: FolderBrowserProps) {
  const [listing, setListing] = useState<FSListing | null>(null)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const [pathInput, setPathInput] = useState('')
  const [selected, setSelected] = useState<FSEntry | null>(null)
  const [selectedPath, setSelectedPath] = useState('')
  const [confirming, setConfirming] = useState(false)
  const { sending, toast, act } = useAction()

  const load = useCallback(async (path?: string) => {
    setLoading(true)
    setFailed(false)
    const next = await fetchListing(path)
    setLoading(false)
    if (next === null) {
      setFailed(true)
      return
    }
    setListing(next)
    setPathInput(next.path)
    setSelected(null)
    setConfirming(false)
  }, [])

  useEffect(() => {
    if (open) {
      void load()
    } else {
      // Reopening starts clean; the listing itself is refetched.
      setListing(null)
      setFailed(false)
      setSelected(null)
      setConfirming(false)
    }
  }, [open, load])

  function navigate(name: string) {
    if (listing === null) {
      return
    }
    void load(childPath(listing.path, name))
  }

  function pick(entry: FSEntry) {
    if (listing === null) {
      return
    }
    setSelected(entry)
    setSelectedPath(childPath(listing.path, entry.name))
    setConfirming(false)
  }

  async function add() {
    if (selected === null) {
      return
    }
    const outcome = await act('add-target', { path: selectedPath })
    setConfirming(false)
    if (outcome?.kind === 'output' && selected.slug !== null) {
      onAdded(selected.slug)
    }
  }

  const up = listing === null ? null : parentPath(listing.path)

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className={styles.overlay} />
        <Dialog.Content className={styles.browser} aria-describedby={undefined}>
          <div className={styles.browserHead}>
            <Dialog.Title className={styles.browserTitle}>Add a target</Dialog.Title>
            <Dialog.Close className={styles.close} aria-label="Close browser">
              &times;
            </Dialog.Close>
          </div>

          <div className={styles.pathBar}>
            <label className={styles.visuallyHidden} htmlFor="browser-path">
              Directory path
            </label>
            <input
              id="browser-path"
              className={`${styles.input} ${styles.pathInput}`}
              type="text"
              value={pathInput}
              onChange={(event) => setPathInput(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter' && pathInput.trim() !== '') {
                  event.preventDefault()
                  void load(pathInput.trim())
                }
              }}
            />
            <button
              type="button"
              className={styles.btn}
              disabled={loading || pathInput.trim() === ''}
              onClick={() => void load(pathInput.trim())}
            >
              Go
            </button>
            <button
              type="button"
              className={styles.btn}
              disabled={loading || up === null}
              onClick={() => up !== null && void load(up)}
            >
              Up
            </button>
          </div>

          <Toast toast={toast} />

          {loading ? (
            <p className={styles.empty} role="status">
              Loading folder…
            </p>
          ) : failed ? (
            <p className={styles.browserError} role="alert">
              Cannot read that folder. Check the path — it must be an absolute directory the foundry
              process can read.
            </p>
          ) : listing !== null && listing.entries.length === 0 ? (
            <p className={styles.empty}>This folder is empty.</p>
          ) : listing !== null ? (
            <>
              <ul className={styles.entries} aria-label="Folder entries">
                {listing.entries.map((entry) => {
                  const entryPath = childPath(listing.path, entry.name)
                  const isSelected =
                    selected !== null && selected.name === entry.name && selectedPath === entryPath
                  if (!entry.dir) {
                    return (
                      <li key={entryPath} className={styles.entryFile}>
                        {entry.name}
                      </li>
                    )
                  }
                  if (entry.checkout) {
                    return (
                      <li key={entryPath} className={styles.entryItem}>
                        <button
                          type="button"
                          className={styles.entryBtn}
                          aria-pressed={isSelected}
                          aria-label={`${entry.name} ${entry.slug ?? 'no origin remote'}`}
                          onClick={() => pick(entry)}
                        >
                          <span className={styles.entryName}>{entry.name}</span>
                          <span
                            className={styles.entrySlug}
                            data-noslug={entry.slug === null ? 'true' : undefined}
                          >
                            {entry.slug ?? 'no origin remote'}
                          </span>
                        </button>
                      </li>
                    )
                  }
                  return (
                    <li key={entryPath} className={styles.entryItem}>
                      <button
                        type="button"
                        className={styles.entryBtn}
                        aria-label={`${entry.name} folder`}
                        onClick={() => navigate(entry.name)}
                      >
                        <span className={styles.entryName}>{entry.name}</span>
                        <span className={styles.entryHint}>folder</span>
                      </button>
                    </li>
                  )
                })}
              </ul>
              {listing.truncated && (
                <p className={styles.empty}>
                  Showing the first {listing.entries.length} entries — use the path bar to narrow
                  down.
                </p>
              )}
            </>
          ) : null}

          <div className={styles.browserFoot}>
            {selected === null ? (
              <p className={styles.empty}>
                Select a git checkout — owner/repo is read from its origin remote.
              </p>
            ) : (
              <>
                <div className={styles.selection}>
                  <span
                    className={styles.selectionSlug}
                    data-noslug={selected.slug === null ? 'true' : undefined}
                  >
                    {selected.slug ?? 'no origin remote'}
                  </span>
                  <span className={styles.selectionPath}>{selectedPath}</span>
                </div>
                {selected.slug === null ? (
                  <p className={styles.browserError}>
                    This checkout has no origin remote, so foundry cannot derive owner/repo. Add one
                    with <code>git remote add origin &lt;url&gt;</code> and try again.
                  </p>
                ) : confirming ? (
                  <div className={styles.confirm}>
                    <span>
                      Add {selected.slug} from {selectedPath}?
                    </span>
                    <button
                      type="button"
                      className={styles.btn}
                      disabled={sending}
                      onClick={() => void add()}
                    >
                      Confirm
                    </button>
                    <button
                      type="button"
                      className={styles.btn}
                      onClick={() => setConfirming(false)}
                    >
                      Cancel
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    className={`${styles.btn} ${styles.btnPrimary}`}
                    onClick={() => setConfirming(true)}
                  >
                    Add target
                  </button>
                )}
              </>
            )}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

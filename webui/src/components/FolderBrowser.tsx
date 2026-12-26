import * as Dialog from '@radix-ui/react-dialog'
import {
  Fragment,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type UIEvent,
} from 'react'
import { fetchListing, useAction } from '../action'
import { keep, recall } from '../persist'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { FSEntry, FSListing } from '../types'

interface FolderBrowserProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  // onAdded carries the derived slug of an accepted add: the picker
  // owns the success toast (the dialog closes with the request).
  onAdded: (slug: string) => void
  // configured (F60) lists the slugs already on the board: matching
  // rows badge "on board" and the confirm step refuses the duplicate.
  // Optional, so the dialog keeps working until the parent wires it.
  configured?: string[]
}

// PagedListing extends the pinned wire shape with the additive `total`
// key — entries before the offset/cap window, the true size that
// drives scroll paging (F59). types.ts stays the base contract.
interface PagedListing extends FSListing {
  total?: number
}

// Recent is one "Recent checkouts" chip (F58): a picked checkout's
// path and slug, kept across dialog opens in persist.ts (session
// memory — resets on reload).
interface Recent {
  path: string
  slug: string
}

const RECENTS_KEY = 'folderBrowser.recents'
const RECENTS_MAX = 5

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

// breadcrumbPaths splits an absolute path into clickable segments:
// '/' → [/], '/home/dev' → [/, /home, /home/dev] (F58).
function breadcrumbPaths(path: string): { label: string; to: string }[] {
  const crumbs = [{ label: '/', to: '/' }]
  let acc = ''
  for (const part of path.split('/')) {
    if (part === '') {
      continue
    }
    acc += '/' + part
    crumbs.push({ label: part, to: acc })
  }
  return crumbs
}

// fetchPage reads one listing window for scroll paging (F59). The
// first page goes through action.fetchListing; deeper windows only
// add an offset to the same read-only GET.
async function fetchPage(path: string, offset: number): Promise<PagedListing | null> {
  try {
    const response = await fetch(`/api/board/fs?path=${encodeURIComponent(path)}&offset=${offset}`)
    if (!response.ok) {
      return null
    }
    return (await response.json()) as PagedListing
  } catch {
    return null
  }
}

// Authored inline glyphs (F57/F61): folder = navigates, git-branch =
// checkout (selects), document = plain file, chevron = the persistent
// "goes somewhere" mark on navigable rows. All decorative — every row
// carries its own accessible name.
const folderGlyph = (
  <svg
    className={styles.fbGlyph}
    width="15"
    height="15"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.4"
    aria-hidden="true"
    focusable="false"
  >
    <path d="M2 13V4.8A1.3 1.3 0 0 1 3.3 3.5h2.6L8.4 5.9h4.3A1.3 1.3 0 0 1 14 7.2V13a1.3 1.3 0 0 1-1.3 1.3H3.3A1.3 1.3 0 0 1 2 13Z" />
  </svg>
)

const checkoutGlyph = (
  <svg
    className={styles.fbGlyph}
    width="15"
    height="15"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.4"
    aria-hidden="true"
    focusable="false"
  >
    <circle cx="4.5" cy="4" r="1.7" />
    <circle cx="4.5" cy="12" r="1.7" />
    <circle cx="11.5" cy="5.5" r="1.7" />
    <path d="M4.5 5.7v4.6" />
    <path d="M11.5 7.2c0 2.2-2.4 3-5.5 4" />
  </svg>
)

const fileGlyph = (
  <svg
    className={styles.fbGlyph}
    width="15"
    height="15"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.4"
    aria-hidden="true"
    focusable="false"
  >
    <path d="M4.25 1.75h5.05L12.75 5.1v7.35a1.4 1.4 0 0 1-1.4 1.4H4.25a1.4 1.4 0 0 1-1.4-1.4V3.15a1.4 1.4 0 0 1 1.4-1.4Z" />
    <path d="M9.3 1.9v3.2h3.45" />
  </svg>
)

const chevronGlyph = (
  <svg
    className={styles.fbChevron}
    width="15"
    height="15"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.5"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
    focusable="false"
  >
    <path d="M6.25 3.5 10.75 8l-4.5 4.5" />
  </svg>
)

// FolderBrowser is the onboarding picker's browser: a Radix dialog
// (focus trap, Escape, overlay — the drawer's own primitive) over the
// read-only listing endpoint. Browsing only ever GETs; the mutating
// `add-target` POST happens solely behind the inline confirm, and a
// refusal toasts inside the dialog with the picker unchanged (spec:
// "Onboarding a target from the New task screen").
export function FolderBrowser({
  open,
  onOpenChange,
  onAdded,
  configured = [],
}: FolderBrowserProps) {
  const [listing, setListing] = useState<PagedListing | null>(null)
  const [loading, setLoading] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [failed, setFailed] = useState(false)
  const [pathInput, setPathInput] = useState('')
  const [selected, setSelected] = useState<FSEntry | null>(null)
  const [selectedPath, setSelectedPath] = useState('')
  const [confirming, setConfirming] = useState(false)
  const [recents, setRecents] = useState<Recent[]>(() => recall<Recent[]>(RECENTS_KEY) ?? [])
  const { sending, toast, act } = useAction()
  const pathRef = useRef<HTMLInputElement | null>(null)
  const rowsRef = useRef<Map<string, HTMLButtonElement>>(new Map())
  const keysRef = useRef({ text: '', at: 0 })
  const hintId = useId()
  const recentsId = useId()

  const load = useCallback(async (path?: string) => {
    setLoading(true)
    setFailed(false)
    // The attempted path lands in the bar immediately, so after a
    // failure Up and the error describe the same directory (F56).
    if (path !== undefined) {
      setPathInput(path)
    }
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
      // Reopening starts clean; the listing itself is refetched, and
      // the bar must not carry a path the next failure would blame.
      setListing(null)
      setFailed(false)
      setPathInput('')
      setSelected(null)
      setConfirming(false)
    }
  }, [open, load])

  // F63: the path field is the real entry point — its text stays
  // pre-selected whenever a load lands, so the next keystroke
  // replaces it rather than appending.
  useEffect(() => {
    if (open && listing !== null && document.activeElement === pathRef.current) {
      pathRef.current?.select()
    }
  }, [open, listing])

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
    const path = childPath(listing.path, entry.name)
    setSelected(entry)
    setSelectedPath(path)
    setConfirming(false)
    // F58: picking a checkout seeds the session recents strip.
    if (entry.slug !== null) {
      const next = [{ path, slug: entry.slug }, ...recents.filter((r) => r.path !== path)].slice(
        0,
        RECENTS_MAX,
      )
      setRecents(next)
      keep(RECENTS_KEY, next)
    }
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

  const shown = listing?.entries.length ?? 0
  const total = listing?.total ?? shown
  const hasMore = listing !== null && shown < total

  // F59: scrolling near the end fetches the next window at
  // offset = entries shown. The append is dropped if the user
  // navigated away while the request was in flight.
  async function loadMore() {
    if (listing === null || loading || loadingMore || shown >= total) {
      return
    }
    const basePath = listing.path
    const offset = shown
    setLoadingMore(true)
    const page = await fetchPage(basePath, offset)
    setLoadingMore(false)
    if (page === null) {
      return
    }
    setListing((prev) => {
      if (prev === null || prev.path !== basePath || prev.entries.length !== offset) {
        return prev
      }
      return {
        ...prev,
        truncated: page.truncated,
        total: page.total ?? prev.total,
        entries: [...prev.entries, ...page.entries],
      }
    })
  }

  function onEntriesScroll(event: UIEvent<HTMLUListElement>) {
    const el = event.currentTarget
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 48) {
      void loadMore()
    }
  }

  // F58: incremental type-ahead over the visible rows — a short
  // keystroke buffer jumps focus to the first navigable entry that
  // starts with what has been typed.
  function onTypeAhead(event: KeyboardEvent) {
    if (event.ctrlKey || event.metaKey || event.altKey || event.key.length !== 1) {
      return
    }
    const target = event.target as HTMLElement
    if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable) {
      return
    }
    if (listing === null) {
      return
    }
    const now = Date.now()
    const stale = now - keysRef.current.at > 800
    let text = (stale ? '' : keysRef.current.text) + event.key
    let idx = -1
    while (idx < 0) {
      const prefix = text.toLowerCase()
      idx = listing.entries.findIndex(
        (entry) => entry.dir && entry.name.toLowerCase().startsWith(prefix),
      )
      if (idx >= 0 || text.length <= 1) {
        break
      }
      // The longer buffer matches nothing — restart from this keystroke.
      text = event.key
    }
    keysRef.current = { text, at: now }
    if (idx < 0) {
      return
    }
    const row = rowsRef.current.get(childPath(listing.path, listing.entries[idx].name))
    if (row !== undefined) {
      row.focus()
      row.scrollIntoView?.({ block: 'nearest' })
    }
  }

  // F56: after a failed load the listing is stale, so Up derives from
  // the path that was actually attempted — the directory the error
  // describes, never the previous listing's parent.
  const up = failed
    ? parentPath(pathInput.trim())
    : listing === null
      ? null
      : parentPath(listing.path)

  const selectedOnBoard =
    selected !== null && selected.slug !== null && configured.includes(selected.slug)

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className={styles.overlay} />
        <Dialog.Content
          className={styles.browser}
          aria-describedby={hintId}
          onKeyDown={onTypeAhead}
          onOpenAutoFocus={(event) => {
            // F63: Radix would focus the first tabbable (Close ×);
            // the path field is the entry point, text pre-selected.
            event.preventDefault()
            pathRef.current?.focus()
            pathRef.current?.select()
          }}
        >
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
              ref={pathRef}
              autoFocus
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

          {listing !== null && !failed && (
            <nav className={styles.fbCrumbs} aria-label="Breadcrumb">
              {breadcrumbPaths(listing.path).map((crumb, index, all) => (
                <Fragment key={crumb.to}>
                  {index > 0 && (
                    <span className={styles.fbCrumbSep} aria-hidden="true">
                      /
                    </span>
                  )}
                  <button
                    type="button"
                    className={styles.fbCrumb}
                    aria-current={index === all.length - 1 ? 'true' : undefined}
                    onClick={() => void load(crumb.to)}
                  >
                    {crumb.label}
                  </button>
                </Fragment>
              ))}
            </nav>
          )}

          {recents.length > 0 && (
            <div className={styles.fbRecents}>
              <span className={styles.fbRecentsLabel} id={recentsId}>
                Recent checkouts
              </span>
              <ul className={styles.fbRecentsList} aria-labelledby={recentsId}>
                {recents.map((recent) => (
                  <li key={recent.path}>
                    <button
                      type="button"
                      className={styles.fbRecent}
                      onClick={() => void load(recent.path)}
                    >
                      {recent.slug}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}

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
            <p className={styles.empty}>This folder is empty. Press Up or check the path.</p>
          ) : listing !== null ? (
            <>
              <ul className={styles.entries} aria-label="Folder entries" onScroll={onEntriesScroll}>
                {listing.entries.map((entry) => {
                  const entryPath = childPath(listing.path, entry.name)
                  const isSelected =
                    selected !== null && selected.name === entry.name && selectedPath === entryPath
                  const rowRef = (el: HTMLButtonElement | null) => {
                    if (el === null) {
                      rowsRef.current.delete(entryPath)
                    } else {
                      rowsRef.current.set(entryPath, el)
                    }
                  }
                  if (!entry.dir) {
                    return (
                      <li key={entryPath} className={`${styles.entryFile} ${styles.fbFile}`}>
                        {fileGlyph}
                        <span>{entry.name}</span>
                      </li>
                    )
                  }
                  if (entry.checkout) {
                    const onBoard = entry.slug !== null && configured.includes(entry.slug)
                    return (
                      <li key={entryPath} className={`${styles.entryItem} ${styles.fbCheckoutLi}`}>
                        <button
                          type="button"
                          ref={rowRef}
                          className={`${styles.entryBtn} ${styles.fbRow} ${styles.fbCheckout}`}
                          aria-current={isSelected ? 'true' : undefined}
                          aria-label={`${entry.name} ${entry.slug ?? 'no origin remote'}`}
                          onClick={() => pick(entry)}
                        >
                          {checkoutGlyph}
                          <span className={styles.entryName}>{entry.name}</span>
                          {onBoard && <span className={styles.fbOnBoard}>on board</span>}
                          <span
                            className={styles.entrySlug}
                            data-noslug={entry.slug === null ? 'true' : undefined}
                          >
                            {entry.slug ?? 'no origin remote'}
                          </span>
                        </button>
                        {isSelected && (
                          <button
                            type="button"
                            className={styles.fbOpen}
                            aria-label={`Open ${entry.name}`}
                            onClick={() => navigate(entry.name)}
                          >
                            Open
                          </button>
                        )}
                      </li>
                    )
                  }
                  return (
                    <li key={entryPath} className={styles.entryItem}>
                      <button
                        type="button"
                        ref={rowRef}
                        className={`${styles.entryBtn} ${styles.fbRow}`}
                        aria-label={`${entry.name} folder`}
                        onClick={() => navigate(entry.name)}
                      >
                        {folderGlyph}
                        <span className={styles.entryName}>{entry.name}</span>
                        <span className={styles.entryHint}>folder</span>
                        {chevronGlyph}
                      </button>
                    </li>
                  )
                })}
              </ul>
              {hasMore && (
                <p className={styles.fbCount} role="status">
                  {total} entries, showing {shown}
                </p>
              )}
            </>
          ) : null}

          <div className={styles.browserFoot}>
            {selected === null ? (
              <p className={styles.empty} id={hintId}>
                Select a git checkout — owner/repo is read from its origin remote.
              </p>
            ) : (
              <>
                <div className={styles.selection} id={hintId}>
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
                ) : (
                  <>
                    {selectedOnBoard && (
                      <p className={styles.fbNote}>
                        {selected.slug} is already on this board — pick a different checkout.
                      </p>
                    )}
                    {confirming ? (
                      <div className={styles.confirm}>
                        <span>
                          Add {selected.slug} from {selectedPath}?
                        </span>
                        <button
                          type="button"
                          className={styles.btn}
                          disabled={sending || selectedOnBoard}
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
                        disabled={selectedOnBoard}
                        onClick={() => setConfirming(true)}
                      >
                        Add target
                      </button>
                    )}
                  </>
                )}
              </>
            )}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

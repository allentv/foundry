import { Fragment, useEffect, useRef, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import styles from './Board.module.css'
import { FlowStrip } from './FlowStrip'
import { TaskCard } from './TaskCard'
import type { Board, Task } from '../types'

interface BoardViewProps {
  board: Board | null
  onSelect: (task: Task) => void
  // The header's manual refresh (F12) — the keyboard `r` shortcut reuses it.
  refresh?: () => void
}

// F5: empty workflow lanes collapse to 44px expandable strips. Parked and
// Done never collapse — an empty parked/done lane is still state worth
// seeing at full height.
const COLLAPSIBLE: Record<string, true> = {
  Inbox: true,
  Ready: true,
  'In progress': true,
  'In review': true,
}
const STRIP_HINT: Record<string, string> = { Inbox: 'file work with New task' }
const DEFAULT_HINT = 'nothing queued'

const SHORTCUTS: ReadonlyArray<readonly [string, string]> = [
  ['j / k', 'Move between cards'],
  ['r', 'Refresh the board'],
  ['/', 'Focus the filter box'],
  ['?', 'Show or hide this help'],
  ['Esc', 'Close this help'],
]

function repoOf(task: Task): string {
  const cut = task.id.lastIndexOf('#')
  return cut === -1 ? task.id : task.id.slice(0, cut)
}

function moveCardFocus(step: 1 | -1) {
  const cards = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-task-card]'))
  if (cards.length === 0) {
    return
  }
  const current = cards.indexOf(document.activeElement as HTMLButtonElement)
  const next =
    current === -1
      ? step === 1
        ? 0
        : cards.length - 1
      : Math.min(cards.length - 1, Math.max(0, current + step))
  cards[next]?.focus()
}

// BoardView renders the six columns in the order the server sent them and
// groups tasks under their column; tasks the server placed in an unknown
// column (version skew) land in a trailing Unclassified lane (F13) instead
// of vanishing.
export function BoardView({ board, onSelect, refresh }: BoardViewProps) {
  const [query, setQuery] = useState('')
  const [repo, setRepo] = useState<string | null>(null)
  const [keysOpen, setKeysOpen] = useState(false)
  const searchRef = useRef<HTMLInputElement>(null)

  // F10/F11: `/` focuses the filter, j/k walk the cards, r refreshes,
  // `?` toggles the cheat-sheet — never while typing in a field.
  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      const target = event.target as HTMLElement | null
      const typing =
        !!target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      if (event.metaKey || event.ctrlKey || event.altKey) {
        return
      }
      if (event.key === 'Escape') {
        if (keysOpen) {
          setKeysOpen(false)
        }
        return
      }
      if (typing) {
        return
      }
      if (event.key === '?') {
        event.preventDefault()
        setKeysOpen((open) => !open)
        return
      }
      if (keysOpen) {
        // The modal owns the keyboard until it closes.
        return
      }
      if (event.key === '/') {
        event.preventDefault()
        searchRef.current?.focus()
      } else if (event.key === 'j' || event.key === 'k') {
        moveCardFocus(event.key === 'j' ? 1 : -1)
      } else if (event.key === 'r') {
        refresh?.()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [refresh, keysOpen])

  const columns = board?.columns ?? []
  const byColumn = new Map<string, Task[]>(columns.map((name) => [name, []]))
  const unclassified: Task[] = []
  for (const task of board?.tasks ?? []) {
    const bucket = byColumn.get(task.column)
    if (bucket) {
      bucket.push(task)
    } else {
      unclassified.push(task)
    }
  }

  // F10: pills derive from the tasks' own repo prefixes; the search box
  // filters over id + title.
  const repos = [...new Set((board?.tasks ?? []).map(repoOf))]
  function matches(task: Task): boolean {
    if (repo !== null && repoOf(task) !== repo) {
      return false
    }
    const needle = query.trim().toLowerCase()
    if (needle === '') {
      return true
    }
    return task.id.toLowerCase().includes(needle) || task.title.toLowerCase().includes(needle)
  }

  return (
    <main className={styles.board} aria-label="Task board">
      <div className={styles.toolbar}>
        <input
          ref={searchRef}
          type="search"
          className={styles.search}
          aria-label="Search tasks"
          placeholder="Filter tasks — id or title"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
        <div className={styles.pills} role="group" aria-label="Filter by repo">
          {repos.map((slug) => {
            const active = repo === slug
            return (
              <button
                key={slug}
                type="button"
                className={active ? `${styles.pill} ${styles.pillActive}` : styles.pill}
                aria-pressed={active}
                onClick={() => setRepo(active ? null : slug)}
              >
                {slug}
                {active && (
                  <svg
                    className={styles.pillX}
                    width="10"
                    height="10"
                    viewBox="0 0 24 24"
                    fill="currentColor"
                    aria-hidden="true"
                    focusable="false"
                  >
                    <path d="M18.3 5.71 12 12.01l-6.3-6.3-1.41 1.41 6.3 6.3-6.3 6.29 1.41 1.42 6.3-6.3 6.3 6.3 1.41-1.42-6.3-6.29 6.3-6.3z" />
                  </svg>
                )}
              </button>
            )
          })}
        </div>
      </div>
      {board !== null && <FlowStrip tasks={board.tasks.filter(matches)} />}
      <div className={styles.lanes}>
        {columns.map((name) => (
          <Fragment key={name}>
            <Column
              name={name}
              tasks={(byColumn.get(name) ?? []).filter(matches)}
              onSelect={onSelect}
            />
            {/* F9: Parked is a state, not step one — a 12px gap and a
                vertical divider separate it from the workflow lanes. */}
            {name === 'Parked' && <div className={styles.divider} aria-hidden="true" />}
          </Fragment>
        ))}
        {unclassified.length > 0 && (
          <Column name="Unclassified" tasks={unclassified.filter(matches)} onSelect={onSelect} />
        )}
      </div>
      <Dialog.Root open={keysOpen} onOpenChange={setKeysOpen}>
        <Dialog.Portal>
          <Dialog.Overlay className={styles.keysOverlay} />
          <Dialog.Content className={styles.keysDialog} aria-describedby={undefined}>
            <Dialog.Title className={styles.keysTitle}>Keyboard shortcuts</Dialog.Title>
            <ul className={styles.keysList}>
              {SHORTCUTS.map(([keys, what]) => (
                <li className={styles.keysRow} key={keys}>
                  <kbd className={styles.keysKey}>{keys}</kbd>
                  <span className={styles.keysWhat}>{what}</span>
                </li>
              ))}
            </ul>
            <Dialog.Close className={styles.keysClose}>Close</Dialog.Close>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </main>
  )
}

interface ColumnProps {
  name: string
  tasks: Task[]
  onSelect: (task: Task) => void
}

function Column({ name, tasks, onSelect }: ColumnProps) {
  const [open, setOpen] = useState(false)
  const empty = tasks.length === 0
  const collapsible = empty && COLLAPSIBLE[name] === true
  const collapsed = collapsible && !open
  const hint = STRIP_HINT[name] ?? DEFAULT_HINT

  return (
    <section
      className={collapsed ? `${styles.column} ${styles.columnCollapsed}` : styles.column}
      data-column={name}
      aria-label={collapsible ? name : undefined}
    >
      {collapsible ? (
        <button
          type="button"
          className={styles.strip}
          aria-expanded={open}
          onClick={() => setOpen((was) => !was)}
        >
          <span className={styles.stripName}>{name}</span>
          {' · '}
          <span className={styles.stripCount}>{tasks.length}</span>
          {' — '}
          <span className={styles.stripHint}>{hint}</span>
        </button>
      ) : (
        <div className={styles.columnHead}>
          <h2 className={styles.columnName}>
            {name}
            {name === 'Parked' && (
              <>
                {' '}
                <span className={styles.headSuffix}>(needs you)</span>
              </>
            )}
          </h2>
          <span className={styles.columnCount}>{tasks.length}</span>
        </div>
      )}
      {(!collapsible || open) && (
        <div className={styles.columnList}>
          {tasks.length === 0 ? (
            <p className={styles.empty}>No tasks</p>
          ) : (
            tasks.map((task) => <TaskCard key={task.id} task={task} onSelect={onSelect} />)
          )}
        </div>
      )}
    </section>
  )
}

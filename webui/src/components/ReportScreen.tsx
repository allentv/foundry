import { useCallback, useEffect, useRef, useState } from 'react'
import { useAction } from '../action'
import { keep, recall } from '../persist'
import styles from './Screen.module.css'
import { Toast } from './Toast'
import type { Board } from '../types'

// Report renders the synchronous `report` verb as a stamped, per-target
// snapshot: auto-run on mount and target change (F103/F106), cached in
// the page-session store so a return visit paints instantly (F100 keys
// the cache per target — a target switch can never show the old
// target's report), and posted with an AbortController so Cancel, a
// target switch, or unmount aborts the request instead of locking the
// button (F102). The refusal/failure copy stays the shared
// plain-language contract; structured rows are primary with the raw
// dump one disclosure away (F105), falling back to raw-only whenever
// the output does not parse.

interface CachedReport {
  output: string
  at: number
}

type ReportCache = Record<string, CachedReport>

interface ReportRow {
  label: string
  badge?: string
  detail?: boolean
}

interface ReportSection {
  title: string
  rows: ReportRow[]
}

const CACHE_KEY = 'report:cache'
const STALE_AFTER = 60_000

// parseReport splits the CLI report (`## Issues` / `## PRs` /
// `## Worktrees`: `label: N open` counts, `#N [draft] title` detail
// lines, `path  hash` worktree rows) into labeled sections. Anything it
// cannot shape becomes a plain row, and output with no recognizable
// section yields null so the caller renders the raw dump alone — a
// broken parse must never produce a broken layout (F105).
export function parseReport(output: string): ReportSection[] | null {
  const sections: ReportSection[] = []
  let current: ReportSection | null = null
  for (const rawLine of output.split('\n')) {
    // The CLI's stdout arrives inside the runner's transcript: every
    // line carries tree decoration (`│   ## Issues`). Strip only the
    // left decoration so headings and rows match wherever they sit —
    // report content (`#`, labels, paths) never starts with those.
    const line = rawLine.replace(/^[\s│|├└┌─]+/, '')
    const heading = /^##\s+(.+)$/.exec(line)
    if (heading !== null) {
      current = { title: heading[1].trim(), rows: [] }
      sections.push(current)
      continue
    }
    if (current === null || line.trim() === '') {
      continue
    }
    const text = line.trim()
    const pr = /^#(\d+)\s+(.*)$/.exec(text)
    if (pr !== null) {
      const draft = pr[2].startsWith('[draft] ')
      current.rows.push({
        label: draft ? `#${pr[1]} ${pr[2].slice('[draft] '.length)}` : `#${pr[1]} ${pr[2]}`,
        badge: draft ? 'draft' : undefined,
        detail: true,
      })
      continue
    }
    const count = /^(.*):\s*(\S+)\s+open$/.exec(text)
    if (count !== null) {
      current.rows.push({ label: count[1], badge: `${count[2]} open` })
      continue
    }
    let parts = text.split(/\s{2,}/)
    if (parts.length < 2 && line.includes('\t')) {
      parts = text.split(/\t+/)
    }
    if (parts.length >= 2) {
      current.rows.push({ label: parts[0], badge: parts[parts.length - 1] })
      continue
    }
    current.rows.push({ label: text })
  }
  const shaped = sections.filter((section) => section.rows.length > 0)
  return shaped.length > 0 ? shaped : null
}

const pad = (n: number) => String(n).padStart(2, '0')

function clock(at: number, withSeconds = true): string {
  const date = new Date(at)
  const base = `${pad(date.getHours())}:${pad(date.getMinutes())}`
  return withSeconds ? `${base}:${pad(date.getSeconds())}` : base
}

function ageOf(ms: number): string {
  const seconds = Math.max(0, Math.round(ms / 1000))
  if (seconds < 60) return `${seconds}s ago`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes}m ago`
  return `${Math.floor(minutes / 60)}h ago`
}

export function ReportScreen({ board }: { board: Board | null }) {
  const targets = board?.targets ?? []
  const [chosen, setChosen] = useState('')
  const target = targets.includes(chosen) ? chosen : (targets[0] ?? '')
  const [reports, setReports] = useState<ReportCache>(() => recall<ReportCache>(CACHE_KEY) ?? {})
  const [failedFor, setFailedFor] = useState<string | null>(null)
  const [sending, setSending] = useState(false)
  const [status, setStatus] = useState('')
  const [now, setNow] = useState(() => Date.now())
  const abortRef = useRef<AbortController | null>(null)
  const { toast, setToast } = useAction()

  const entry = target !== '' ? reports[target] : undefined

  useEffect(() => {
    keep(CACHE_KEY, reports)
  }, [reports])

  // The freshness line ticks once a second while a report is on screen
  // so "38s ago" and the >60s stale flag stay honest (F104).
  useEffect(() => {
    if (entry === undefined) return
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [entry?.at])

  const run = useCallback(
    async (slug: string) => {
      if (slug === '') return
      abortRef.current?.abort()
      const controller = new AbortController()
      abortRef.current = controller
      setSending(true)
      setToast(null)
      setFailedFor(null)
      setStatus(`Running report for ${slug}`)
      try {
        const response = await fetch('/api/board/actions/report', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ target: slug }),
          signal: controller.signal,
        })
        if (controller.signal.aborted) return
        if (!response.ok) {
          const refusal = (await response.json().catch(() => null)) as { error?: string } | null
          if (controller.signal.aborted) return
          setToast({
            kind: 'error',
            text: refusal?.error ?? `Factory refused (${response.status})`,
          })
          setFailedFor(slug)
          setStatus('')
          return
        }
        const data = (await response.json()) as { output?: unknown }
        if (controller.signal.aborted) return
        const output = data.output
        if (typeof output !== 'string') {
          setToast({
            kind: 'error',
            text: 'The board sent an unexpected response — try again.',
          })
          setFailedFor(slug)
          setStatus('')
          return
        }
        const at = Date.now()
        setReports((prev) => ({ ...prev, [slug]: { output, at } }))
        setNow(at)
        setFailedFor(null)
        setStatus(`Report ready for ${slug}`)
      } catch {
        if (controller.signal.aborted) return
        // Shared plain-language network failure (F110).
        setToast({
          kind: 'error',
          text: "Couldn't reach the local board — is the dashboard running?",
        })
        setFailedFor(slug)
        setStatus('')
      } finally {
        if (abortRef.current === controller) {
          abortRef.current = null
          setSending(false)
        }
      }
    },
    [setToast],
  )

  function cancel() {
    const controller = abortRef.current
    abortRef.current = null
    controller?.abort()
    setSending(false)
    setStatus('')
  }

  // Auto-run on mount and on every target change (F103/F106); the
  // cleanup aborts the in-flight request so a switch or unmount never
  // lands the old target's response (F100/F102).
  useEffect(() => {
    if (target === '') return
    void run(target)
    return () => {
      const controller = abortRef.current
      abortRef.current = null
      controller?.abort()
      setSending(false)
      setStatus('')
    }
  }, [target, run])

  const parsed = entry === undefined ? null : parseReport(entry.output)
  const ageMs = entry === undefined ? 0 : Math.max(0, now - entry.at)
  const failed = entry !== undefined && failedFor === target
  const stale = entry !== undefined && (failed || ageMs > STALE_AFTER)
  const reasonId = 'report-reason'
  const hintId = 'report-hint'

  return (
    <section className={styles.screen} aria-label="Report">
      <h2 className={styles.title}>Report</h2>
      <p className={styles.lede}>
        The in-flight queue, review backlog, and worktrees for one configured target.
      </p>
      <Toast toast={toast} />
      <div className={styles.card}>
        <div className={styles.row}>
          <label className={styles.label} htmlFor="report-target">
            Target
          </label>
          <select
            id="report-target"
            className={styles.select}
            value={target}
            title="Report: a read-only snapshot for one target. Run: start tasks. Review: handle draft pull requests."
            aria-describedby={targets.length > 0 ? hintId : undefined}
            onChange={(event) => setChosen(event.target.value)}
          >
            {targets.map((slug) => (
              <option key={slug} value={slug}>
                {slug}
              </option>
            ))}
          </select>
          <button
            type="button"
            className={`${styles.btn} ${styles.btnPrimary}`}
            disabled={target === ''}
            aria-describedby={targets.length === 0 ? reasonId : undefined}
            onClick={() => (sending ? cancel() : void run(target))}
          >
            {sending ? 'Cancel' : entry === undefined ? 'Run report' : 'Re-run'}
          </button>
          {sending && <span className={styles.repRunning}>Running…</span>}
          <p role="status" className={styles.visuallyHidden}>
            {status}
          </p>
        </div>
        {targets.length > 0 ? (
          <p className={styles.repHint} id={hintId}>
            Report is a read-only snapshot — Run starts tasks, Review handles draft pull requests.
          </p>
        ) : (
          <p className={styles.repReason} id={reasonId}>
            {board === null ? 'Loading targets…' : 'No targets configured — add one under New task'}
          </p>
        )}
        <div className={styles.repRegion} id="report-output" aria-busy={sending}>
          {entry === undefined ? (
            targets.length > 0 ? (
              <p className={styles.empty}>
                {sending
                  ? 'Running the report…'
                  : 'No report yet — run one to see the current state.'}
              </p>
            ) : null
          ) : (
            <>
              <div className={styles.repHead}>
                <p className={styles.repStamp}>
                  Report for {target} · run at {clock(entry.at)}
                </p>
                <p className={styles.repAge} data-stale={stale ? '' : undefined}>
                  generated {clock(entry.at)} · {ageOf(ageMs)}
                  {stale && <span className={styles.repStale}>stale</span>}
                  {stale && !sending && (
                    <button
                      type="button"
                      className={`${styles.btn} ${styles.repRerun}`}
                      onClick={() => void run(target)}
                    >
                      Re-run
                    </button>
                  )}
                </p>
                {failed && (
                  <p className={styles.repFailed}>
                    Showing previous report from {clock(entry.at, false)} — re-run failed
                  </p>
                )}
              </div>
              {parsed === null ? (
                <pre className={styles.output}>{entry.output}</pre>
              ) : (
                <>
                  <div className={styles.repBody}>
                    {parsed.map((section) => (
                      <section className={styles.repSection} key={section.title}>
                        <h3 className={styles.repSectionTitle}>{section.title}</h3>
                        {section.rows.length > 0 && (
                          <ul className={styles.repRows}>
                            {section.rows.map((row, index) => (
                              <li
                                className={styles.repRow}
                                data-detail={row.detail ? '' : undefined}
                                key={`${index}-${row.label}`}
                              >
                                <span className={styles.repRowLabel}>{row.label}</span>
                                {row.badge !== undefined && (
                                  <span
                                    className={styles.repBadge}
                                    data-unknown={row.badge === '? open' ? '' : undefined}
                                  >
                                    {row.badge}
                                  </span>
                                )}
                              </li>
                            ))}
                          </ul>
                        )}
                      </section>
                    ))}
                  </div>
                  <details className={styles.repRaw}>
                    <summary>Raw output</summary>
                    <pre className={styles.output}>{entry.output}</pre>
                  </details>
                </>
              )}
            </>
          )}
        </div>
      </div>
    </section>
  )
}

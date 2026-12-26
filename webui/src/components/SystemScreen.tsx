import { useEffect, useRef, useState } from 'react'
import { useAction } from '../action'
import { useConfirmFocus, useEscConfirm } from '../confirm'
import { keep, recall } from '../persist'
import styles from './Screen.module.css'
import { Toast } from './Toast'

interface CheckRow {
  status: 'ok' | 'fail' | 'note'
  text: string
  fix?: string
}

// DoctorView is one stamped result set (F113): the parsed rows plus the
// original output, so an unparseable run still renders as raw text
// (F112's UI edge) and every set carries the time it was produced.
interface DoctorView {
  source: string
  rows: CheckRow[]
  paths: string[]
  rest: string
  stamp: number
  stale: boolean
}

const PERSIST_KEY = 'system.results'

// Upgrade phases (F115): the 202 lands in `checking`, then a version
// poll decides the terminal copy — changed version is the success, an
// expired window says so honestly, and a failed poll reports that the
// status itself is unavailable (never inventing an outcome).
type UpgradePhase =
  | { kind: 'idle' }
  | { kind: 'checking' }
  | { kind: 'done'; version: string }
  | { kind: 'same'; version: string; log: string; command: string }
  | { kind: 'unknown'; log: string; command: string }

// Version poll cadence after the upgrade 202: ten tries at 3 s ≈ 30 s
// for a `git pull --ff-only` to land.
const VERSION_POLL_MS = 3000
const VERSION_TRIES = 10

// parseDoctor splits the doctor output into check rows (ok/FAIL/note with
// each FAIL's fix line attached to its row), collects the location lines
// for the collapsed Paths details, drops the trailing summary (the
// verdict banner supersedes it), and keeps everything else as raw text.
function parseDoctor(output: string, stamp: number): DoctorView {
  const rows: CheckRow[] = []
  const paths: string[] = []
  const rest: string[] = []
  for (const line of output.split('\n')) {
    const head = /^(ok|FAIL|note)\s*:\s*(.*)$/.exec(line)
    if (head !== null) {
      const status = head[1].toLowerCase() as CheckRow['status']
      rows.push({ status, text: head[2] })
      continue
    }
    const fix = /^\s+fix:\s*(.*)$/.exec(line)
    if (fix !== null) {
      const last = rows.at(-1)
      if (last?.status === 'fail') {
        last.fix = fix[1]
      }
      continue
    }
    if (/^(checkout|config|state)\s*:/.test(line)) {
      paths.push(line)
      continue
    }
    if (/^doctor:\s/.test(line)) {
      continue
    }
    rest.push(line)
  }
  return {
    source: output,
    rows,
    paths,
    rest: rest.join('\n').replace(/^\n+|\n+$/g, ''),
    stamp,
    stale: false,
  }
}

// parseVersion pulls the version token from the version verb's output
// ("foundry v0.2.0"); anything else is not a version.
function parseVersion(output: string): string | null {
  const match = /^foundry\s+(\S+)/.exec(output.trim())
  return match !== null ? match[1] : null
}

// humanize reframes one raw doctor line as a human check label with the
// raw identifier (tool names, FOUNDRY_CHARTER, paths) demoted to the
// muted secondary line (F122). Unrecognized lines pass through as-is.
function humanize(text: string): { label: string; detail?: string } {
  // No tool name is hardcoded here: the label stays human and engine
  // names (including the ones CI bans from the bundle) only enter as
  // runtime data on the muted secondary line.
  const path = /^(\w+) on PATH(?: \((.*)\))?$/.exec(text)
  if (path !== null) {
    const name = path[1]
    return {
      label: 'Available on PATH',
      detail: path[2] !== undefined ? `${name} · ${path[2]}` : name,
    }
  }
  if (text === 'gh authenticated') {
    return { label: 'GitHub CLI signed in', detail: 'gh' }
  }
  const exists = /^exists: (.+)$/.exec(text)
  if (exists !== null) {
    return { label: 'Required file present', detail: exists[1] }
  }
  const charter = /^FOUNDRY_CHARTER=(\S+) readable$/.exec(text)
  if (charter !== null) {
    return { label: 'Charter override readable', detail: `FOUNDRY_CHARTER=${charter[1]}` }
  }
  if (text.startsWith('FOUNDRY_CHARTER unset')) {
    return {
      label: 'Charter gate inert outside workflows — no override set',
      detail: 'FOUNDRY_CHARTER',
    }
  }
  if (text.startsWith('charter has ')) {
    return { label: 'Charter declares its protected paths', detail: 'policy/CHARTER.md' }
  }
  if (text.startsWith('register has ')) {
    return { label: 'Trust register lists assumptions', detail: 'policy/TRUST.md' }
  }
  return { label: text }
}

// groupOf buckets every doctor row into the three nouns the lede names
// (F118/F120); anything unrecognized lands with the workflow configs so
// no check is ever dropped (F13's lesson).
function groupOf(text: string): 'tools' | 'policy' | 'workflows' {
  if (/\bon PATH\b/.test(text) || /authenticated/.test(text) || /exists: bin\//.test(text)) {
    return 'tools'
  }
  if (/policy\/|gates\.conf|charter|register|FOUNDRY_CHARTER/i.test(text)) {
    return 'policy'
  }
  return 'workflows'
}

const GROUPS: { id: 'tools' | 'policy' | 'workflows'; label: string }[] = [
  { id: 'tools', label: 'PATH tools' },
  { id: 'policy', label: 'Policy files' },
  { id: 'workflows', label: 'Workflow configs' },
]

function fmtClock(ms: number): string {
  return new Date(ms).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
}

// System renders `doctor` synchronously as check rows with recovery
// steps, auto-runs on mount (F116), and keeps `upgrade` — the mutating
// verb — behind an inline confirm exactly like the drawer's action rows.
export function SystemScreen() {
  const [view, setView] = useState<DoctorView | null>(() => recall<DoctorView>(PERSIST_KEY) ?? null)
  const [checking, setChecking] = useState(false)
  const [targets, setTargets] = useState<number | null>(null)
  const [version, setVersion] = useState<string | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [upgrading, setUpgrading] = useState(false)
  const [phase, setPhase] = useState<UpgradePhase>({ kind: 'idle' })
  const [copied, setCopied] = useState<number | null>(null)
  const { toast, act } = useAction()
  const confirmRef = useConfirmFocus<HTMLButtonElement>(confirming)
  useEscConfirm(confirming, () => setConfirming(false))

  const busyRef = useRef(false)
  const pollTimer = useRef<number | null>(null)
  const alive = useRef(true)

  async function runChecks() {
    if (busyRef.current) {
      return
    }
    busyRef.current = true
    setChecking(true)
    try {
      const outcome = await act('doctor', {})
      if (outcome?.kind === 'output') {
        const next = parseDoctor(outcome.output, Date.now())
        setView(next)
        keep(PERSIST_KEY, next)
      } else {
        // A failed re-run must not leave a plausible all-clear on
        // screen: stamp the rows we have as stale (F113).
        setView((prev) => {
          if (prev === null) {
            return null
          }
          const next = { ...prev, stale: true }
          keep(PERSIST_KEY, next)
          return next
        })
      }
    } finally {
      busyRef.current = false
      setChecking(false)
    }
  }

  async function loadVersion() {
    const outcome = await act('version', {})
    if (outcome?.kind === 'output') {
      const parsed = parseVersion(outcome.output)
      if (parsed !== null) {
        setVersion(parsed)
      }
    }
  }

  function startPoll(before: string | null, log: string, command: string) {
    if (pollTimer.current !== null) {
      window.clearTimeout(pollTimer.current)
    }
    let tries = 0
    const tick = async () => {
      const outcome = await act('version', {})
      if (!alive.current) {
        return
      }
      const got = outcome?.kind === 'output' ? parseVersion(outcome.output) : null
      if (got === null) {
        setPhase({ kind: 'unknown', log, command })
        return
      }
      if (before !== null && got !== before) {
        setVersion(got)
        setPhase({ kind: 'done', version: got })
        return
      }
      tries += 1
      if (tries >= VERSION_TRIES) {
        setPhase({ kind: 'same', version: got, log, command })
        return
      }
      pollTimer.current = window.setTimeout(() => void tick(), VERSION_POLL_MS)
    }
    pollTimer.current = window.setTimeout(() => void tick(), VERSION_POLL_MS)
  }

  async function upgrade() {
    setUpgrading(true)
    const before = version
    try {
      const outcome = await act('upgrade', {})
      setConfirming(false)
      if (outcome?.kind !== 'started') {
        return // refusal or network failure — the toast explains it
      }
      setPhase({ kind: 'checking' })
      startPoll(before, outcome.started.log, outcome.started.command)
    } finally {
      setUpgrading(false)
    }
  }

  async function copyFix(index: number, text: string) {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(index)
      window.setTimeout(() => {
        setCopied((cur) => (cur === index ? null : cur))
      }, 2000)
    } catch {
      // Clipboard permission denied — the command stays selectable.
    }
  }

  // F116: read-only verbs auto-run on mount — a first visit never dead-ends.
  useEffect(() => {
    void runChecks()
    void loadVersion()
  }, [])

  // F123: the payload's target count (approved: one board read on mount).
  useEffect(() => {
    let live = true
    void (async () => {
      try {
        const response = await fetch('/api/board')
        if (!response.ok) {
          return
        }
        const data = (await response.json()) as { targets?: unknown }
        if (live && Array.isArray(data.targets)) {
          setTargets(data.targets.length)
        }
      } catch {
        // No board read — the strip simply omits the count.
      }
    })()
    return () => {
      live = false
    }
  }, [])

  // F126: `R` re-runs the checks while this screen is mounted (it is the
  // active screen whenever it renders); ignored with modifiers held or
  // while a run is already in flight.
  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key !== 'r' && event.key !== 'R') {
        return
      }
      if (event.metaKey || event.ctrlKey || event.altKey) {
        return
      }
      const target = event.target as HTMLElement | null
      if (
        target !== null &&
        (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
      ) {
        return
      }
      void runChecks()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])

  // Stop the version poll and any queued state writes on unmount (F115).
  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
      if (pollTimer.current !== null) {
        window.clearTimeout(pollTimer.current)
      }
    }
  }, [])

  const counts = { fail: 0, ok: 0, note: 0 }
  if (view !== null) {
    for (const row of view.rows) {
      counts[row.status] += 1
    }
  }

  return (
    <section className={styles.screen} aria-label="System">
      <h2 className={styles.title}>System</h2>
      <p className={styles.lede}>
        Check PATH tools, policy files, and workflow configs; upgrade foundry to the latest release.
      </p>
      <div className={styles.sysStrip}>
        {version !== null && <span className={styles.sysStripItem}>foundry {version}</span>}
        {targets !== null && (
          <span className={styles.sysStripItem}>
            {targets} {targets === 1 ? 'target' : 'targets'}
          </span>
        )}
        <span className={styles.sysStripItem}>
          {view === null ? 'no checks yet' : `last checks ${fmtClock(view.stamp)}`}
        </span>
      </div>
      <Toast toast={toast} />
      <div className={styles.card}>
        <div className={styles.row}>
          <button
            type="button"
            className={`${styles.btn} ${styles.btnPrimary} ${styles.sysTouch}`}
            disabled={checking}
            onClick={() => void runChecks()}
          >
            {checking ? 'Running…' : 'Re-run'}
          </button>
          <span className={styles.sysKbdHint}>
            or press <kbd className={styles.sysKbd}>R</kbd>
          </span>
          <div className={styles.sysUpgrade}>
            {confirming ? (
              <div className={styles.confirm}>
                <span>Upgrade foundry to the latest version?</span>
                <button
                  type="button"
                  ref={confirmRef}
                  className={`${styles.btn} ${styles.btnPrimary} ${styles.sysTouch}`}
                  disabled={upgrading}
                  onClick={() => void upgrade()}
                >
                  Confirm
                </button>
                <button
                  type="button"
                  className={`${styles.btn} ${styles.sysTouch}`}
                  disabled={upgrading}
                  onClick={() => setConfirming(false)}
                >
                  Cancel
                </button>
              </div>
            ) : (
              <>
                <div className={styles.sysUpgradeRow}>
                  <button
                    type="button"
                    className={`${styles.btn} ${styles.sysTouch}`}
                    disabled={upgrading || phase.kind === 'checking'}
                    onClick={() => setConfirming(true)}
                  >
                    Upgrade foundry
                  </button>
                  {version !== null && <span className={styles.sysVersion}>foundry {version}</span>}
                </div>
                <p className={styles.sysEffect}>
                  updates the local foundry checkout to the latest release
                </p>
              </>
            )}
          </div>
        </div>

        {phase.kind === 'checking' && (
          <p className={styles.sysPhase} role="status">
            Upgrade started — checking…
          </p>
        )}
        {phase.kind === 'done' && (
          <p className={`${styles.sysPhase} ${styles.sysPhaseOk}`} role="status">
            Upgrade finished — {phase.version}
          </p>
        )}
        {phase.kind === 'same' && (
          <div className={styles.sysPhase} role="status">
            <span>
              Upgrade finished — still {phase.version} (already up to date, or the update did not
              land —{' '}
            </span>
            <details className={styles.sysPhaseLog}>
              <summary>see run log</summary>
              <pre className={styles.output}>
                {phase.command}
                {'\n'}
                {phase.log}
              </pre>
            </details>
            <span>)</span>
          </div>
        )}
        {phase.kind === 'unknown' && (
          <div className={`${styles.sysPhase} ${styles.sysPhaseWarn}`} role="status">
            <span>Upgrade status unavailable — </span>
            <details className={styles.sysPhaseLog}>
              <summary>see run log</summary>
              <pre className={styles.output}>
                {phase.command}
                {'\n'}
                {phase.log}
              </pre>
            </details>
          </div>
        )}

        <div className={styles.sysResults} aria-live="polite">
          {view === null ? (
            <p className={styles.empty}>
              {checking ? 'Running checks…' : 'Checks have not run yet.'}
            </p>
          ) : view.rows.length === 0 ? (
            // F112's UI edge: output that parses into no rows still renders.
            <div className={styles.sysGroup}>
              <h3 className={styles.sysGroupTitle}>Raw output</h3>
              <pre className={styles.output}>{view.source}</pre>
            </div>
          ) : (
            <>
              {view.stale && (
                <p className={styles.sysStale}>
                  results from {fmtClock(view.stamp)} — could not refresh
                </p>
              )}
              <div className={styles.sysVerdict} data-failed={counts.fail > 0}>
                <span className={counts.fail > 0 ? styles.sysVerdictFail : styles.sysVerdictMuted}>
                  {counts.fail} failed
                </span>
                <span className={styles.sysVerdictMuted}>·</span>
                <span className={counts.ok > 0 ? styles.sysVerdictOk : styles.sysVerdictMuted}>
                  {counts.ok} ok
                </span>
                <span className={styles.sysVerdictMuted}>·</span>
                <span className={counts.note > 0 ? styles.sysVerdictNote : styles.sysVerdictMuted}>
                  {counts.note} note
                </span>
              </div>
              <details className={styles.sysHelp}>
                <summary>What the badges mean</summary>
                <div className={styles.sysLegendRow}>
                  <span className={styles.sysLegendBadge} data-status="ok">
                    ok
                  </span>
                  <span>check passed</span>
                </div>
                <div className={styles.sysLegendRow}>
                  <span className={styles.sysLegendBadge} data-status="fail">
                    FAIL
                  </span>
                  <span>check failed — its recovery step is listed under the row</span>
                </div>
                <div className={styles.sysLegendRow}>
                  <span className={styles.sysLegendBadge} data-status="note">
                    note
                  </span>
                  <span>advisory — nothing failed, but the setup is partial</span>
                </div>
                <p className={styles.sysHelpNote}>
                  A <strong>note</strong> row explains itself inline (for example, a missing charter
                  override leaves that gate inactive) — it never fails the run.
                </p>
                <p>
                  <a
                    className={styles.rowLink}
                    href="https://github.com/allentv/foundry#readme"
                    target="_blank"
                    rel="noreferrer"
                  >
                    What doctor checks (README)
                  </a>
                </p>
              </details>
              {GROUPS.map((group) => {
                const rows = view.rows
                  .map((row, index) => ({ row, index }))
                  .filter(({ row }) => groupOf(row.text) === group.id)
                if (rows.length === 0) {
                  return null
                }
                return (
                  <section key={group.id} className={styles.sysGroup}>
                    <h3 className={styles.sysGroupTitle}>{group.label}</h3>
                    <ul className={styles.checks}>
                      {rows.map(({ row, index }) => {
                        const human = humanize(row.text)
                        return (
                          <li key={index} className={styles.check} data-status={row.status}>
                            <span className={styles.checkBadge}>{row.status}</span>
                            <span className={styles.sysCheckBody}>
                              <span>{human.label}</span>
                              {human.detail !== undefined && (
                                <span className={styles.sysCheckRaw}>{human.detail}</span>
                              )}
                            </span>
                            {row.fix !== undefined && (
                              <span className={`${styles.fix} ${styles.sysFix}`}>
                                <span className={styles.sysFixText}>
                                  <span className={styles.sysFixLabel}>Recovery step</span>
                                  <span>{row.fix}</span>
                                </span>
                                <button
                                  type="button"
                                  className={styles.sysCopy}
                                  aria-label={`Copy fix for ${human.detail ?? human.label}`}
                                  onClick={() => void copyFix(index, row.fix ?? '')}
                                >
                                  <svg
                                    width="14"
                                    height="14"
                                    viewBox="0 0 16 16"
                                    fill="none"
                                    stroke="currentColor"
                                    strokeWidth="1.5"
                                    aria-hidden="true"
                                  >
                                    <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
                                    <path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" />
                                  </svg>
                                  {copied === index && (
                                    <span className={styles.sysCopied}>Copied</span>
                                  )}
                                </button>
                              </span>
                            )}
                          </li>
                        )
                      })}
                    </ul>
                  </section>
                )
              })}
              {view.paths.length > 0 && (
                <details className={styles.sysPaths}>
                  <summary>Paths</summary>
                  <pre className={styles.output}>{view.paths.join('\n')}</pre>
                </details>
              )}
              {view.rest !== '' && (
                <details className={styles.sysPaths}>
                  <summary>Raw output</summary>
                  <pre className={styles.output}>{view.rest}</pre>
                </details>
              )}
            </>
          )}
        </div>
      </div>
    </section>
  )
}

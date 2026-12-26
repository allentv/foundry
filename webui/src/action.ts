import { useState } from 'react'
import type { ActionRefusal, ActionStarted, FSListing } from './types'

// The shared half of the confirm-refusal-poll contract every screen obeys:
// the screen owns the inline confirm step, this module owns the POST, the
// synchronous-refusal toast (reason, backlog, review link), and the start
// toast. Sync verbs (report, doctor, dry-run) hand their output straight
// back to the screen — no poll step, no push channel.

export interface ToastState {
  kind: 'ok' | 'error'
  text: string
  backlog?: number
  reviewUrl?: string
  // The 202 payload's raw command and log location, rendered only inside
  // the toast's Run-log disclosure — never as the message (F22/F44/F73).
  details?: { command: string; log: string }
}

export type ActionOutcome =
  | { kind: 'started'; started: ActionStarted }
  | { kind: 'output'; output: string }
  | { kind: 'refusal'; status: number; refusal: ActionRefusal | null }

// postAction posts one allowlisted verb. A non-2xx answer is the wire
// refusal body (returned, never thrown); a 2xx carries either the
// detached start or — for the synchronous verbs — the output to render.
export async function postAction(
  verb: string,
  body: Record<string, unknown>,
): Promise<ActionOutcome> {
  const response = await fetch(`/api/board/actions/${verb}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!response.ok) {
    const refusal = (await response.json().catch(() => null)) as ActionRefusal | null
    return { kind: 'refusal', status: response.status, refusal }
  }
  const data = (await response.json()) as ActionStarted
  return typeof data.output === 'string'
    ? { kind: 'output', output: data.output }
    : { kind: 'started', started: data }
}

// fetchListing reads the board's directory listing for the onboarding
// picker — a GET, so it sits outside the confirm-refusal contract (it
// mutates nothing). Any failure yields null; the browser renders its
// own inline error with the recovery hint.
export async function fetchListing(path?: string): Promise<FSListing | null> {
  try {
    const query = path === undefined ? '' : `?path=${encodeURIComponent(path)}`
    const response = await fetch(`/api/board/fs${query}`)
    if (!response.ok) {
      return null
    }
    return (await response.json()) as FSListing
  } catch {
    return null
  }
}

// startedText is the plain-language start toast: one product verb, the
// target when the body carries one. Callers pass `done` when the
// destination belongs in the message ("… — watch it on the board");
// the command and log ride along as ToastState.details for the
// disclosure (decisions 2026-12-26: engine-invisible toasts).
const START_LABEL: Record<string, string> = {
  requeue: 'Requeue',
  retriage: 'Re-triage',
  implement: 'Implement',
  triage: 'Triage',
  issue: 'Task created',
  review: 'Review',
  upgrade: 'Upgrade',
}

export function startedText(verb: string, body: Record<string, unknown>): string {
  const what = START_LABEL[verb] ?? verb
  const target = typeof body.target === 'string' ? ` for ${body.target}` : ''
  return `${what}${what.endsWith('created') ? '' : ' started'}${target}`
}

export function useAction() {
  const [sending, setSending] = useState(false)
  const [toast, setToast] = useState<ToastState | null>(null)

  async function act(
    verb: string,
    body: Record<string, unknown>,
    done?: string,
  ): Promise<ActionOutcome | null> {
    setSending(true)
    setToast(null)
    try {
      const outcome = await postAction(verb, body)
      if (outcome.kind === 'refusal') {
        setToast({
          kind: 'error',
          // Pinned plain language for the body-less fallback (F26).
          text: outcome.refusal?.error ?? `Factory refused (${outcome.status})`,
          backlog: outcome.refusal?.backlog,
          reviewUrl: outcome.refusal?.reviewUrl,
        })
      } else if (outcome.kind === 'started') {
        setToast({
          kind: 'ok',
          text: done ?? startedText(verb, body),
          details: { command: outcome.started.command, log: outcome.started.log },
        })
      }
      return outcome
    } catch {
      setToast({
        kind: 'error',
        text: "Couldn't reach the local board — is the dashboard running?",
      })
      return null
    } finally {
      setSending(false)
    }
  }

  return { sending, toast, setToast, act }
}

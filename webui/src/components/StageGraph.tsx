import { useId } from 'react'
import screenStyles from './Screen.module.css'
import styles from './StageGraph.module.css'
import { FLOW_STAGES, UNCLASSIFIED, isFlowStage } from '../flow'
import type { Child, Task } from '../types'

// Fixed layout table (design D2): six nodes, hand-placed, no layout
// library. Coordinates are a viewBox in CSS px; the SVG scales.
const NODE_W = 140
const NODE_H = 76
const ROW_Y = 36
const ROW_BOTTOM = ROW_Y + NODE_H
const ROW_MID = ROW_Y + NODE_H / 2
const NODE_X: Record<string, number> = {
  Inbox: 16,
  Ready: 176,
  'In progress': 336,
  'In review': 496,
  Done: 656,
}
const PARKED = { x: 330, y: 190, w: 200, h: 64 }
const UNKNOWN = { x: 600, y: 190, w: 210, h: 64 }
// Where each stage's dashed park edge lands on the Parked top edge.
const PARK_LAND: Record<string, number> = {
  Inbox: 370,
  Ready: 400,
  'In progress': 430,
  'In review': 460,
  Done: 490,
}
const TOKEN_R = 9
const TOKEN_ROW = [ROW_Y + 44, ROW_Y + 64]
const TOKEN_SLOT = 34
const REASON_Y = PARKED.y + PARKED.h + 18
const REASON_STEP = 13
const REASON_WRAP = 68

interface StageGraphProps {
  task: Task
}

// refWords renders a wire ref for assistive text without duplicating
// the drawer's own exact "owner/repo#N" row text: "acme/web issue 22".
function refWords(ref: string): string {
  const cut = ref.lastIndexOf('#')
  return cut < 0 ? ref : `${ref.slice(0, cut)} issue ${ref.slice(cut + 1)}`
}

// A token's visible label: the bare issue number for a child, the
// task's number behind the word "Task" so it never reads as a child.
function tokenLabel(ref: string, task: boolean): string {
  const num = ref.slice(ref.lastIndexOf('#') + 1)
  return task ? `Task ${num}` : num
}

interface Slot {
  x: number
  y: number
  label: string
  task: boolean
}

// StageGraph renders the factory flow as a static SVG graph with live
// tokens: one token per bound child on its current column, the task
// token on its weakest-child column, park reasons under Parked, and an
// Unclassified node for columns the client does not know. An ordered
// text equivalent carries the same content for assistive technology —
// the SVG is role=img, its insides are not the accessible interface.
export function StageGraph({ task }: StageGraphProps) {
  const marker = useId()

  const byStage = new Map<string, Child[]>()
  for (const child of task.children) {
    const stage = isFlowStage(child.column) ? child.column : UNCLASSIFIED
    const bucket = byStage.get(stage)
    if (bucket) {
      bucket.push(child)
    } else {
      byStage.set(stage, [child])
    }
  }
  const taskStage = isFlowStage(task.column) ? task.column : UNCLASSIFIED
  const showUnknown = byStage.has(UNCLASSIFIED) || taskStage === UNCLASSIFIED
  const stages = showUnknown ? [...FLOW_STAGES, UNCLASSIFIED] : [...FLOW_STAGES]
  const parked = byStage.get('Parked') ?? []

  // Text equivalent: ordered stages, child-token counts and identities,
  // the task token, and every park reason (spec: "counts and tokens").
  const described = stages.map((stage) => {
    const kids = byStage.get(stage) ?? []
    const bits: string[] = []
    if (taskStage === stage) {
      bits.push(`task ${refWords(task.id)}`)
    }
    if (kids.length > 0) {
      const ident = kids.map((child) => refWords(`${child.repo}${child.id}`))
      bits.push(`${kids.length} token${kids.length === 1 ? '' : 's'}: ${ident.join(', ')}`)
      if (stage === 'Parked') {
        for (const child of kids) {
          for (const reason of child.parkReasons) {
            bits.push(`Park reason: ${reason}`)
          }
        }
      }
    }
    return bits.length > 0 ? `${stage} — ${bits.join(' — ')}` : `${stage} — no tokens`
  })

  // Token slots inside one node: children left to right, then the task
  // token, wrapping to a second row after four.
  function slotsFor(stage: string): Slot[] {
    const origin = stage === UNCLASSIFIED ? UNKNOWN.x : NODE_X[stage]
    const kids = byStage.get(stage) ?? []
    const slots: Slot[] = kids.map((child, i) => ({
      x: origin + 18 + (i % 4) * TOKEN_SLOT,
      y: TOKEN_ROW[Math.floor(i / 4) % TOKEN_ROW.length],
      label: tokenLabel(`${child.repo}${child.id}`, false),
      task: false,
    }))
    if (taskStage === stage) {
      const i = kids.length
      slots.push({
        x: origin + 20 + (i % 4) * TOKEN_SLOT,
        y: TOKEN_ROW[Math.floor(i / 4) % TOKEN_ROW.length],
        label: tokenLabel(task.id, true),
        task: true,
      })
    }
    return slots
  }

  // Park-reason lines under the Parked box: the latest reason per
  // parked child, word-wrapped — content is never truncated away.
  const reasonLines = parked.flatMap((child, ci) => {
    const [reason] = child.parkReasons
    if (reason === undefined) {
      return []
    }
    const more = child.parkReasons.length > 1 ? ` (+${child.parkReasons.length - 1} more)` : ''
    return wrapText(`Park: ${reason}${more}`, REASON_WRAP).map((line, li) => ({
      key: `reason-${ci}-${li}`,
      y: REASON_Y + (ci + li) * REASON_STEP,
      line,
    }))
  })

  return (
    <figure className={styles.figure}>
      <svg
        className={styles.svg}
        viewBox="0 0 840 350"
        role="img"
        aria-label={`Factory flow for ${task.id}`}
      >
        <defs>
          <marker
            id={`${marker}arrow`}
            viewBox="0 0 10 10"
            refX="9"
            refY="5"
            markerWidth="6"
            markerHeight="6"
            orient="auto-start-reverse"
          >
            <path d="M0,0 L10,5 L0,10 z" className={styles.arrowHead} />
          </marker>
        </defs>

        {/* The declared flow: intake → readiness → claim → review → merged. */}
        {FLOW_STAGES.slice(0, -2).map((from, i) => {
          const to = FLOW_STAGES[i + 1]
          return (
            <line
              key={`edge-${from}`}
              x1={NODE_X[from] + NODE_W}
              y1={ROW_MID}
              x2={NODE_X[to]}
              y2={ROW_MID}
              className={styles.edge}
              markerEnd={`url(#${marker}arrow)`}
            />
          )
        })}

        {/* Park: reachable from any stage (dashed, converging). */}
        {FLOW_STAGES.slice(0, -2).map((stage) => (
          <path
            key={`park-${stage}`}
            d={`M ${NODE_X[stage] + NODE_W / 2} ${ROW_BOTTOM} L ${PARK_LAND[stage]} ${PARKED.y}`}
            className={styles.parkEdge}
            markerEnd={`url(#${marker}arrow)`}
          />
        ))}

        {/* Resume: requeue restarts implement, re-triage starts over. */}
        <path
          d={`M 350 ${PARKED.y} L 350 155 L ${NODE_X.Inbox + NODE_W / 2} 155 L ${
            NODE_X.Inbox + NODE_W / 2
          } ${ROW_BOTTOM}`}
          className={styles.resumeEdge}
          markerEnd={`url(#${marker}arrow)`}
        />
        <path
          d={`M 510 ${PARKED.y} L 510 145 L ${NODE_X['In progress'] + NODE_W / 2} 145 L ${
            NODE_X['In progress'] + NODE_W / 2
          } ${ROW_BOTTOM}`}
          className={styles.resumeEdge}
          markerEnd={`url(#${marker}arrow)`}
        />

        {/* Stage nodes in flow order. */}
        {FLOW_STAGES.slice(0, -1).map((stage) => {
          const count = (byStage.get(stage) ?? []).length
          const x = NODE_X[stage]
          return (
            <g key={stage} data-stage={stage}>
              <rect x={x} y={ROW_Y} width={NODE_W} height={NODE_H} rx={8} className={styles.node} />
              <text x={x + 10} y={ROW_Y + 20} className={styles.label}>
                {count > 0 ? `${stage} ● ${count}` : `${stage} ○`}
              </text>
              {slotsFor(stage).map((slot, i) => (
                <Token key={`t-${i}`} slot={slot} />
              ))}
            </g>
          )
        })}

        {/* Parked node plus its reasons, always rendered (part of the
            declared flow even when no token sits on it). */}
        <g data-stage="Parked">
          <rect
            x={PARKED.x}
            y={PARKED.y}
            width={PARKED.w}
            height={PARKED.h}
            rx={8}
            className={styles.node}
          />
          <text x={PARKED.x + 10} y={PARKED.y + 20} className={styles.label}>
            {parked.length > 0 ? `Parked ● ${parked.length}` : 'Parked ○'}
          </text>
          {slotsFor('Parked').map((slot, i) => (
            <Token key={`t-${i}`} slot={slot} />
          ))}
        </g>
        {reasonLines.map(({ key, y, line }) => (
          <text key={key} x={PARKED.x} y={y} className={styles.reason}>
            {line}
          </text>
        ))}

        {/* Unclassified: only when a column name is outside the
            vocabulary — tokens never fall off the graph (spec). */}
        {(() => {
          if (!showUnknown) {
            return null
          }
          const count = (byStage.get(UNCLASSIFIED) ?? []).length
          return (
            <g data-stage={UNCLASSIFIED}>
              <rect
                x={UNKNOWN.x}
                y={UNKNOWN.y}
                width={UNKNOWN.w}
                height={UNKNOWN.h}
                rx={8}
                className={styles.node}
              />
              <text x={UNKNOWN.x + 10} y={UNKNOWN.y + 20} className={styles.label}>
                {count > 0 ? `${UNCLASSIFIED} ● ${count}` : `${UNCLASSIFIED} ○`}
              </text>
              {slotsFor(UNCLASSIFIED).map((slot, i) => (
                <Token key={`t-${i}`} slot={slot} />
              ))}
            </g>
          )
        })()}
      </svg>
      <ol className={screenStyles.visuallyHidden} aria-label="Flow graph as text">
        {described.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ol>
    </figure>
  )
}

// One token: children are circles with their issue number, the task is
// a square with "Task N" — shape distinguishes them without color.
function Token({ slot }: { slot: Slot }) {
  if (slot.task) {
    return (
      <g data-token="task">
        <rect
          x={slot.x - 4}
          y={slot.y - 10}
          width={44}
          height={20}
          rx={4}
          className={styles.taskToken}
        />
        <text x={slot.x + 18} y={slot.y + 4} className={styles.tokenText} textAnchor="middle">
          {slot.label}
        </text>
      </g>
    )
  }
  return (
    <g data-token="child">
      <circle cx={slot.x} cy={slot.y} r={TOKEN_R} className={styles.token} />
      <text x={slot.x} y={slot.y + 3} className={styles.tokenText} textAnchor="middle">
        {slot.label}
      </text>
    </g>
  )
}

// wrapText breaks text into word-boundary lines for SVG; it never
// truncates — the park-reason line must show in full (spec).
function wrapText(text: string, max: number): string[] {
  const lines: string[] = []
  let line = ''
  for (const word of text.split(' ')) {
    if (line === '') {
      line = word
    } else if ((line + ' ' + word).length <= max) {
      line += ' ' + word
    } else {
      lines.push(line)
      line = word
    }
  }
  if (line !== '') {
    lines.push(line)
  }
  return lines
}

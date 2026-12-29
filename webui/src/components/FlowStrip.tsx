import styles from './Board.module.css'
import { FLOW_STAGES, UNCLASSIFIED, stageCounts } from '../flow'
import type { Task } from '../types'

interface FlowStripProps {
  // The tasks the board currently shows — after the search/repo filter,
  // so the strip counts exactly the work on screen.
  tasks: Task[]
}

// FlowStrip is the board-tier flow overview: bound children per stage
// across the visible work, derived from the payload the page already
// holds — no request of its own (spec). Segments carry stage · count
// as one text run so no bare stage name duplicates a lane heading.
export function FlowStrip({ tasks }: FlowStripProps) {
  const counts = stageCounts(tasks)
  const stages = counts.has(UNCLASSIFIED) ? [...FLOW_STAGES, UNCLASSIFIED] : [...FLOW_STAGES]
  return (
    <section className={styles.flow} aria-label="Flow overview">
      <h2 className={styles.flowTitle}>Flow overview</h2>
      <ol className={styles.flowList}>
        {stages.map((stage) => (
          <li key={stage} className={styles.flowStage} data-stage={stage}>
            {`${stage} · ${counts.get(stage) ?? 0}`}
          </li>
        ))}
      </ol>
    </section>
  )
}

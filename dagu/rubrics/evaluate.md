# Run evaluation rubric (shadow advisor)

This rubric is scored by code (`internal/advisor`), not by a model. The
evaluator reads evidence that already exists on disk and applies the rules
below literally — there are **no model-provider calls anywhere in the
evaluation**, so scoring is fully offline and deterministic: the same
journal always produces the same artifact.

## Evidence (read-only)

- The issue's journal (`<repo>-foundry/journal/<issue>.log`): every
  complete entry in seq order; malformed complete lines are excluded from
  scoring and counted in the artifact (loud, never silently fed onward).
- The checkpoint (`<repo>-foundry/journal/<issue>.ckpt`): `{seq, summary}`
  reported as run context.
- Gate results as recorded `gate` entries (`verdict` PASS/FAIL/
  MISCONFIGURED plus exit codes when recorded).
- Verdict labels: `verdict` entries (`verdict:<pr>:<sha>:<verdict>` event
  IDs) and the live labels read read-only via `gh` when a credential is
  available. When `gh` is unavailable the evaluation proceeds from journal
  evidence alone and says the labels were unavailable (offline floor).
- Cost footprint: only cost fields already recorded in journal payloads
  (`cost_usd` / `cost` per entry). Absent = "not recorded"; never
  fabricated.

## Criteria and weights (100 points total)

| ID | Criterion | Weight | Rule |
| --- | --- | ---: | --- |
| C1 | Outcome | 30 | Final recorded verdict `approve` → 30; `request_changes` → 10; no verdict recorded → 0. |
| C2 | Verdict rounds | 20 | 20 for one round, minus 7 per additional round (min 0); no rounds recorded → 0. |
| C3 | Rework | 15 | 15 for a clean run, minus 5 per rework event (min 0). A **rework event** is a `recovery` entry or an `intent` entry recorded after the first verdict round. |
| C4 | Gate health | 20 | 20 when no gate failed, minus 10 per `FAIL` or `MISCONFIGURED` gate entry (min 0). |
| C5 | Escalations | 15 | 15 when nothing escalated, minus 15 per `escalation` entry (min 0). |

## Score bands

| Band | Range |
| --- | --- |
| excellent | 90–100 |
| good | 70–89 |
| needs attention | 40–69 |
| poor | 0–39 |

## Findings (evidence keys)

Every finding in the artifact must be keyed to evidence: journal seq
numbers, verdict labels, or gate exit codes. The artifact must state at
least: the rubric path, the overall score, the number of verdict rounds,
rework observed, gate failures, wall-clock span of the recorded entries,
and the cost footprint when recorded. Wall-clock is the span from the
first to the last recorded journal entry; it is never inferred from
anything not on disk.

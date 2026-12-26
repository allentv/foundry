# New feature → impact exploration

Explore a candidate feature end-to-end before any implementation: UI
surface, data pipelines, trace data flow, API contracts, database
migrations. Output is an impact brief that a design discussion (and later
an OpenSpec change) can be built on — **read-only: no code or schema is
modified in this workflow.**

## Presets (edit before starting)

```yaml
feature: <one-paragraph description>
notes: .notes/feature-<short-slug>.md
targets:
  ui: /path/to/frontend
  backend: /path/to/backend
  pipelines: /path/to/pipelines   # or same as backend
assume_migration: ask             # ask | yes | no — DB changes involved?
pm_gate: true                     # UI deltas need PM sign-off before design
```

## Phases (write to `notes` before each `→`)

1. **Framing** → append `## Feature` (the paragraph) and `## Questions to
   answer` to `notes`: what must this feature change, and what must it
   not disturb. Confirm with the user.
2. **UI surface** → scout the frontend: which screens/components are
   touched, new vs modified surfaces, state/routing impact. Append
   `## UI impact` with `path:line` refs. If `pm_gate` and the feature
   implies visible UI change, summarize the delta in one paragraph and
   **ask before proceeding to design-level detail** — record the answer
   under `## Decisions`.
3. **Data pipeline & trace flow** → scout backend + pipelines: where
   the feature's data enters, is transformed, stored, and read back;
   how a request/trace moves through services today and where the new
   step would sit. Append `## Data flow` — a written walkthrough
   (stages, owners, failure modes); add a mermaid diagram only where the
   sequence genuinely can't be read off a list.
4. **API contract validation** → enumerate the contracts the feature
   consumes or extends: request/response shapes, versioning, error
   semantics, who else calls them. Append `## Contracts` as a table:
   | Contract | Current shape | Change needed | Consumers at risk |.
   Flag any consumer the change would break.
5. **Database migration design** → if `assume_migration: ask`, ask the
   user first; if yes: tables/objects added or altered, backfill
   strategy, reversibility, lock/size risks, and the rollout order
   (expand → migrate → contract, or why not). Append `## Migrations`.
   **Nothing is executed — design only.**
6. **Impact brief** → append `## Brief`: recommendation (build / defer /
   scope-down), the UI deltas awaiting PM, contract risks, migration
   cost, and open questions. Hand it to the user; if they want to
   proceed, the next step is an OpenSpec change
   (`openspec-propose`) with this brief as input — start it only when
   they say so.
7. **Verify** → before the workflow is declared done, diff this
   template's phase list against the notes file: every phase must have
   its `##` section with real content — no empty headings. Required:
   `## Feature`, `## Questions to answer`, `## UI impact`,
   `## Data flow`, `## Contracts`, `## Brief`; conditional:
   `## Migrations` (when `assume_migration: yes` was answered),
   `## Decisions` (when `pm_gate` fired). `## Brief` must reference
   every risk flagged in `## Contracts` — an uncarried-over flag is a
   hollow section. Missing section → fill it from the transcript; a
   phase that genuinely did not run → say so explicitly. Never report
   done over a hollow section.

## Durability rules (from templates/workflows/README.md)

- Append every phase's output to `notes` **before** starting the next
  phase; chat is not storage.
- Keep the `State:` header current: `phase / status / next / open`.
- On resume after a crash: read `notes` → its `State:` block → continue
  from `next`; consult `session://` only if the State block is ambiguous.
- On any decision (incl. PM answers): one memory line pointing at
  `notes`.

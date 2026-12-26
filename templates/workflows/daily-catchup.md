# Daily catch-up → resume work

Reconstruct where things stand (yesterday / last week), surface open gaps
as explicit questions, agree the resume point, then continue. Optimize for
one thing: **you must be able to walk away mid-session and resume tomorrow
from files alone.**

## Presets (edit before starting)

```yaml
day: <YYYY-MM-DD>
notes: .notes/catchup-<day>.md
scope:                # what to catch up on
  - <feature / area 1>
  - <feature / area 2>
targets:              # factory-managed repos, for board state
  - /path/to/codebase
memory: memory://root # first read: memory_summary.md + MEMORY.md
```

## Phases (write to `notes` before each `→`)

1. **State reconstruction** → gather, in order, and append `## Where
   things stand` to `notes`:
   - memory (`memory://root`) — decisions, conventions, in-flight work;
   - factory board — `allentv-foundry report <target>` per target (or
     the dashboard): Parked cards with ask-first lines are the to-do
     list, In review is the merge queue;
   - recent sessions (`session://` list) — what was actually attempted
     yesterday; read the tail of the relevant transcript(s) only as far
     as needed to place each `scope` item.
2. **Gap surfacing** → append `## Open gaps` — every question that blocks
   continuation (unanswered design choices, missing acceptance criteria,
   unclear ownership), each as a numbered question. Ask the user the
   questions and record the answers verbatim under `## Answers` **before
   moving on** — answers in chat only are answers lost to a crash.
3. **Resume plan** → append `## Plan` — ordered next steps, one per gap
   or work item, each with its exit signal (command to run, observable
   behavior). Get the user's confirmation; then set
   `State: phase=4 resume | next=<first step>`.
4. **Resume work** → execute the plan. After each completed step:
   append its outcome to `notes` (what worked, what didn't) and update
   `State: next=<following step>`. If a step changes a durable decision
   (architecture, convention, scope), write the one-line memory update
   immediately — not at the end of the session.
5. **Verify** → before declaring the session wrapped, diff this
   template's phase list against the notes file: every phase must have
   its `##` section with real content — no empty headings. Required:
   `## Where things stand`, `## Open gaps`, `## Answers`, `## Plan`.
   `## Answers` must contain an answer for every numbered gap (a
   question left blank → surface it again before ending). Missing
   section → fill it from the transcript; a phase that genuinely did
   not run → say so explicitly. Never report done over a hollow
   section.
6. **Close** → only after the verify check passes: mark done items in
   `## Plan`, leave `State:` pointing at the first unfinished step, one
   memory line: catchup file path + where work stopped. `phase=done`
   set without a passing verify is invalid.

## Durability rules (from templates/workflows/README.md)

- Append to `notes` **before** starting the next phase; chat is not
  storage.
- Keep the `State:` header current: `phase / status / next / open`.
- On resume after a crash: read `notes` → its `State:` block → continue
  from `next`; consult `session://` only if the State block is ambiguous.
- On any decision or answered gap: one memory line pointing at `notes`.

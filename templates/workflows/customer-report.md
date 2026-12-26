# Customer problem report → findings → fix

You are the investigating engineer. A customer logged a problem; produce a
support-ready findings report, then fix it in code if a code fix resolves
it, or flag UI changes for the Product Manager before touching them.

## Presets (edit before starting)

```yaml
customer: <customer / tenant id>
report_source: <URL, issue #, or pasted text — fill before phase 1>
notes: .notes/customer-<tenant>-<short-slug>.md   # gitignored by default
grafana_mcp: <server name after `o2ctl mcp mount …`, or "none — ask me">
targets:              # repos that may be implicated
  - web: /path/to/web-frontend
  - api: /path/to/backend
ui_changes: pm-gate   # pm-gate = stop and ask | draft-only = propose, don't apply
fix_policy: factory   # factory = file issue → triage → implement | inline = fix here
```

## Phases (write to `notes` before each `→`)

1. **Intake** → paste the report verbatim into `notes` under
   `## Report`, extract symptoms/tenant/expected-vs-actual into
   `## Facts`. No analysis yet — the raw material must survive a crash
   before anything else runs.
2. **Code-path deep dive** → spawn parallel read-only `scout` tasks over
   each `targets` entry: which code paths handle the reported behavior
   (UI event → API route → service → data access). Append a
   `## Code paths` section with `path:line` references. Findings land in
   `notes` per-scout as they return, never only in chat.
3. **Log analysis** → mount the Grafana MCP (`o2ctl mcp mount grafana
   --url … --header …`) if configured; pull logs for the customer tenant
   across the incident window, correlate timestamps with the code paths
   from phase 2. Append `## Evidence` — log excerpts with timestamps,
   the failing path, tenant IDs. If no MCP is configured, ask the user
   for the log source instead of guessing.
4. **Findings report** → write `## Report for support` in `notes`:
   what happened, evidence, root cause (or ranked hypotheses with what
   would confirm each), next steps. This section is what support pastes
   to the customer — plain language, no internal path noise. Hand it to
   the user as the phase deliverable.
5. **Fix decision** → if a code fix resolves it:
   - `fix_policy: factory` (default): distill the fix into the
     `templates/issue-task.md` structure and run
     `allentv-foundry issue <target> "…"` → `triage` → `implement`.
     The investigation above becomes the issue body (triage grades
     `what_now`/`where_start`/`reproduction` from exactly this).
   - `fix_policy: inline`: fix in this session, honoring each target's
     exit gate from phase 2.
   If any **UI change** is involved: with `ui_changes: pm-gate`, stop
   here, summarize the proposed UI change in one paragraph, and ask the
   user (PM consultation) before any UI edit. Record the answer in
   `notes` under `## Decisions`.
6. **Verify** → before declaring done, diff this template's phase list
   against the notes file: every phase must have its `##` section with
   real content — no empty headings. Required: `## Report`,
   `## Facts`, `## Code paths` (if phase 2 ran), `## Evidence`,
   `## Report for support`; `## Decisions` whenever a PM answer or
   fix-policy call was made. Missing section → fill it from what
   exists in the transcript; a phase that genuinely did not run →
   say so explicitly. Never report done over a hollow section.
7. **Close** → only after the verify check passes: update `State:` to
   `phase=done`, append one line to memory: report path + outcome +
   open items. `phase=done` set without a passing verify is invalid.

## Durability rules (from templates/workflows/README.md)

- Append every phase's output to `notes` **before** starting the next
  phase; chat is not storage.
- Keep the `State:` header current: `phase / status / next / open`.
- On resume after a crash: read `notes` → its `State:` block → continue
  from `next`; consult `session://` only if the State block is ambiguous.
- On any decision or PM answer: one memory line pointing at `notes`.

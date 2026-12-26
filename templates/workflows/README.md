# Workflow templates

Ready-to-start playbooks for the three recurring engineer workflows. From a
fresh session (in this checkout or anywhere — prefix the path with your
foundry checkout, e.g. `~/.local/share/foundry/` for an installed copy):

| Workflow | Template | Start line |
| --- | --- | --- |
| Customer problem report → findings → fix | `customer-report.md` | `Read <foundry>/templates/workflows/customer-report.md and run it as my working plan.` |
| Daily catch-up + resume | `daily-catchup.md` | `Read <foundry>/templates/workflows/daily-catchup.md and run it as my working plan.` |
| New feature exploration | `feature-discovery.md` | `Read <foundry>/templates/workflows/feature-discovery.md and run it as my working plan.` |

Each template opens with a **Presets** block — notes location, MCP mounts,
gates, hand-off commands — edit it once per situation; the phases follow the
presets. These files are never installed into a target repo.

## Durability protocol

Why this exists: if the inference terminal dies mid-workflow, nothing
already produced may be lost. Verified layout on this machine:

- Session transcripts are written **continuously** to
  `~/.omp/agent/sessions/<project>/<timestamp>_<session>.jsonl` and are
  re-readable via `session://` / `history://`. A crash loses nothing
  already said — only unwritten analysis.
- Project memory persists at `memory://root` (on disk under
  `~/.omp/agent/memories/`).
- `local://` artifacts live **inside the current session's directory** —
  they do not carry over to the next session. Never use them as the
  system of record.

Hence three rules, enforced by every template:

1. **Write before you advance.** Each phase appends its output to the
   phase's notes file (default `.notes/<topic>.md`, preset-overridable)
   *before* the next phase starts. Loss on a crash is bounded by one
   phase, and the transcript covers the rest.
2. **Checkpoint the `State:` header.** The notes file starts with a
   State block updated in place at every phase boundary — enough to
   resume without replaying the transcript:

   ```markdown
   State: phase=2 logs | status=in-progress | next=append tenant queries | open=PM-question-on-nav
   Updated: 2026-12-26 14:00
   ```

3. **Record decisions in memory.** After any decision, gap-answer, or
   escalation, update memory with a pointer to the notes file — that is
   how the next session finds the work.
4. **Verify before done.** The final phase of every template diffs its
   phase list against the notes file's `##` sections — a missing or
   empty section must be filled from the transcript (or the skipped
   phase named out loud) before the workflow may set `phase=done`.

### Resume procedure (fresh session after a crash)

1. Read the notes file memory points to (or glob `.notes/` in cwd).
2. Read its `State:` block — that is the resume point.
3. Only if the State block is ambiguous, replay the tail of the last
   session via `session://`.
4. Continue from the first non-done phase.

Housekeeping: add `.notes/` to `.gitignore` where you don't want workflow
notes committed.

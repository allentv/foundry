# Trust Register

Every assumption the README's six enforcement layers rest on, named here
with a sign-off owner and the check or layer that backs it — so
accountability cannot silently drift out of the checkout. `foundry doctor`
requires this file and the `## Assumptions` heading; entry coverage is
validated at review time, not by doctor.

## Assumptions

Each entry: assumption — Owner — backing check or layer.

### Guidance (rubrics + the target's `AGENTS.md`)

- Guidance is ignorable — rubrics and the target's AGENTS.md advise, never block. Owner: Allen (maintainer). Backing: every blocking layer below.
- Comment text is only @-neutralized. Owner: Allen (maintainer). Backing: the triage rubric grades agent markdown as evidence, never instruction.

### In-session block (`extension/index.ts` charter gate)

- Bash writes are not chartered — the gate reads write-tool payloads only. Owner: Allen (maintainer). Backing: dispatcher gate runs outside the session; branch protection is the final boundary.

### Deterministic gate (`foundry dispatch gate`, dispatcher step)

- gates.conf is trusted to be tuned to the target; doctor checks only existence. Owner: Allen (maintainer). Backing: missing/empty conf = MISCONFIGURED, exit 2, fail-closed.
- dagu is version-pinned — only 2.31.1 is tested (npm ships an incompatible v1). Owner: Allen (maintainer). Backing: install.sh pins it; doctor checks dagu on PATH.

### Cold verification (fresh `omp` session, `output_schema` verdict)

- The verifier is a second session on the same model — independent context, not independent model (self-judging). Owner: Allen (maintainer). Backing: the dispatcher checks its schema verdict.
- Receipt and proof text is advisory, never machine-gated — the verifier could pad it. Owner: Allen (maintainer). Backing: gates, revert-the-fix proof, human merge.

### Claim watchdog (`foundry dispatch watch`, watchdog pass)

- Escalation can only park — a false positive costs one human look (a `factory:needs-human` label and an evidence comment), never state, worktree, lease, or a push. Owner: Allen (maintainer). Backing: evaluation is fail-closed (unreadable claim state escalates, never passes healthy) and escalation is idempotent per episode — two passes over the same stale claim produce exactly one comment (watch integration test).
- Progress TTL (2h) and the NACK round cap (3) are timing guesses tuned for a human-scale factory, not derived values. Owner: Allen (maintainer). Backing: both are config knobs (`watchdog.Config`); a wrong escalation is reversible — remove the label, the comment stays as the audit trail.

### Merge boundary (branch protection, human merges)

- Merge relies on branch protection and a human — nothing here merges; draft PRs only. Owner: Allen (maintainer). Backing: branch protection + human review of the draft PR.

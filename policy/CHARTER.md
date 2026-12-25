# Foundry Charter

Human-owned intent and risk budget for the factory. Tune the factory by editing
this file; nothing else needs to change.

The machine-read section is `## Protected paths`, parsed by
`extension/index.ts` when a workflow passes `FOUNDRY_CHARTER` to the omp step.
Fail direction: charter configured but unreadable, unparsable, or missing the
section below ⇒ **every write is blocked** (fail-closed on misconfiguration,
never silent-permissive). Charter unset ⇒ the extension is inert.

The factory itself lives outside the target repository: state and worktrees
in a sibling `<repo>-foundry/` directory, gate config in the foundry checkout.
No setup writes into the target's working tree — the charter defines what an
agent session may touch *inside* it.

## Protected paths

Bullets are path prefixes relative to the target repo root, resolved through
symlinks. A directory entry blocks everything under it; a file entry blocks
that file. Remove a bullet only when you intend the factory to edit there.

- .github/
- .git/
- AGENTS.md
- CLAUDE.md

## Tiers

Autonomy tracks consequence, not difficulty (addyosmani/factory). Tiers guide
the triage rubric; admission is enforced by the verdict labels the workflows
apply — a tier never grants permission on its own.

| Tier | Work | Unattended up to |
| --- | --- | --- |
| 1 | docs, tests, non-load-bearing refactors | draft PR |
| 2 | feature code inside the issue's stated scope | draft PR |
| 3 | auth, security, dependencies, schema/migrations, CI, this charter | `factory:needs-maintainer` — human decides |

## Stop conditions

- **Back-pressure**: `implement.yaml` refuses to start while ≥ `stop_if`
  (default 3) PRs labeled `factory:review` await a human decision. The binding
  constraint is pending judgment, not agent throughput.
- **Merge is never automated.** Humans merge; branch protection is the final
  boundary. No workflow here opens a non-draft PR or merges.
- **Cost/round caps** are not wired yet — see README limitations.

## Definition of done (per issue)

1. Deterministic gates print `FOUNDRY_GATE: PASS` from the dispatcher, not
   from the agent.
2. A fresh verifier session (cold read, revert-and-prove-test-fails) returns
   `verdict: approve`.
3. Draft PR open with `factory:review`; a human merges.

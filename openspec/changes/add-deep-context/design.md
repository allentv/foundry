# Design

## Context

Workflow fetch steps today shell out to `gh issue view $ISSUE
--json title,body,labels` in `dagu/triage.yaml` and `dagu/implement.yaml`
and feed that JSON to `harness.run` on stdin; the harness session env
explicitly clears `GH_TOKEN`/`GITHUB_TOKEN`, so agents cannot fetch from
GitHub themselves. Local run history lives in the sibling `<repo>-foundry/`
state dir (`internal/journal`), evaluations under `evaluations/`. The
dispatch layer already has the shape this change needs: registered verbs
(`internal/dispatch/register()`), the `execx` seam for every process
execution, credential preflight refusing with exit 2 before recording
(see `watch`), and out-of-loop advisory agents (advisor) that read state
and never gate. See proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- One deterministic entry point (`dispatch context`) that can stand in for
  today's fetch step unchanged (`-depth shallow`) and grow into a full
  pack (`-depth pack`) and pack + verified brief (`-depth deep`).
- Pack size stays budgetable: hard caps, stable section order, one
  footprint line per run.
- External sources (JIRA/Confluence) are per-target configuration under
  `~/.config/foundry/`, advisory-only, stdlib-only.

**Non-Goals:**

- No inbound event integration with JIRA/Confluence (no webhooks, no
  watchers, no synchronization back into those systems).
- No autonomous agent with its own network/gh credentials (breaks the
  credential model, the execx test seam, and cost bounds).
- No change to the frozen workflow env contract, gate behavior, or the
  advisory authority of the advisor/watchdog.
- No semantic vector search or embeddings over repo history — linked
  references and label matching only; revisit only with evidence that
  they miss related work.

## Decisions

1. **Verb, not workflow shell.** Pack assembly is a new
   `foundry dispatch context` command in `internal/dispatch` (own package
   files, `init()` → `register()`), with GitHub/HTTP work factored into a
   new `internal/contextpack` package that takes `execx`-style seams.
   Rationale: the no-new-shell-in-dispatcher rule, testability without
   network, and one refusal ladder shared by all sources. Alternative
   rejected: doing it in the dagu `fetch` run block — untestable, spreads
   logic across YAML.

2. **One depth axis, split across the two runtimes.** The verb accepts
   `shallow|pack` — `shallow` (default) is byte-compatible with the
   current fetch output so the workflow switch is a no-op until a
   workflow opts in, and `pack` costs zero extra model turns. The
   workflow adds `deep` (= pack + synthesis step) because only dagu
   `harness.run` steps can run a model session; a Go verb orchestrating
   an LLM call would need an API client (new dependency) and model
   credentials in the dispatcher — both rejected. Alternative rejected
   for the flag set: a separate `--live`-style flag pair — one axis is
   easier to pin in tests and in the `FOUNDRY:` line.

3. **GitHub reads in one pass via `gh api` (GraphQL for cross-refs,
   REST for searches) through `execx.Capture`.** One credential, one
   token bucket (reuse the watch rate-budget pattern) so `context` never
   starves `watch`'s gh budget in a concurrent run. `gh` remains the only
   GitHub client — no new Go dependency, no REST client written here.

4. **Operator identity everywhere, no alternate principal.** GitHub
   reads ride the operator's existing authenticated `gh` login — the same
   session `watch` already preflights with `gh api user`; JIRA/Confluence
   reads use the operator's own credential, whose *reference* (an env var
   name) lives in the per-target config — foundry never stores, provisions,
   or rotates a credential value itself. Missing GitHub credential with
   `-depth pack|deep` → exit 2 before any output (mirrors `watch`'s
   preflight contract). Permission-denied, misconfigured, or unreachable
   external sources → section omitted + `FOUNDRY:` line, exit 0, no
   retry under any other identity. Rationale: permissions are then the
   operator's own (only content they may see reaches the pack, and later
   the agents), and foundry gains no credential surface to secure.
   Config file location `~/.config/foundry/context/<slug>` (slug from the
   existing origin-slug derivation in `internal/registry`), mode 0600;
   never inside the target, never in the sibling state dir (state is
   machine-written, config is human-owned).

5. **The pack is stdout-only; permission-filtered content is ephemeral
   by default.** The verb persists nothing — no cache of external
   content — so a pack reflects the operator's permissions at fetch time
   and can't be replayed after access is revoked. What survives is the
   task's own artifacts (journal events, the synthesis brief), which
   already follow the sibling-state conventions. Alternative rejected:
   a pack cache in the state dir — cheap to build, but retains
   permission-filtered content indefinitely and duplicates journal.
6. **Synthesis agent rides the existing `harness.run` pattern.**
   `dagu/implement.yaml` gains a `context` param (`shallow|pack|deep`,
   default `pack`) and, at `deep`, a synthesis step: stdin = pack from
   the fetch step, prompt file `prompts/context.md` (literal,
   DAG-dir-relative per the prompt-path rule; read-only mandate, verify
   each recorded assumption against the checkout, emit brief with
   verdicts), env stripped of gh credentials exactly like the grader
   step, timeout bounded (e.g. 600s, same order as triage grading).
   Output brief is prepended to the implement session's stdin. Fallback: step failure →
   pack alone + `FOUNDRY:` line (decided in spec). Alternative rejected:
   a dispatcher-spawned background agent — it would need credentials for
   nothing (the pack is already fetched) and would complicate dagu's
   ownership of step ordering.

7. **Verb inventory pin.** `TestCommandInventory`'s `want` map gains
   `context` in the same commit as the verb (code-level pin; no existing
   spec pins the verb set).
8. **Depth travels as a flag, not env.** Workflow YAML invokes
   `bin/foundry dispatch context -depth …`; no new env var ⇒ the frozen
   workflow env contract (`TARGET_REPO`, `ISSUE`, `PR`, …) is untouched.

## Risks / Trade-offs

- **Token cost per deep task**: one synthesis session + larger stdin per
  task. Mitigation: depth is per-workflow opt-in; `pack` mode gives most
  of the value for zero extra turns; the `FOUNDRY: context` line makes
  footprint visible for budget tuning.
- **gh API volume**: related-work queries add calls per task; capped
  sections and the shared token bucket bound this. Concurrent
  `watch` + `context` runs may contend — same backoff behavior as today's
  shared budget.
- **External API drift** (JIRA/Confluence field shapes): advisory
  sections only, fail soft, config documents the expected fields; a
  malformed payload must never fail the pack.
- **Brief quality is model-dependent**: briefs are advisory input, never
  gate; the verification scenario in the spec (assumption vs. contradicting
  evidence with file references) is what acceptance tests assert, not
  overall usefulness.
- **Scope creep toward semantic search**: explicitly non-goal; linked +
  label matching first, revisit only with missed-related-work evidence.
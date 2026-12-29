# Design — add-run-journal-followups

## Context

The run-journal change shipped `<repo>-foundry/` state (`journal/`,
`inbox/`, `evaluations/`, `logs/`), the registry-driven `dispatch watch`
pass with its watchdog, and the offline `dispatch evaluate` scorer. Its
design explicitly deferred retention, threshold tuning, and comment
surfacing. Constraints carried forward: stdlib only, sibling-dir-only
writes, `internal/execx` as the process seam, `FOUNDRY:` line +
exit-code contracts, `evaluate` reads its evidence read-only (its spec
says so — it may not append journal entries), and the board's
allowlisted-verb table stays untouched (prune is a dispatch verb, not a
board action).

## Goals / Non-Goals

**Goals:**
- Bounded sibling-state growth with hard keep-lists (destructive work
  is explicit, human-cadenced, and refuses without a registry).
- Per-invocation tuning of the two watchdog thresholds without
  changing their defaults or any other evaluation behavior.
- One idempotent, non-gating GitHub comment per evaluation run,
  posted only after the local artifact exists.

**Non-Goals:**
- No automatic pruning inside the watch tick (a read pass must not
  become a destructive one; corruption of a flag must never eat state
  during normal operation).
- No config file or env contract for the knobs — flags only; the tick
  cadence remains dagu's `schedule:` line in `dagu/watch.yaml`.
- No changes to `evaluate`'s scoring, its read-only evidence contract,
  or anything the board allowlists; no target-checkout writes ever.

## Decisions

- **D1 — prune is its own registry-driven verb** (`foundry dispatch
  prune [-keep 720h]`), parallel to `watch`: it makes no `gh` calls, so
  it needs no credential; an empty registry refuses with exit 2 before
  any deletion (same refusal shape as `watch`). Alternative (fold into
  watch) rejected: couples a scheduled read loop to deletion and makes
  retention cadence inseparable from reconcile cadence.
- **D2 — keep-lists over block-lists.** Removed: `inbox/*/*.msg.consumed`,
  `inbox/*/*.msg.quarantine`, `journal/*.quarantine`, `logs/*`,
  `evaluations/<issue>/*` (age-based; the newest artifact per issue is
  always kept). Never removed, regardless of age: live `*.msg`,
  `jobs/`, `worktrees/`, `journal/<issue>.ckpt`, and journal entries at
  or above the checkpoint watermark. Age source: file mtime, except the
  journal where each entry's `TS` decides (a log recently appended to is
  not wholly old).
- **D3 — journal compaction is atomic and replay-verified.** Rewrite
  only when a checkpoint exists; drop only lines whose entry parses,
  whose `TS` is older than the window, and whose `seq` is below the
  watermark; keep unparseable lines (replay quarantines them — deleting
  would hide diagnostics); write temp + rename. `open`/`Replay` on the
  rewritten log must return exactly the surviving entries.
- **D4 — tuning is two flags.** `-ttl` (duration, default 2h) and
  `-round-cap` (int, default 3) feed `watchdog.Config`; non-positive
  values refuse with exit 2. The flag defaults are pinned by a test
  against the watchdog's zero-value defaults so they cannot drift.
- **D5 — comment idempotency is a marker file, not a journal entry.**
  After a successful post, `evaluations/<issue>/<run>.posted` is
  created; a repeat with the same run id skips the post. This keeps
  `evaluate` read-only over the journal (its spec) and needs no
  read-back query of GitHub. Body: run id + score/band + rubric path +
  rounds/gate failures/wall-clock + findings, an HTML run marker,
  `@`-neutralized, and an explicit non-gating footer; it carries no
  labels and no verdict vocabulary.
- **D6 — order and fail directions.** evaluate: artifact first, then
  comment attempt; comment failure (including missing credential, named
  via gh's own error) prints a `FOUNDRY:` line and exits 1 with the
  artifact intact. prune: per-target failures print a `FOUNDRY:` line,
  remaining targets still run, exit 1; empty registry exits 2 with zero
  deletions.

## Risks / Trade-offs

- **Deletion is irreversible.** Mitigation: keep-lists, `-keep`
  defaults to 30 days, target-checkout byte-identity test, and refusal
  without a registry. Residual risk: an operator passing `-keep 1m`.
- **Journal rewrite touches the most trusted file.** Mitigation:
  atomic rename + replay-equality test; unparseable lines are never
  dropped.
- **Marker-file idempotency has a crash window** (posted but marker not
  yet written ⇒ one duplicate comment on retry). Accepted: duplicates
  are visually identical and non-gating; a comment read-back was
  rejected to keep evaluate credential-free by default.
- **Flag defaults duplicate watchdog defaults.** Mitigation: the
  drift-pinning test (D4).

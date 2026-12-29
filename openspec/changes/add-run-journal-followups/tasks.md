# Tasks — add-run-journal-followups

## 1. Retention pruning

- [x] 1.1 Implement `foundry dispatch prune`: registry-driven pass with
      `-keep` (default 720h), age-based removal under the keep-lists
      (consumed/quarantined inbox files, quarantine records, detached
      logs, aged evaluations keeping the newest per issue), atomic
      journal compaction that drops only checkpoint-covered entries with
      old `TS` and keeps unparseable lines, per-target `FOUNDRY:`
      summary, empty-registry refusal (exit 2) before any deletion
- [x] 1.2 Verify with tests: aged files removed / newer files kept; the
      never-touch set (live inbox messages, leases, worktrees,
      checkpoints, post-watermark entries) stays byte-identical and the
      target checkout is untouched; compaction replay returns exactly
      the surviving entries; one failing target is a loud line plus
      exit 1 while others prune; empty registry deletes nothing

## 2. Watchdog tuning knobs

- [x] 2.1 Add `-ttl` and `-round-cap` flags to `foundry dispatch watch`
      feeding `watchdog.Config`, refusing non-positive values with exit
      2, defaults matching the watchdog's own defaults
- [x] 2.2 Verify with tests: custom TTL flips a 30m-idle claim to stale
      at `-ttl 10m` while active stays untouched; custom round cap
      moves the NACK threshold in both directions; defaults produce
      decisions identical to pre-flag behavior; defaults pinned against
      the watchdog zero-value defaults

## 3. Evaluation comment

- [x] 3.1 Add `-comment` to `foundry dispatch evaluate`: after the
      artifact is written, post exactly one issue comment (run-marker
      idempotency via `evaluations/<issue>/<run>.posted`, `@`
      neutralized, score/rubric/rounds/findings plus a non-gating
      footer, no labels), comment failure prints a `FOUNDRY:` line and
      exits 1 with the artifact intact
- [x] 3.2 Verify with tests: repeat posts once per run; a failed post
      leaves the artifact complete and exits non-zero with the missing
      prerequisite named; the posted body contains no `@` mention, no
      label mutation, and states it never gates

## 4. Documentation and gate

- [x] 4.1 Document retention, tuning flags, and `-comment` in
      `docs/operations.md` and verify the documented commands run as
      written
- [x] 4.2 Run the full gate (`mise run verify`) and
      `openspec validate add-run-journal-followups`

# Proposal

## Why

The PDD-kit evaluation (github.com/githubnext/pdd-kit, assessed by research
scout) concluded **borrow-ideas-only**: its planning layer duplicates OpenSpec,
but three verification concepts directly harden foundry's weakest links —
(a) our cold verifier proves *the* fix reverts, not that each test is real
(a vacuous test passes every revert), (b) our enforcement layers run on
undocumented assumptions (bash writes unchartered, same-model verifier, …)
that nobody owns or checks, and (c) the human merging a draft PR gets a wall
of text instead of a per-requirement status. The `port-shell-to-go-binary`
change is complete, so this is the earliest cheap moment to take them.

## What Changes

- **Mutation evidence**: the cold verifier must kill one targeted defect per
  new/changed test (bounded work), and record the kills — turning
  revert-the-fix into per-clause proof that tests can fail.
- **Requirements receipt**: the verifier emits a per-requirement status
  summary (Proven / Tested / Trusted / Not applicable); the draft PR body
  carries it so the merger sees coverage at a glance.
- **Trusted-boundary register**: `policy/TRUST.md` names every enforcement
  assumption, its sign-off owner, and the check that backs it; `doctor`
  requires the register to exist, so the register cannot silently rot out of
  the checkout.
- No new dependencies, no new tools, no target-repo changes; all three land
  in files foundry already owns (rubric, workflow schema, dispatcher,
  doctor, policy).

## Capabilities

### New Capabilities

- `test-proofing`: what the cold verifier must demonstrate before approving —
  per-test mutation kills with evidence, bounded effort, and the
  requirements receipt it must emit.
- `trust-register`: the standing register of enforcement assumptions —
  required location and entry shape, and doctor's requirement that it exists.

### Modified Capabilities

- `work-handoff`: the approve-path draft PR body gains the requirements
  receipt alongside the verifier proof (receipt text treated as agent-authored
  and `@`-neutralized like every other comment body).

## Impact

- **Files**: `dagu/rubrics/verify.md` (mutation procedure), `dagu/implement.yaml`
  (verify `output_schema` + `RECEIPT` env into decide), `internal/dispatch/openpr.go`
  (+ tests) for receipt rendering, `internal/cli/doctor.go` (+ tests) for the
  register check, new `policy/TRUST.md`, README pointers.
- **Users**: draft PRs gain a receipt section; `doctor` gains one required
  file; verifier runs get marginally longer (bounded mutation cap).
- **Release**: dispatcher/doctor change ⇒ a new tagged release (v0.2.1) so
  installed binaries pick it up.
- **Not touched**: gate, claims, triage, review, CLI arg surface, workflow
  env contracts (one new optional env: `RECEIPT`).

# Design

## Context

Borrowed from the PDD-kit evaluation: three verification concepts, no new
toolchain. See proposal.md for why; `specs/` is the contract. Current state
relevant here: the cold verifier is a rubric-driven `omp` session
(`dagu/rubrics/verify.md`) whose structured output (`output_schema` in
`dagu/implement.yaml`) feeds `internal/dispatch`'s `open-pr`; `doctor` is
`internal/cli/doctor.go` with a required-file list; policy lives in
`policy/`. Note `work-handoff`'s base requirement arrives via the still-open
`port-shell-to-go-binary` change — that is why the receipt is an ADDED
requirement (order-independent at archive time) rather than a MODIFIED one.

## Goals / Non-Goals

**Goals:**

- Verifier evidence per test (mutation kills), bounded so verify steps stay
  affordable; receipt status surfaced where the human decides (draft PR).
- One standing register of enforcement assumptions that doctor protects.
- Zero new dependencies; changes confined to rubric, workflow schema,
  two dispatcher/doctor code paths (+tests), and one policy file.

**Non-Goals:**

- Mutation-testing frameworks, coverage tooling, or CI mutants (the verifier
  agent performs bounded mutations, not a tool).
- Machine-enforced receipt correctness — statuses are advisory, like every
  other model judgment in the factory (the gate/verifier verdicts remain the
  machine layer).
- Archiving `port-shell-to-go-binary` (maintainer's call) — this change must
  stay valid either way.
- Applying PDD-kit itself, proof languages, or any target-repo change.

## Decisions

1. **Mutations are performed by the verifier agent via the rubric, capped by
   rubric instruction, not code.** *Why:* the verify step is prompt+schema;
   a cap line in the rubric ("at most 5 mutants, then revert-proof") costs
   nothing and keeps execution in one place. *Alternative:* a dispatcher-side
   mutation runner — rejected: it would need to know which tests are new,
   re-implementing what the agent already sees.
2. **Receipt rides `output_schema` as a single `receipt` string** (markdown
   lines), not a structured object. *Why:* statuses are advisory text for a
   human; a string avoids schema/Go struct churn and keeps `open-pr`
   rendering a pure pass-through with `@` neutralization. *Alternative:*
   typed `requirements[]` array — rejected: nothing machine-consumes it;
   revisit if a future receipt check needs structure.
3. **Trust register is a committed markdown file checked by `doctor`, not by
   CI.** *Why:* doctor is the setup diagnostic users already run; a CI gate
   would add a job for a file that only changes with human sign-off.
   `policy/TRUST.md` joins doctor's required-file list with a restore fix.
4. **`RECEIPT` is a new optional env on the decide step.** *Why:* matches the
   frozen-contract rule — one additive env, documented here and in the
   workflow, absent-safe (empty ⇒ no section). All existing env contracts
   stay untouched.
5. **Requirement stays separate from port-shell's base requirement** (ADDED,
   renamed) so archive order between the two open changes cannot collide.

## Risks / Trade-offs

- [Verifier pads `proof` with fake mutation claims] → receipt and kills are
  advisory text; the machine layer (gates, revert-proof, human merge) is
  unchanged. Trust-register entry must say this explicitly.
- [Verify steps get slower/costlier] → cap of 5 mutants is rubric-mandated;
  whole-fix revert proof still runs and backstops.
- [Trust register rots into boilerplate] → doctor keeps it present; entries
  require a named owner, and review checks coverage (spec'd).
- [Two open changes drift apart] → this change avoids touching port-shell's
  requirement text; validate runs `--strict` after every artifact.

## Migration Plan

1. Policy + doctor (trust register) — self-contained, ship first.
2. Rubric + schema (mutation + receipt emission) — content-only.
3. Dispatcher rendering (receipt in PR body) + tests.
4. Full verification (`gofmt`, `vet`, `test`, `dagu dry` ×4, doctor),
   grouped commits.
5. Tag `v0.2.1`, CI assets, one fresh-install check so installed binaries
   pick up dispatcher/doctor changes.

**Rollback:** each layer is independent — drop the receipt env to disable
rendering; restore `TRUST.md` from git; rubric reverts are content reverts.

## Open Questions

- Should the receipt ever become machine-gated (e.g. block approve when a
  requirement is `Not applicable` without a reason)? Deferrable: additive
  schema + gate change later; no current spec depends on it.

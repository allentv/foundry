# Tasks

## 1. Trust register (policy + doctor)

- [x] 1.1 Create `policy/TRUST.md` with an `## Assumptions` section covering
      all five enforcement layers (guidance, in-session block, deterministic
      gate, cold verification, merge boundary), each entry stating
      assumption / sign-off owner / backing check — verify with a grep that
      the heading and all five layer entries exist and no owner field is
      blank
- [x] 1.2 Add `policy/TRUST.md` to doctor's required files with a
      heading check and a restore-from-git fix line — verify with unit tests
      (missing file → `FAIL` + fix + exit 1; missing heading → same; intact
      → `ok   :` line) plus a live `./bin/foundry doctor` pass
- [x] 1.3 Link the register from README's Safety model section — verify the
      referenced path resolves to the committed file

## 2. Mutation evidence + receipt emission (rubric + schema)

- [x] 2.1 Extend `dagu/rubrics/verify.md` with the mutation procedure: one
      targeted defect per new/changed test, cap 5 with cap noted in proof,
      clean restore before verdict, kill evidence in `proof`, vacuous test →
      `reject` — verify with `dagu dry dagu/implement.yaml` passing and grep
      assertions for the cap, restore, and vacuous-reject lines
- [x] 2.2 Add `receipt` to the verify `output_schema` and pass it as the new
      optional `RECEIPT` env into the decide step of `dagu/implement.yaml`,
      with the receipt line format (four statuses; "no requirements stated"
      fallback) specified in the verify rubric — verify `dagu dry` passes
      and grep shows `RECEIPT=${steps.verify.outputs.receipt}` wired to the
      decide step only

## 3. Receipt rendering (dispatcher)

- [x] 3.1 Render `RECEIPT` in `open-pr`'s draft-PR body as a
      `### Requirements receipt` section after the proof, `@`-neutralized,
      omitted entirely when empty — verify with unit tests for
      present / empty / neutralization cases through the execx seam
- [x] 3.2 Document the optional `RECEIPT` env in AGENTS.md's frozen
      env-contract note — verify by grep that the note lists it as optional

## 4. Integration

- [ ] 4.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, `dagu dry` ×4,
      and `./bin/foundry doctor` after a fresh build — verify all green with
      no skips and doctor showing the new register line
- [ ] 4.2 Commit in logical groups (trust register / rubric+schema /
      dispatcher / docs) and push — verify `git log` groups match and
      `origin/main` equals `HEAD`

## 5. Release

- [ ] 5.1 Tag `v0.2.1` and verify the release workflow succeeds with four
      platform assets
- [ ] 5.2 Run a fresh install resolving the latest release and verify
      `allentv-foundry version` reports `v0.2.1`, doctor passes with the
      register present, and `implement --dry` works through the link

## Workflow follow-up

- Archive both open changes once the maintainer's review is satisfied
  (`openspec archive port-shell-to-go-binary` first, then this change) and
  verify the specs land in `openspec/specs/`.
- Revisit PDD-kit only if it ships an omp-compatible integration and a
  stability promise past 0.0.x (per the evaluation verdict).

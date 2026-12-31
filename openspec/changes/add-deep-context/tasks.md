# Tasks

## 1. Context pack core (verb + assembly)

- [x] 1.1 Create `internal/contextpack` (stdlib only): pack assembly with
      stable section order, bounded related-work caps (most-recent-first,
      omitted-count stated), and the `FOUNDRY: context issue=… depth=…
      sections=… related=… bytes=…` footprint line — verify with
      unit tests over a swapped `execx` seam asserting stable output
      across two runs, cap behavior, and explicit "nothing to surface"
      sections for empty sources.
- [x] 1.2 Register the `context` verb in `internal/dispatch` (own file,
      `init()` → `register()`) with `-depth shallow|pack` (default
      `shallow`, byte-compatible with `gh issue view --json
      title,body,labels`) and usage-error exit 2 for unknown values —
      verify with tests asserting shallow output byte-equality against
      the `gh` JSON fixture, the invalid-depth refusal, and an updated
      `TestCommandInventory` `want` map passing `go test
      ./internal/dispatch -run TestCommandInventory`.
- [x] 1.3 Implement GitHub related-work queries (GraphQL linked/closing/
      cross-reference timeline events + label-matched closed issues and
      merged PRs) via `execx.Capture` sharing `watch`'s token bucket,
      behind the credential preflight — verify with seam-swapped tests:
      no credential ⇒ exit 2 refusal naming the missing prerequisite with
      zero output and zero GitHub calls, and query arguments shaped as
      expected when the seam returns fixtures.
- [x] 1.4 Implement local-history sections (journal checkpoint summary +
      tail counts for the issue, evaluation artifacts for related
      issues) through `internal/journal` read APIs — verify with tests
      over a temp state dir covering checkpoint-present, no-journal, and
      evaluation-found cases.

## 2. External sources under the operator's identity

- [x] 2.1 Parse per-target config at `~/.config/foundry/context/<slug>`
      (origin slug from `internal/registry`): source endpoints plus
      credential *references* (env var names), never credential values —
      verify with parser tests including a missing-config case that
      yields a GitHub-only pack with no external attempt, and a
      value-bearing entry rejected per the documented rule (error names
      `<key>_env`).
- [x] 2.2 Implement stdlib-`net/http` JIRA/Confluence fetchers reading
      the operator's credential from the referenced env var, one attempt
      per source — verify with `httptest` servers: 200 ⇒ section
      emitted; unreachable, 403, 404, and malformed-payload cases ⇒
      section omitted with a `FOUNDRY:` line naming source and status,
      exit 0, and exactly one request (no identity fallback).
- [x] 2.3 Assert credential hygiene end to end — verify with a test that
      runs the verb with a sentinel token in the environment and greps
      every output channel (pack stdout, `FOUNDRY:` lines, stderr) for
      the sentinel, asserting absence (unit-level hygiene in
      `external_test.go` + live sentinel check in the end-to-end smoke).

## 3. Workflow wiring and the synthesis agent

- [x] 3.1 Switch the fetch steps of `dagu/triage.yaml` and
      `dagu/implement.yaml` from raw `gh issue view` to
      `bin/foundry dispatch context` (triage stays default `shallow`) —
      verify both DAGs with `dagu dry dagu/triage.yaml -- foundry=$PWD
      repo=$PWD issue=1` and `dagu dry dagu/implement.yaml -- foundry=$PWD
      repo=$PWD issue=1` and confirm the fetch step's stdout is the
      context output for the configured depth (dry runs: `Succeeded`,
      validate exit 0).
- [x] 3.2 Add the `context` param (`shallow|pack|deep`, default `pack`)
      to `dagu/implement.yaml`, the `deep`-only synthesis
      `harness.run` step (stdin = pack, credential-stripped env, bounded
      timeout, `continue_on: failed+skipped`), the prompt file
      `dagu/prompts/context.md` (literal DAG-dir-relative path;
      read-only mandate, assumption-verification output), and
      brief-prepended stdin for the implement session via the `compose`
      step — verify with `dagu dry` at each depth (synth skipped at
      `pack` while compose/build still succeed; full chain at `deep`)
      plus a prompt-path check that the literal path resolves and
      contains no `${params…}` or `..`.
- [x] 3.3 Document the context depth axis, the per-target context
      config format (endpoints + credential references, 0600), and the
      fallback behavior (`FOUNDRY:` line, task proceeds) in the repo's
      existing user-facing docs (`docs/operations.md`, README tree
      comments) — verify by running each documented command line as
      written (the `dispatch context -depth pack` example ran in the
      end-to-end smoke).

## 4. Integration checks

- [x] 4.1 Run `mise run verify` (gofmt → vet → test → lint) and confirm
      green with the new verb, package, and updated inventory test —
      green: 0 lint issues, all packages ok (re-run after the final
      GraphQL fix).
- [x] 4.2 End-to-end smoke against a scratch target with fixture journal
      and evaluation state: run `dispatch context -depth pack`, assert
      all four sections present in stable order, the `FOUNDRY: context`
      line counts match the emitted content (sections=4 related=20
      bytes=4449 all recomputed from stdout), and the shallow run
      matches `gh issue view --json title,body,labels` byte-for-byte
      (`cmp` clean); sentinel token absent from every output; temp
      config and scratch state removed afterwards.

## Workflow follow-up

- Sync the delta spec to `openspec/specs/deep-context/spec.md` and
  archive the change per the project's archive workflow after review.
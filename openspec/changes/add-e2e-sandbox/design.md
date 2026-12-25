# Design

## Context

Verification today is layer-local (suites, dry runs, refusal smokes,
browser tests, CI gates) and the walkthrough proved manual transcript
verification works — but nothing repeats the full pipeline on demand.
The repo's constraints shape the sandbox: pins live in `.mise.toml`
(+ CI + install.sh, reconciled by `check-pins`), no Makefile (mise
tasks are the command surface), credentials are human-owned, humans
merge, and the omp worker spend is the real cost boundary. Docker
29.5.3 is available on the maintainer's machine; CI runners are out of
scope for v1. See proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- One command, zero credentials: the entire credential-free surface of
  foundry asserted inside a container, reproducibly, offline.
- A cost-gated live path that proves the full pipeline once, on demand,
  against a maintainer-owned disposable repo.
- Pin discipline extended to the container (no fourth drifting source).

**Non-Goals:**

- No CI integration in v1 (docker-in-CI + token cost + runner time —
  a follow-up change if the offline suite proves itself).
- No GitHub substitute (Gitea et al. — `gh --json` dialect mismatch
  makes this a trap, [INFERENCE] from foundry's exhaustively pinned gh
  invocations).
- No stub-`gh` harness (the deterministic CI-able sequel; explicitly
  deferred — it mirrors every `gh --json` contract and is its own
  change).
- No compose file (single container; plain `docker run`), no images
  published to any registry, no Windows container support beyond what
  docker provides.

## Decisions

1. **`sandbox/` at repo root, offline-first.** Contents: `Dockerfile`
   (multi-stage: builder with Go + node/pnpm/ripgrep pins, runtime with
   dagu + gh + foundry binary), `run.sh` (the offline suite orchestrator
   and the `--live` gate), `fixtures/` (scratch-repo generator),
   `expected/` (normalization-aware expected outputs), `README.md`.
   *Rejected:* `examples/` (reads as sample code, not a harness),
   compose (one container is the whole need).
2. **GitHub layer: real-or-nothing.** The offline suite needs no
   network beyond the image build; the live mode targets a
   **pre-provisioned disposable repo passed via env**
   (`SANDBOX_REPO=owner/name`) — the harness never creates or deletes
   repositories. *Rejected:* Gitea substitute (gh dialect), stub-gh
   (sequel). *Why env-passed:* the human owns the blast radius, matching
   the repo's human-merge posture.
3. **Double opt-in for live runs:** `--live` AND `SANDBOX_REPO` set
   (token mounted by the operator, e.g. `-e GH_TOKEN` from their shell,
   never written into the image or script); the runner prints exactly
   what will run — including that `implement` launches paid omp
   sessions — before proceeding (a `SANDBOX_ASSUME_YES=1` skips the
   pause for scripted use). On success it closes issues and deletes the
   branches it created; on failure it leaves everything and prints what
   to inspect.
4. **Expected outputs with one normalization table.** The volatile
   classes are already known from the walkthrough verification:
   timestamps, dagu run-ids/log paths, git shas, absolute paths,
   durations. `run.sh` normalizes both sides with the same rules and
   diffs; any other divergence fails the suite. Expected files live in
   `sandbox/expected/` and are refreshed with an explicit flag
   (`--bless`) — never silently.
5. **Pins: Dockerfile ARGs mirror `.mise.toml`, enforced by
   `check-pins`.** The existing task already couples golangci-lint/dagu
   across `.mise.toml`/CI/`install.sh`; it gains pairs for go, node,
   pnpm, ripgrep vs the Dockerfile. One place changes, four places are
   proven equal or the gate fails.
6. **Commands via mise, raw docker documented.** `mise run sandbox`
   (offline) and `mise run sandbox-build` (image) are thin execs of the
   documented docker commands — the AGENTS pattern: task = ergonomics,
   raw command = the no-mise fallback. No Makefile.
7. **Cost/credential hygiene.** The offline suite runs with
   `--network=none` after image build (prove it: the suite asserts its
   own offline property), token only ever as a runtime env var, runner
   never echoes secrets, and the offline default means a curious clone
   cannot accidentally spend tokens.

## Risks / Trade-offs

- [Docker absent on a contributor's machine] → tasks verify `docker`
  first and fail with a fix line in the foundry guard style; docs say
  the offline suite is optional for Go-only contributors.
- [Image drift from host toolchain] → pins equality check; the
  container is the *reference* environment, host remains developer
  convenience.
- [Expected-output brittleness] → normalization table + `--bless`
  workflow; the same classes the walkthrough already proved stable.
- [Live mode cost/runaway] → double opt-in, printed plan, single
  pipeline run per invocation, cleanup-on-success; `stop_if`
  back-pressure still applies inside the run itself.
- [Token leakage] → env-only, never logged, never in image layers;
  `docker history` stays clean by construction (documented).
- [Offline suite diverging from real usage] → it exercises the same
  binaries and paths the walkthrough verified; live mode is the
  periodic truth-check.

## Migration Plan

1. Dockerfile + fixture generator; image builds with all pins.
2. Offline suite runner + expected outputs; green with
   `--network=none`.
3. Live mode behind the double gate (structure + flag-path tests;
   one real maintainer-run execution as the acceptance evidence).
4. `check-pins` extension + mise tasks + docs; full repo verification.

**Rollback:** purely additive — delete `sandbox/`, two mise tasks, the
check-pins pairs, and the doc sections; no product code touched.

## Implementation findings (recorded during build)

- **"Read route 200" = `GET /`.** The board's JSON route is gh-dependent:
  offline, `GET /api/board` deterministically returns 500 with gh's
  no-credential error. The suite pins `GET /` → 200 (the embedded bundle
  read route) **and** `/api/board` → 500 with that exact body, so the
  refusal is asserted rather than hidden. The action refusal ladder runs
  exactly as specified (404 / 409 ×2 / 400 / 405).
- **`doctor` exits 1 offline by construction.** Everything passes except
  `gh authenticated`, which cannot pass with zero credentials — the
  expected file pins that FAIL line as the honest credential-free state.
- **pnpm 12 needs a baked metadata mirror, not just the store.** Its
  supply-chain policy check resolves registry metadata offline
  (`ERR_PNPM_NO_OFFLINE_META`), so the image bakes both `/pnpm-store` and
  `/pnpm-cache` (both outside `$HOME`, a fresh `/tmp` at runtime);
  `run.sh` passes both `--store-dir` and `--cache-dir`.
- **Blessing stores normalized output.** Expected files must not embed
  the per-run work dir; `--bless` writes post-normalization text, and
  `normalize` fails hard on a sed error (an earlier silent-empty-output
  bug produced false greens — the mutation test exists because of it).
- **`sandbox/live.env` resolves the live target.** Under `--live`, an
  unset `SANDBOX_REPO` falls back to the committed file's `SANDBOX_REPO=`
  line (the environment still wins; that one line is all that is ever
  read — credentials never come from files). The disposable target
  provisioned for this checkout is `allentv/foundry-sandbox-e2e`
  (private; dependency-free npm target with deterministic gates) —
  created by the maintainer's session, never by the harness at run time.
- **Mutation matrix run post-implementation.** Each check's comparison
  was mutation-proven individually (expected-text mutation, an
  exit-code-only mutation, a product-side usage-text edit caught by
  `guards`, and a stale `webui/dist` caught twice — by `frontend` and by
  `dashboard`, which pins the page body). The one gap found: dropping a
  name from `CHECKS` left the suite green with its expected file
  silently uncovered — closed by an expected-file coverage guard.

## Open Questions

- Should the offline suite eventually run in CI (docker-in-CI)? —
  follow-up change once it has burned a few manual cycles.
- Blessing workflow ergonomics: **resolved** — whole-suite `--bless`
  (all five files regenerate in seconds; per-file selection never proved
  necessary against the first real divergence).

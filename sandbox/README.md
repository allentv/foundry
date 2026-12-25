# sandbox — foundry's end-to-end suite

One container asserts foundry's **entire credential-free surface** on
demand, and — behind a double opt-in — can prove the full pipeline once
against a real disposable GitHub repo. Test infrastructure only: the
harness never creates or deletes GitHub repositories and never bakes
credentials.

## Offline suite (the default, always)

```sh
mise run sandbox-build      # docker build -f sandbox/Dockerfile -t foundry-sandbox .
mise run sandbox            # the suite, offline
```

Raw docker fallback (no mise required; docker ≥ build/run is the only
prerequisite):

```sh
docker build -f sandbox/Dockerfile -t foundry-sandbox .
docker run --rm --network=none --user "$(id -u):$(id -g)" -e HOME=/tmp \
  -v "$PWD:/foundry" -w /foundry foundry-sandbox ./sandbox/run.sh
```

What it runs, all inside the container with `--network=none`:

| Check | Covers |
| --- | --- |
| `guards` | every CLI guard: usage/unknown-command exits, `dashboard` target guards, `doctor` argument guard, `upgrade` guard, both `FOUNDRY_GATE: MISCONFIGURED` paths (exit 2), `version` |
| `dagu-dry` | the four workflow dry-runs (same invocations as `mise run dagu-dry`) |
| `doctor` | the full `foundry doctor` report against the image's toolchain |
| `dashboard` | a live server on `127.0.0.1:7417` over a scratch fixture: the action refusal ladder (unknown verb 404, unconfigured target 409, malformed target 409, malformed body 400, non-POST 405) plus the read routes (`GET /` 200; `GET /api/board` — see limitation below) |
| `frontend` | `pnpm install --offline` + `pnpm build`, then a byte-for-byte `diff -r` of the freshly built `webui/dist` against the committed one |

The runner **asserts its own isolation first**: it refuses to run if any
credential-looking env var (`*TOKEN*`, `*API_KEY*`, `*SECRET*`,
`*PASSWORD*`, `GH_CONFIG_DIR`) is present, or if the network answers at
all. A run outside the container therefore fails immediately instead of
quietly doing something online.

### Expected outputs and normalization

Every check's output is diffed against `sandbox/expected/<check>.txt`
with **one normalization table applied to both sides**: absolute paths
(work dir, repo root, home), timestamps, dagu run-ids, dagu log paths,
git shas, durations. Anything else diverging fails the suite.

Refresh the expected files **explicitly, never silently**:

```sh
docker run --rm --network=none --user "$(id -u):$(id -g)" -e HOME=/tmp \
  -v "$PWD:/foundry" -w /foundry foundry-sandbox ./sandbox/run.sh --bless
```

Review the resulting `git diff` like any other change. `--keep` retains
the work dir (kept automatically on failure — the path is printed).

### Known-offline behavior (pinned on purpose)

- `doctor` exits 1 in the container: everything checks out except
  `gh authenticated`, which *cannot* pass without a credential — the
  expected file pins that FAIL line as the honest credential-free state.
- `GET /api/board` returns 500 offline: the board's collectors read
  through `gh`, which refuses without auth/network. The pinned body is
  the deterministic refusal; the actionable read route (`GET /`) is 200.

## `--live` — the full pipeline (paid, opt-in, expensive)

Runs the real pipeline against a **pre-provisioned disposable repo you
own**: clone → `foundry issue` → `triage` → `implement` (this launches
**paid omp sessions**) → `review`, then asserts the GitHub state:

- the issue carries exactly one triage verdict label
  (`factory:ready` / `factory:needs-info` / `factory:needs-maintainer`),
- the PR under `foundry/issue-<n>` is a **draft** on the right head,
- exactly one review verdict label (`factory-approved` or
  `factory-request-changes`).

Double opt-in: `--live` **and** a target repo must both be present,
credentials must be mountable, and the printed plan (including the
paid-`omp` warning) is confirmed interactively — `SANDBOX_ASSUME_YES=1`
skips the pause for scripted use. The target resolves from
`SANDBOX_REPO=owner/name` in the environment, or from the committed
`sandbox/live.env` (this checkout pins it to the disposable
`allentv/foundry-sandbox-e2e`; only that `SANDBOX_REPO=` line is ever
read from the file — credentials never come from files). Missing any
prerequisite is a clear refusal with **nothing run**.

```sh
docker run --rm -e GH_TOKEN -e OPENROUTER_API_KEY \
  -e SANDBOX_REPO=you/disposable-repo \
  --user "$(id -u):$(id -g)" -e HOME=/tmp \
  -v "$PWD:/foundry" -w /foundry foundry-sandbox ./sandbox/run.sh --live
```

- `GH_TOKEN` / `OPENROUTER_API_KEY` are read **from your shell at run
  time** (`-e NAME` passes the value through) — never written into the
  image, the script, or a log. Alternatively mount an omp config at
  `$HOME/.omp`.
- On success the run **deletes the branch and the issue it created**.
  On failure it cleans up **nothing**: issue, branch, PR, and the work
  dir path are printed for inspection.
- The harness never creates or deletes a GitHub repository — you create
  and delete the disposable repo itself.

## Layout

```text
sandbox/
├── Dockerfile        # tool pins mirror .mise.toml — enforced by `mise run check-pins`
├── run.sh            # suite orchestrator: offline assertions -> checks -> diff/bless
├── live.env          # SANDBOX_REPO of the disposable --live target (never credentials)
├── fixtures/mkrepo.sh# scratch target: bare origin + one-commit clone, GitHub-shaped URL
├── expected/         # blessed outputs (refresh only via --bless)
└── README.md         # this file
```

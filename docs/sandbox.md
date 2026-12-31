# Sandbox (end-to-end)

> `foundry` documentation — full map in the [README](https://github.com/allentv/foundry/blob/main/README.md).


`sandbox/` is a containerized suite that asserts foundry's entire
credential-free surface in one command: every CLI guard, `dagu dry` ×4,
`doctor`, a dashboard live smoke covering only the action refusal paths
(unknown verb 404, unconfigured target 409, malformed body 400, GET
405, read route 200), and the frontend build with `webui/dist`
freshness — all diffed against expected outputs with one normalization
table (timestamps, run-ids, log paths, shas, durations, absolute
paths), so only real divergences fail the run.

**Offline by default.** The suite runs with `docker run --network=none`,
and the runner itself asserts that zero credential env vars are present
and the network is unreachable, exiting non-zero otherwise — a curious
clone cannot spend anything by accident.

With mise on the machine:

```sh
mise run sandbox-build
mise run sandbox
```

No mise needed — the raw fallback (`docker` with build/run support is
the only requirement):

```sh
docker build -f sandbox/Dockerfile -t foundry-sandbox .
docker run --rm --network=none --user "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD:/foundry" -w /foundry foundry-sandbox ./sandbox/run.sh
```

Expected outputs are refreshed only explicitly: `./sandbox/run.sh
--bless` re-records them; nothing is ever re-blessed silently.

### Cost warning: `--live`

`./sandbox/run.sh --live` is a double opt-in — the flag **and** a
target repo must both be present — and it costs real money. The target
resolves from `SANDBOX_REPO=owner/name` in the environment, or from the
committed `sandbox/live.env` (repo name only: that one line is the only
thing ever read from the file — credentials never come from files).
`GH_TOKEN` (and any omp credentials) are passed at run time (`-e
GH_TOKEN …` from your shell), never baked into the image or the script.
Before anything runs, the runner prints the plan it is about to
execute, including that `implement` launches paid omp sessions, and
pauses for confirmation (`SANDBOX_ASSUME_YES=1` skips the pause for
scripted use). It then files a real issue on the maintainer's
disposable repo, runs the full pipeline (issue → triage → implement →
review), asserts the labels, verdict, and draft PR, and on success
cleans up the issues and branches it created — on failure it leaves
everything in place and prints what to inspect. The harness never
creates or deletes GitHub repositories; the disposable repo is owned
and deleted by the human.


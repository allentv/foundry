#!/usr/bin/env bash
# foundry e2e sandbox runner.
#
# Default (offline) mode asserts the entire credential-free surface of
# foundry inside the container against sandbox/expected/ files, using one
# normalization table for both sides of every diff. It must run in the
# sandbox image with --network=none and zero credentials — the runner
# asserts both properties itself before doing anything else.
#
# Checks: CLI guards, `dagu dry` x4, `doctor`, a live dashboard smoke of
# the action refusal paths + the read routes, frontend build + webui/dist
# freshness.
#
# Usage: run.sh [--live] [--bless] [--keep] [-h|--help]
#   --live   opt-in full pipeline against a maintainer-provisioned
#            disposable GitHub repo: requires SANDBOX_REPO=owner/name and
#            mounted credentials (GH_TOKEN; omp's key too — implement
#            launches PAID omp sessions). Prints the plan and pauses
#            first; SANDBOX_ASSUME_YES=1 skips the pause.
#   --bless  refresh sandbox/expected/ from this run's outputs.
#   --keep   keep the work dir (always kept on failure).
#
# Exit: 0 = every check green (or blessed); 1 = a check failed;
# 2 = refused before running (bad gate, missing live prerequisites).

set -u -o pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SANDBOX="$ROOT/sandbox"
EXPECTED="$SANDBOX/expected"
CHECKS=(guards dagu-dry doctor dashboard frontend)

LIVE=0
BLESS=0
KEEP=0

die() {
  printf 'sandbox: FAIL: %s\n' "$*" >&2
  exit 2
}

while [ $# -gt 0 ]; do
  case "$1" in
    --live) LIVE=1 ;;
    --bless) BLESS=1 ;;
    --keep) KEEP=1 ;;
    -h | --help) sed -n '2,25p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) die "unknown option: $1 (try --help)" ;;
  esac
  shift
done

cd "$ROOT" || exit 2
WORK="$(mktemp -d)"
ACTUAL="$WORK/actual"
mkdir -p "$ACTUAL"
dash_pid=""

cleanup() {
  [ -n "$dash_pid" ] && kill "$dash_pid" 2>/dev/null
  if [ "$KEEP" = 1 ] || [ -n "${FAIL_REASON:-}" ]; then
    printf 'sandbox: work dir kept at %s\n' "$WORK"
  else
    rm -rf "$WORK"
  fi
}
trap cleanup EXIT

fail_out() {
  FAIL_REASON=1
  printf 'sandbox: FAIL: %s\n' "$*" >&2
  exit 1
}

# --- normalization: one table, applied to BOTH sides of every diff.
# Volatile classes known from the walkthrough: absolute paths (work dir,
# repo root, home), timestamps, dagu run-ids, dagu log paths, git shas,
# durations.
normalize() {
  # A sed failure here would silently emit empty output and turn every
  # diff into empty==empty — fail hard instead.
  sed -E \
    -e "s|$WORK|<WORK>|g" \
    -e "s#(^|[^A-Za-z0-9._-])$ROOT#\1<ROOT>#g" \
    -e "s|$HOME|<HOME>|g" \
    -e 's#[^[:space:]]*dag-run_[^[:space:]]*\.log#<LOGFILE>#g' \
    -e 's/run-id=[A-Za-z0-9]+/run-id=<RUNID>/g' \
    -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]+)?([+-][0-9]{2}:?[0-9]{2}|Z)?/<TS>/g' \
    -e 's/^foundry .*$/foundry <DESCRIBE>/' \
    -e 's/-g[0-9a-f]{7,}/-g<SHA>/g' \
    -e 's/\b[0-9]+([.][0-9]+)?(ns|us|µs|ms|s)\b/<DUR>/g' \
    || die "normalization rule failed"
}

# run LABEL CMD [ARGS...] — one probe: the command line, merged output,
# and the pinned exit code.
run() {
  local label="$1"
  shift
  printf '$ %s\n' "$label"
  local out rc
  out="$("$@" 2>&1)"
  rc=$?
  [ -n "$out" ] && printf '%s\n' "$out"
  printf '[exit=%d]\n\n' "$rc"
}

# ---------------------------------------------------------------------------
# Live gate: double opt-in (--live AND SANDBOX_REPO) plus credentials.
# Nothing runs before every prerequisite is proven present.
live_gate() {
  if [ "$LIVE" != 1 ]; then
    if [ -n "${SANDBOX_REPO:-}" ]; then
      printf 'sandbox: SANDBOX_REPO is set but --live was not passed — running the offline suite only; nothing live executes\n'
    fi
    return 0
  fi

  # Maintainer-provisioned target: the environment wins; otherwise read
  # ONLY the SANDBOX_REPO= line of the committed sandbox/live.env.
  # Credentials never come from files.
  if [ -z "${SANDBOX_REPO:-}" ] && [ -f "$SANDBOX/live.env" ]; then
    SANDBOX_REPO="$(sed -n 's/^SANDBOX_REPO=//p' "$SANDBOX/live.env" | head -n1 | tr -d '[:space:]')"
    export SANDBOX_REPO
  fi

  local missing=""
  [ -n "${SANDBOX_REPO:-}" ] || missing="$missing SANDBOX_REPO=owner/name"
  local have_token=0
  [ -n "${GH_TOKEN:-}" ] && have_token=1
  if [ "$have_token" = 0 ] && command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
    have_token=1
  fi
  [ "$have_token" = 1 ] || missing="$missing GH_TOKEN"
  # omp credentials: the OPENROUTER_API_KEY env or an already-mounted
  # omp config dir — one of the two must exist, or implement is doomed.
  if [ -z "${OPENROUTER_API_KEY:-}" ] && [ ! -d "${HOME}/.omp" ]; then
    missing="$missing OPENROUTER_API_KEY(or-mounted-~/.omp)"
  fi
  if [ -n "$missing" ]; then
    die "--live refused, nothing runs: missing$missing (mount at run time, e.g. docker run -e GH_TOKEN -e OPENROUTER_API_KEY … — never baked; see sandbox/README.md)"
  fi

  cat <<EOF
sandbox: LIVE plan
  target repo : $SANDBOX_REPO (pre-provisioned, disposable — the harness
                never creates or deletes GitHub repositories)
  steps       : clone -> foundry issue -> triage -> implement -> review
  cost        : implement launches PAID omp sessions — your account is
                billed per token (omp credentials: the env/mount checked above)
  assertions  : issue verdict label, draft PR under foundry/issue-<n>,
                exactly one review verdict label
  on success  : the issue and the branch this run created are cleaned up
  on failure  : everything is left in place and printed for inspection
EOF
  if [ "${SANDBOX_ASSUME_YES:-0}" != "1" ]; then
    printf 'proceed with the live run? [y/N] '
    local answer=""
    read -r answer || answer=""
    case "$answer" in
      y | Y | yes) ;;
      *) die "live run declined — nothing ran" ;;
    esac
  fi
  return 0
}

# --- offline assertions: the suite proves its own isolation first.
assert_offline() {
  local names
  names="$(env | cut -d= -f1 | grep -E 'TOKEN|API_?KEY|SECRET|PASSWORD|GH_CONFIG_DIR' || true)"
  if [ -n "$names" ]; then
    die "credential env vars present (offline suite requires zero): $(printf '%s' "$names" | tr '\n' ' ')"
  fi
  if curl -fsS --max-time 5 https://api.github.com/ -o /dev/null 2>/dev/null; then
    die "network is reachable — the offline suite must run with --network=none (see sandbox/README.md)"
  fi
}

# --- checks -----------------------------------------------------------------

check_build() {
  printf 'sandbox: building bin/foundry (offline) … '
  local out rc
  out="$(go build -o bin/foundry ./cmd/foundry 2>&1)"
  rc=$?
  if [ "$rc" -ne 0 ]; then
    printf 'FAILED\n%s\n' "$out" >&2
    fail_out "go build failed offline (exit $rc)"
  fi
  printf 'ok\n'
}

check_guards() {
  {
    run './bin/foundry' ./bin/foundry
    run './bin/foundry frobnicate' ./bin/foundry frobnicate
    run './bin/foundry dispatch' ./bin/foundry dispatch
    run './bin/foundry dispatch bogus' ./bin/foundry dispatch bogus
    run './bin/foundry doctor extra' ./bin/foundry doctor extra
    run './bin/foundry dashboard' ./bin/foundry dashboard
    run './bin/foundry dashboard /nonexistent-sandbox-dir' ./bin/foundry dashboard /nonexistent-sandbox-dir
    mkdir -p "$WORK/nongit"
    run "./bin/foundry dashboard $WORK/nongit" ./bin/foundry dashboard "$WORK/nongit"
    run './bin/foundry triage' ./bin/foundry triage
    run './bin/foundry implement' ./bin/foundry implement
    run './bin/foundry issue' ./bin/foundry issue
    run './bin/foundry review' ./bin/foundry review
    run './bin/foundry report' ./bin/foundry report
    run './bin/foundry upgrade extra-arg' ./bin/foundry upgrade extra-arg
    run './bin/foundry version' ./bin/foundry version
    run 'env -u FOUNDRY_GATES_CONF ./bin/foundry dispatch gate' \
      env -u FOUNDRY_GATES_CONF ./bin/foundry dispatch gate
    run 'FOUNDRY_GATES_CONF=/nonexistent/x.conf ./bin/foundry dispatch gate' \
      env FOUNDRY_GATES_CONF=/nonexistent/x.conf ./bin/foundry dispatch gate
  } >"$ACTUAL/guards.txt" 2>&1
}

check_dagu_dry() {
  {
    local spec
    for spec in "triage.yaml foundry=$ROOT repo=$ROOT issue=1" \
      "implement.yaml foundry=$ROOT repo=$ROOT issue=1" \
      "review.yaml foundry=$ROOT repo=$ROOT pr=1" \
      "report.yaml foundry=$ROOT repo=$ROOT"; do
      # shellcheck disable=SC2086
      set -- $spec
      local dag="$1"
      shift
      run "dagu dry dagu/$dag -- $*" dagu dry "dagu/$dag" -- "$@"
    done
  } >"$ACTUAL/dagu-dry.txt" 2>&1
}

check_doctor() {
  run './bin/foundry doctor' ./bin/foundry doctor >"$ACTUAL/doctor.txt" 2>&1 || true
}

check_dashboard() {
  local fixture="$WORK/scratch/clone"

  ./bin/foundry dashboard "$fixture" --port 7417 >"$WORK/dashboard.log" 2>&1 &
  dash_pid=$!
  local ready=0
  for _ in $(seq 1 50); do
    if curl -fsS --max-time 1 -o /dev/null http://127.0.0.1:7417/ 2>/dev/null; then
      ready=1
      break
    fi
    kill -0 "$dash_pid" 2>/dev/null || break
    sleep 0.1
  done
  if [ "$ready" != 1 ]; then
    cat "$WORK/dashboard.log" >&2
    fail_out "dashboard did not come up on 127.0.0.1:7417"
  fi

  # req METHOD PATH [DATA LABEL] — emits "METHOD path [data] -> code" and
  # the response body. Only refusal paths and read routes: never a valid
  # action on a configured target (that would spawn the CLI).
  req() {
    local method="$1" path="$2" data="${3-}"
    local code
    if [ -n "$data" ]; then
      code="$(curl -sS --max-time 5 -o "$WORK/resp" -w '%{http_code}' -X "$method" -d "$data" "http://127.0.0.1:7417$path")"
      printf '%s %s %s -> %s\n' "$method" "$path" "$data" "$code"
    else
      code="$(curl -sS --max-time 5 -o "$WORK/resp" -w '%{http_code}' -X "$method" "http://127.0.0.1:7417$path")"
      printf '%s %s -> %s\n' "$method" "$path" "$code"
    fi
    printf 'body: %s\n\n' "$(cat "$WORK/resp")"
  }

  {
    printf 'server: %s\n\n' "$(cat "$WORK/dashboard.log")"
    req GET /
    req GET /api/board
    req POST /api/board/actions/frobnicate '{"target":"sandbox-e2e/scratch#1"}'
    req POST /api/board/actions/requeue '{"target":"nobody/nothing#7"}'
    req POST /api/board/actions/requeue '{"target":"badtarget"}'
    req POST /api/board/actions/retriage 'not json'
    req GET /api/board/actions/requeue
  } >"$ACTUAL/dashboard.txt" 2>&1

  kill "$dash_pid" 2>/dev/null
  wait "$dash_pid" 2>/dev/null
  dash_pid=""
}

check_frontend() {
  local i_rc=0 b_rc=0
  cp -r "$ROOT/webui/dist" "$WORK/dist-committed"
  (cd "$ROOT/webui" &&
    pnpm install --frozen-lockfile --offline --store-dir /pnpm-store --cache-dir /pnpm-cache) \
    >"$WORK/pnpm-install.log" 2>&1 || i_rc=$?
  (cd "$ROOT/webui" && pnpm build) >"$WORK/pnpm-build.log" 2>&1 || b_rc=$?
  {
    printf '$ pnpm install --frozen-lockfile --offline [exit=%d]\n' "$i_rc"
    printf '$ pnpm build [exit=%d]\n' "$b_rc"
    if [ "$i_rc" -ne 0 ] || [ "$b_rc" -ne 0 ]; then
      printf 'dist freshness: not checked (build failed)\n'
    elif diff -r "$WORK/dist-committed" "$ROOT/webui/dist" >"$WORK/dist.diff" 2>&1; then
      printf 'dist freshness: fresh\n'
    else
      printf 'dist freshness: STALE\n'
      sed -e "s|$WORK|<WORK>|g" -e "s|$ROOT|<ROOT>|g" "$WORK/dist.diff"
    fi
  } >"$ACTUAL/frontend.txt"
  if [ "$i_rc" -ne 0 ] || [ "$b_rc" -ne 0 ]; then
    printf '--- pnpm install tail ---\n' >&2
    tail -n 25 "$WORK/pnpm-install.log" >&2
    printf '--- pnpm build tail ---\n' >&2
    tail -n 25 "$WORK/pnpm-build.log" >&2
  fi
}

# --- live pipeline ----------------------------------------------------------

run_live() {
  local target="$WORK/live-target" repo="$SANDBOX_REPO"
  local issue_n="" pr_n="" step=""

  live_fail() {
    FAIL_REASON=1
    printf '\nsandbox: LIVE run FAILED at: %s\n' "$1" >&2
    printf '  left for inspection (nothing cleaned up):\n' >&2
    printf '    repo     : %s\n' "$repo" >&2
    [ -n "$issue_n" ] && printf '    issue    : https://github.com/%s/issues/%s\n' "$repo" "$issue_n" >&2
    [ -n "$pr_n" ] && printf '    pr       : https://github.com/%s/pull/%s\n' "$repo" "$pr_n" >&2
    printf '    branch   : foundry/issue-%s\n' "$issue_n" >&2
    printf '    work dir : %s\n' "$WORK" >&2
    printf '    logs     : %s/live-*.log\n' "$WORK" >&2
    exit 1
  }

  step="clone"
  gh auth setup-git >/dev/null 2>&1 || true
  gh repo clone "$repo" "$target" >"$WORK/live-clone.log" 2>&1 || live_fail "$step (live-clone.log)"

  step="issue"
  ./bin/foundry issue "$target" "foundry sandbox: e2e live verification" \
    >"$WORK/live-issue.log" 2>&1 || live_fail "$step (live-issue.log)"
  issue_n="$(grep -oE '/issues/[0-9]+' "$WORK/live-issue.log" | tail -n1 | grep -oE '[0-9]+$')"
  [ -n "$issue_n" ] || live_fail "$step: could not parse the issue number (live-issue.log)"
  printf 'sandbox: filed issue #%s\n' "$issue_n"

  step="triage"
  ./bin/foundry triage "$target" "$issue_n" >"$WORK/live-triage.log" 2>&1 || live_fail "$step (live-triage.log)"

  step="implement (paid omp sessions)"
  ./bin/foundry implement "$target" "$issue_n" 2>&1 | tee "$WORK/live-implement.log" ||
    live_fail "$step (live-implement.log)"

  step="find draft PR"
  pr_n="$(gh pr list --repo "$repo" --head "foundry/issue-$issue_n" --state all \
    --jq '.[0].number' 2>/dev/null)" || live_fail "$step"
  [ -n "$pr_n" ] || live_fail "$step: no PR under foundry/issue-$issue_n"
  printf 'sandbox: found PR #%s\n' "$pr_n"

  step="review"
  ./bin/foundry review "$target" "$pr_n" >"$WORK/live-review.log" 2>&1 || live_fail "$step (live-review.log)"

  # --- assertions: labels / verdict / draft PR.
  step="assert issue verdict label"
  local ilabels
  ilabels="$(gh issue view "$issue_n" --repo "$repo" --json labels --jq '[.labels[].name] | join(",")')" ||
    live_fail "$step"
  case ",$ilabels," in
    *,factory:ready,* | *,factory:needs-info,* | *,factory:needs-maintainer,*) ;;
    *) live_fail "$step: no triage verdict label on #$issue_n (labels: $ilabels)" ;;
  esac

  step="assert draft PR"
  local pr_meta
  pr_meta="$(gh pr view "$pr_n" --repo "$repo" --json isDraft,labels,headRefName)" || live_fail "$step"
  printf '%s' "$pr_meta" | grep -q '"isDraft":true' || live_fail "$step: PR #$pr_n is not a draft"
  printf '%s' "$pr_meta" | grep -q '"headRefName":"foundry/issue-'"$issue_n"'"' ||
    live_fail "$step: PR #$pr_n head is not foundry/issue-$issue_n"

  step="assert review verdict label"
  printf '%s' "$pr_meta" | grep -Eq '"name":"factory-(approved|request-changes)"' ||
    live_fail "$step: PR #$pr_n carries no verdict label"

  # --- success: clean up what THIS run created.
  step="cleanup"
  git -C "$target" push -q origin --delete "foundry/issue-$issue_n" \
    >"$WORK/live-cleanup.log" 2>&1 || true
  gh issue delete "$issue_n" --repo "$repo" --yes >>"$WORK/live-cleanup.log" 2>&1 ||
    gh issue close "$issue_n" --repo "$repo" --comment "closed by the e2e sandbox run" \
      >>"$WORK/live-cleanup.log" 2>&1 || true

  cat <<EOF
sandbox: LIVE run GREEN
  issue #$issue_n  : triaged ($ilabels), implemented, reviewed, cleaned up
  PR #$pr_n        : draft, head foundry/issue-$issue_n, verdict label present,
                     branch deleted, issue removed
  work dir         : $WORK (kept for the report)
EOF
  KEEP=1
  return 0
}

# --- main -------------------------------------------------------------------

live_gate || exit $?

if [ "$LIVE" = 1 ]; then
  run_live
  exit $?
fi

assert_offline
check_build

printf 'sandbox: fixture … '
if ! "$SANDBOX/fixtures/mkrepo.sh" "$WORK/scratch" sandbox-e2e/scratch >/dev/null; then
  fail_out "fixture generation failed"
fi
printf 'sandbox: fixture ok\n'

for c in "${CHECKS[@]}"; do
  printf 'sandbox: check %-10s … ' "$c"
  if "check_${c//-/_}" >"$WORK/$c.runlog" 2>&1; then
    printf 'captured\n'
  else
    printf 'FAILED\n'
    tail -n 30 "$WORK/$c.runlog" >&2
    fail_out "check $c failed (work dir kept for inspection)"
  fi
done

if [ "$BLESS" = 1 ]; then
  mkdir -p "$EXPECTED"
  for c in "${CHECKS[@]}"; do
    # Bless the NORMALIZED output: expected files must not embed the
    # per-run work dir (or any volatile path), only placeholders.
    normalize <"$ACTUAL/$c.txt" >"$EXPECTED/$c.txt"
    printf 'sandbox: blessed expected/%s.txt\n' "$c"
  done
  exit 0
fi

overall=0
for c in "${CHECKS[@]}"; do
  if [ ! -f "$EXPECTED/$c.txt" ]; then
    printf 'sandbox: %-10s MISSING expected/%s.txt (run --bless once)\n' 'FAIL' "$c"
    overall=1
    continue
  fi
  normalize <"$ACTUAL/$c.txt" >"$WORK/$c.actual.norm"
  normalize <"$EXPECTED/$c.txt" >"$WORK/$c.expected.norm"
  if diff -u "$WORK/$c.expected.norm" "$WORK/$c.actual.norm" >"$WORK/$c.diff"; then
    printf 'sandbox: %-10s %s\n' 'PASS' "$c"
  else
    printf 'sandbox: %-10s %s\n' 'FAIL' "$c"
    sed -e "s|$WORK|<WORK>|g" "$WORK/$c.diff"
    overall=1
  fi
done

if [ "$overall" = 0 ]; then
  printf 'sandbox: all checks green (offline, zero credentials)\n'
else
  FAIL_REASON=1
  printf 'sandbox: FAILED — diffs above; work dir kept at %s\n' "$WORK"
fi
exit "$overall"

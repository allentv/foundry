#!/bin/sh
# Foundry doctor — checks the setup and prints the fix under every failure.
# Changes nothing except creating the empty .gh-empty/ scratch dir that agent
# steps point GH_CONFIG_DIR at (so sessions see no gh login).
set -u
fail=0

ok() { echo "ok   : $1"; }
bad() {
  echo "FAIL : $1"
  echo "       fix: $2"
  fail=1
}

root=$(cd "$(dirname "$0")" && pwd)
cd "$root" || exit 1
mkdir -p .gh-empty

command -v omp >/dev/null 2>&1 && ok "omp on PATH ($(command -v omp))" \
  || bad "omp on PATH" "curl -fsSL https://omp.sh/install | sh"
command -v dagu >/dev/null 2>&1 && ok "dagu on PATH ($(command -v dagu))" \
  || bad "dagu on PATH" "re-run foundry's install.sh, or install the release binary: https://docs.dagu.sh/getting-started/installation (NOT npm — it ships an incompatible v1)"
command -v gh >/dev/null 2>&1 && ok "gh on PATH" \
  || bad "gh on PATH" "install https://cli.github.com/ then run: gh auth login"
if command -v gh >/dev/null 2>&1; then
  gh auth status >/dev/null 2>&1 && ok "gh authenticated" \
    || bad "gh authenticated" "gh auth login"
fi

for f in policy/CHARTER.md policy/gates.sh gates.conf extension/index.ts \
         dagu/triage.yaml dagu/implement.yaml dagu/review.yaml dagu/report.yaml \
         dagu/rubrics/triage.md dagu/rubrics/verify.md dagu/rubrics/review.md \
         dagu/prompts/implement.md \
         scripts/claim.sh scripts/triage_decide.sh scripts/open_pr.sh \
         scripts/review_decide.sh scripts/report.sh; do
  [ -f "$f" ] && ok "exists: $f" || bad "exists: $f" "restore from git: git checkout -- $f"
done

for f in policy/gates.sh scripts/claim.sh scripts/triage_decide.sh \
         scripts/open_pr.sh scripts/review_decide.sh scripts/report.sh; do
  if [ -f "$f" ] && [ ! -x "$f" ]; then
    bad "executable: $f" "chmod +x $f"
  fi
done

if [ -f policy/CHARTER.md ]; then
  grep -q '^## Protected paths' policy/CHARTER.md && ok "charter has '## Protected paths'" \
    || bad "charter has '## Protected paths'" "restore the section — the gate fail-closes without it"
fi

if [ -n "${FOUNDRY_CHARTER:-}" ]; then
  [ -f "$FOUNDRY_CHARTER" ] && ok "FOUNDRY_CHARTER readable" \
    || bad "FOUNDRY_CHARTER=$FOUNDRY_CHARTER" "unset FOUNDRY_CHARTER or point it at policy/CHARTER.md"
else
  echo "note : FOUNDRY_CHARTER unset (charter gate inert outside workflows)"
fi

if [ "$fail" -ne 0 ]; then
  echo
  echo "doctor: problems found"
  exit 1
fi
echo
echo "doctor: all checks passed"

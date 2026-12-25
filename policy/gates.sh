#!/bin/sh
# Foundry deterministic gate.
#
# Runs every check in the gates conf and ends with exactly one verdict line
# that no agent may paraphrase:
#
#   FOUNDRY_GATE: PASS checks=<n>
#   FOUNDRY_GATE: FAIL failed=<n> checks=<n>
#   FOUNDRY_GATE: MISCONFIGURED <detail>     (exit 2 — never green)
#
# Exit codes: 0 = pass, 1 = fail, 2 = misconfigured (fail-closed: a missing
# or empty conf can never become a green run).
#
# Conf format: one check per line, `<name>=<shell command>`, run from the
# current directory. Blank lines and `#` comments are skipped.
set -u

if [ -z "${FOUNDRY_GATES_CONF:-}" ]; then
  echo "FOUNDRY_GATE: MISCONFIGURED FOUNDRY_GATES_CONF not set (path to the checks conf — kept outside the target repo, e.g. foundry/gates.conf)"
  exit 2
fi
conf="$FOUNDRY_GATES_CONF"

if [ ! -f "$conf" ]; then
  echo "FOUNDRY_GATE: MISCONFIGURED missing=$conf"
  exit 2
fi

checks=0
failed=0

while IFS= read -r line || [ -n "$line" ]; do
  case "$line" in
    '' | '#'*) continue ;;
  esac
  name="${line%%=*}"
  cmd="${line#*=}"
  if [ "$name" = "$line" ] || [ -z "$name" ] || [ -z "$cmd" ]; then
    echo "FOUNDRY_GATE: MISCONFIGURED malformed line in $conf: $line"
    exit 2
  fi
  checks=$((checks + 1))
  if sh -c "$cmd"; then
    echo "gate: $name OK"
  else
    echo "gate: $name FAIL"
    failed=$((failed + 1))
  fi
done < "$conf"

if [ "$checks" -eq 0 ]; then
  echo "FOUNDRY_GATE: MISCONFIGURED no checks in $conf"
  exit 2
fi

if [ "$failed" -gt 0 ]; then
  echo "FOUNDRY_GATE: FAIL failed=$failed checks=$checks"
  exit 1
fi

echo "FOUNDRY_GATE: PASS checks=$checks"

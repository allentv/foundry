#!/bin/sh
# Review verdict: one report comment + exactly one verdict label (old verdict
# labels removed first). The label is a recommendation; a human decides.
# env: TARGET_REPO, PR, VERDICT, SUMMARY, FINDINGS
set -u
: "${TARGET_REPO:?}" "${PR:?}" "${VERDICT:?}" "${SUMMARY:?}"

case "$VERDICT" in
  approve) label=factory-approved; color=0E8A16 ;;
  request_changes) label=factory-request-changes; color=D93F0B ;;
  *)
    echo "FOUNDRY_REVIEW: unknown verdict '$VERDICT'"
    exit 1
    ;;
esac

cd "$TARGET_REPO" || exit 1

for l in factory-approved factory-request-changes factory-close; do
  gh pr edit "$PR" --remove-label "$l" >/dev/null 2>&1 || true
done
gh label create "$label" --color "$color" --description "Foundry review verdict" --force || exit 1

{
  printf '## Foundry review: %s\n\n' "$VERDICT"
  printf '%s\n' "$SUMMARY"
  if [ -n "${FINDINGS:-}" ]; then
    printf '\n### Findings\n\n%s\n' "$FINDINGS"
  fi
} | sed 's/@/\&\#64;/g' > "${TMPDIR:-/tmp}/foundry-review-$PR.md"
gh pr comment "$PR" --body-file "${TMPDIR:-/tmp}/foundry-review-$PR.md" || exit 1
rm -f "${TMPDIR:-/tmp}/foundry-review-$PR.md"
gh pr edit "$PR" --add-label "$label" || exit 1

echo "FOUNDRY_REVIEW: pr=$PR verdict=$VERDICT"

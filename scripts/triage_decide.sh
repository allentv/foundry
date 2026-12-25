#!/bin/sh
# Triage verdict — decided HERE, in code, from the graded submission.
# The model grades; this mapping is fixed:
#   any sufficiency gap            -> needs-info
#   else reproduction != confirmed -> needs-maintainer
#   else                           -> ready
# env: TARGET_REPO, ISSUE, WHAT_NOW, WHAT_NEXT, WHERE_START, REPRODUCTION,
#      CONFIDENCE, PRIORITY, QUESTIONS, SUMMARY
set -u
: "${TARGET_REPO:?}" "${ISSUE:?}" "${WHAT_NOW:?}" "${WHAT_NEXT:?}" \
  "${WHERE_START:?}" "${REPRODUCTION:?}" "${CONFIDENCE:?}" "${PRIORITY:?}"

verdict=ready
case "${WHAT_NOW}${WHAT_NEXT}${WHERE_START}" in
  *missing* | *partial*) verdict=needs-info ;;
esac
if [ "$verdict" = ready ] && [ "$REPRODUCTION" != confirmed ]; then
  verdict=needs-maintainer
fi

cd "$TARGET_REPO" || exit 1

gh label create "factory:needs-info" --color FBCA04 --description "Waiting on reporter answers" --force || exit 1
gh label create "factory:needs-maintainer" --color D9F30B --description "Needs a maintainer decision" --force || exit 1
gh label create "factory:ready" --color 0E8A16 --description "Triaged: ready for the factory" --force || exit 1

add="factory:$verdict"
for l in factory:needs-info factory:needs-maintainer factory:ready; do
  if [ "$l" != "$add" ]; then
    gh issue edit "$ISSUE" --remove-label "$l" >/dev/null 2>&1 || true
  fi
done
gh issue edit "$ISSUE" --add-label "$add" || exit 1

# Priority: add only when the issue carries none (never overwrite a human's).
if [ "$PRIORITY" != none ]; then
  have=$(gh issue view "$ISSUE" --json labels --jq '[.labels[].name | select(startswith("priority:"))] | length') || exit 1
  if [ "$have" -eq 0 ]; then
    gh label create "priority:$PRIORITY" --color 1D76DB --description "Factory-triaged priority" --force || exit 1
    gh issue edit "$ISSUE" --add-label "priority:$PRIORITY" || exit 1
  fi
fi

# One triage report comment; neutralize @ so agent text cannot notify anyone.
{
  printf '## Foundry triage: %s\n\n' "$verdict"
  printf '**Confidence:** %s · **Reproduction:** %s · **Priority:** %s\n\n' "$CONFIDENCE" "$REPRODUCTION" "$PRIORITY"
  printf '%s\n' "$SUMMARY"
  if [ -n "${QUESTIONS:-}" ]; then
    printf '\n### Questions for the reporter\n\n%s\n' "$QUESTIONS"
  fi
} | sed 's/@/\&\#64;/g' > "${TMPDIR:-/tmp}/foundry-triage-$ISSUE.md"
gh issue comment "$ISSUE" --body-file "${TMPDIR:-/tmp}/foundry-triage-$ISSUE.md" || exit 1
rm -f "${TMPDIR:-/tmp}/foundry-triage-$ISSUE.md"

echo "FOUNDRY_TRIAGE: verdict=$verdict reproduction=$REPRODUCTION confidence=$CONFIDENCE priority=$PRIORITY"

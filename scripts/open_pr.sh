#!/bin/sh
# Handoff verdict: push the claimed branch (lease-pinned to the pre-observed
# base) and open a DRAFT PR when the verifier approved; otherwise park the
# issue for a human with the evidence attached. Never merges.
# State lives outside the target: <repo>-foundry/{worktrees,jobs}.
# env: TARGET_REPO, ISSUE, VERDICT, PROOF, REASONS
set -u
: "${TARGET_REPO:?}" "${ISSUE:?}" "${VERDICT:?}"

TARGET_REPO="${TARGET_REPO%/}"
state="$TARGET_REPO-foundry"
wt="$state/worktrees/job-$ISSUE"
branch="foundry/issue-$ISSUE"

park() {
  cd "$TARGET_REPO" || exit 1
  gh label create factory:needs-human --color D93F0B --description "Escalated: foundry run parked" --force || exit 1
  gh issue edit "$ISSUE" --add-label factory:needs-human || exit 1
  {
    printf '## Foundry parked #%s\n\n' "$ISSUE"
    printf '**Verifier verdict:** `%s`\n\n' "$VERDICT"
    printf '%s\n' "${REASONS:-}"
    if [ -n "${PROOF:-}" ]; then
      printf '\n### Proof\n\n```\n%s\n```\n' "$PROOF"
    fi
  } | sed 's/@/\&\#64;/g' > "${TMPDIR:-/tmp}/foundry-park-$ISSUE.md"
  gh issue comment "$ISSUE" --body-file "${TMPDIR:-/tmp}/foundry-park-$ISSUE.md" || exit 1
  rm -f "${TMPDIR:-/tmp}/foundry-park-$ISSUE.md"
  echo "FOUNDRY: parked #$ISSUE (verdict=$VERDICT)"
}

cd "$wt" || {
  echo "FOUNDRY: worktree $wt missing — claim #$ISSUE first."
  exit 1
}

if [ -n "$(git status --porcelain)" ]; then
  echo "FOUNDRY: worktree not clean at handoff:"
  git status --porcelain
  VERDICT="reject: dirty worktree at handoff"
  park
  exit 0
fi

if [ "$VERDICT" != approve ]; then
  park
  exit 0
fi

expected=$(cat "$state/jobs/$ISSUE.base" 2>/dev/null || true)
if [ -z "$expected" ]; then
  VERDICT="reject: missing claim record"
  park
  exit 0
fi

# Lease: refuse if the branch moved since the claim (another hand landed work).
git push --force-with-lease="refs/heads/$branch:$expected" origin "HEAD:refs/heads/$branch" || {
  echo "FOUNDRY: push refused (lease) for $branch — #$ISSUE needs a human."
  exit 1
}

cd "$TARGET_REPO" || exit 1
gh label create factory:review --color 0E8A16 --description "Awaiting human review" --force || exit 1
gh label create factory:ready --color 0E8A16 --description "Triaged: ready for the factory" --force || exit 1
gh issue edit "$ISSUE" --add-label factory:ready || exit 1
{
  printf '## Foundry draft PR for #%s\n\n' "$ISSUE"
  printf 'Verifier: `approve`. Proof:\n\n```\n%s\n```\n' "${PROOF:-}"
} | sed 's/@/\&\#64;/g' > "${TMPDIR:-/tmp}/foundry-pr-$ISSUE.md"
pr_url=$(gh pr create --draft --head "$branch" \
  --title "foundry: #$ISSUE" \
  --body-file "${TMPDIR:-/tmp}/foundry-pr-$ISSUE.md" \
  --label factory:review) || {
  rm -f "${TMPDIR:-/tmp}/foundry-pr-$ISSUE.md"
  echo "FOUNDRY: pr create failed for $branch — #$ISSUE needs a human."
  exit 1
}
rm -f "${TMPDIR:-/tmp}/foundry-pr-$ISSUE.md"
echo "FOUNDRY: draft PR $pr_url (Closes #$ISSUE)"

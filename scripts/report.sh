#!/bin/sh
# In-flight report: factory queue, review backlog, local worktrees.
# env: TARGET_REPO
set -u
: "${TARGET_REPO:?}"

cd "$TARGET_REPO" || exit 1

echo "# Foundry in-flight report — $(date -u '+%Y-%m-%d %H:%M UTC')"
echo
echo "## Issues"
for l in factory factory:needs-info factory:needs-maintainer factory:ready factory:needs-human; do
  n=$(gh issue list --label "$l" --state open --json number --jq 'length' 2>/dev/null || echo "?")
  echo "  $l: $n open"
done
echo
echo "## PRs"
for l in factory:review factory-approved factory-request-changes; do
  n=$(gh pr list --label "$l" --state open --json number --jq 'length' 2>/dev/null || echo "?")
  echo "  $l: $n open"
done
gh pr list --label factory:review --state open --json number,title,isDraft \
  --jq '.[] | "  #\(.number) \(if .isDraft then "[draft]" else "" end) \(.title)"' 2>/dev/null || true
echo
echo "## Worktrees"
git worktree list

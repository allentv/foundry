#!/bin/sh
# Claim one issue: deterministic worktree + branch; first claim wins.
# env: TARGET_REPO, ISSUE; optional FOUNDRY_BASE (default: main)
# Writes the pre-observed base sha to .foundry/jobs/<issue>.base — the
# dispatcher later pushes with --force-with-lease pinned to it, so work
# landing under us is refused instead of silently overwritten.
set -u
: "${TARGET_REPO:?}" "${ISSUE:?}"
base_ref="${FOUNDRY_BASE:-main}"

cd "$TARGET_REPO" || exit 1
branch="foundry/issue-$ISSUE"
wt=".worktrees/job-$ISSUE"
mkdir -p .foundry/jobs

ignored=1
git check-ignore -q .worktrees/probe 2>/dev/null || ignored=0
git check-ignore -q .foundry/probe 2>/dev/null || ignored=0
[ "$ignored" -eq 1 ] || echo "FOUNDRY: warn — add .worktrees/ and .foundry/ to $TARGET_REPO/.gitignore" >&2

if git show-ref --verify --quiet "refs/heads/$branch"; then
  if [ ! -d "$wt" ]; then
    echo "FOUNDRY: branch $branch exists but $wt is missing — inspect #$ISSUE before re-claiming."
    exit 1
  fi
  echo "FOUNDRY: resumed claim $branch (worktree $wt)"
  exit 0
fi

git fetch origin "$base_ref" || exit 1
sha=$(git rev-parse FETCH_HEAD) || exit 1
git worktree add -b "$branch" "$wt" "$sha" || exit 1
printf '%s\n' "$sha" > ".foundry/jobs/$ISSUE.base"
echo "FOUNDRY: claimed #$ISSUE at $sha -> $wt"

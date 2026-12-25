#!/bin/sh
# Claim one issue: worktree + branch OUTSIDE the target checkout; first claim
# wins. The target's working tree is never written to — only git's own
# worktree registry under .git/ is touched (an inherent part of
# `git worktree add`; committed files and config stay untouched).
#
# Layout (sibling state dir, derived from the target path so dagu and shell
# compute it identically):
#   <repo>-foundry/worktrees/job-<issue>   isolated worktree on foundry/issue-<n>
#   <repo>-foundry/jobs/<issue>.base       base sha pinned for the push lease
#
# env: TARGET_REPO, ISSUE; optional FOUNDRY_BASE (default: main)
set -u
: "${TARGET_REPO:?}" "${ISSUE:?}"
base_ref="${FOUNDRY_BASE:-main}"

TARGET_REPO="${TARGET_REPO%/}" # no trailing slash: state dir is a sibling
state="$TARGET_REPO-foundry"
branch="foundry/issue-$ISSUE"
wt="$state/worktrees/job-$ISSUE"

git -C "$TARGET_REPO" rev-parse --git-dir >/dev/null 2>&1 || {
  echo "FOUNDRY: $TARGET_REPO is not a git repository"
  exit 1
}
mkdir -p "$state/jobs" || exit 1

if git -C "$TARGET_REPO" show-ref --verify --quiet "refs/heads/$branch"; then
  if [ ! -d "$wt" ]; then
    echo "FOUNDRY: branch $branch exists but $wt is missing — inspect #$ISSUE before re-claiming."
    exit 1
  fi
  echo "FOUNDRY: resumed claim $branch (worktree $wt)"
  exit 0
fi

git -C "$TARGET_REPO" fetch origin "$base_ref" || exit 1
sha=$(git -C "$TARGET_REPO" rev-parse FETCH_HEAD) || exit 1
git -C "$TARGET_REPO" worktree add -b "$branch" "$wt" "$sha" || exit 1
printf '%s\n' "$sha" > "$state/jobs/$ISSUE.base" || exit 1
echo "FOUNDRY: claimed #$ISSUE at $sha -> $wt"

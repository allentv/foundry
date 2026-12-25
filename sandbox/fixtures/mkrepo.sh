#!/usr/bin/env bash
# Scratch target-repo generator for the e2e sandbox.
#
# Creates a bare origin plus a one-commit clone (the shape the walkthrough
# proved) under <dir>. The clone's origin is then rewritten to a
# GitHub-shaped https URL: the board only ever reads the remote name/URL
# (`git ls-remote --get-url` contacts nothing), so the slug resolves to
# owner/repo without any network access. The harness never creates or
# deletes a GitHub repository — this is a local fixture only.
#
# Usage: mkrepo.sh <dir> [owner/repo]
set -eu

dir="${1:?usage: mkrepo.sh <dir> [owner/repo]}"
slug="${2:-sandbox-e2e/scratch}"

export GIT_AUTHOR_NAME=sandbox
GIT_AUTHOR_EMAIL=sandbox@example.invalid
export GIT_AUTHOR_EMAIL
GIT_COMMITTER_NAME=$GIT_AUTHOR_NAME
GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL
export GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL

rm -rf "$dir"
mkdir -p "$dir"
git init -q -b main --bare "$dir/origin.git"
git init -q -b main "$dir/clone"
git -C "$dir/clone" remote add origin "$dir/origin.git"
printf 'scratch target repo for the foundry e2e sandbox\n' >"$dir/clone/README.md"
git -C "$dir/clone" add README.md
git -C "$dir/clone" commit -qm "scratch: one commit"
git -C "$dir/clone" push -q origin HEAD:main
git -C "$dir/clone" remote set-url origin "https://github.com/${slug}.git"

printf '%s\n' "$dir/clone"

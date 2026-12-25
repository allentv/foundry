# work-claims Specification

## Purpose

Turns an issued task into an isolated git worktree with a lease-pinned branch
while guaranteeing the target checkout's working tree is never written to.

## Requirements

### Requirement: State lives outside the target checkout

Claims MUST keep all factory state in a sibling directory derived from the
target path (`<repo>-foundry/`, with any trailing slash on the target path
normalized away): worktrees at `worktrees/job-<issue>` and the lease record at
`jobs/<issue>.base`. The claim MUST NOT create, modify, or delete any file in
the target's working tree, `.gitignore`, or local git config.

#### Scenario: Target working tree is byte-identical after a claim

- **WHEN** a claim runs against a clean clone
- **THEN** the set of paths outside `.git`, `git status --porcelain`, and
  `git diff HEAD` are identical before and after, and no foundry keys appear
  in `git config --local --list`

### Requirement: First claim creates worktree and lease pin

For an unclaimed issue the claim SHALL fetch `FOUNDRY_BASE` (default `main`)
from `origin`, create branch `foundry/issue-<issue>` at the fetched tip in the
sibling worktree, record that tip SHA in `jobs/<issue>.base`, and print a
`FOUNDRY: claimed #<issue> at <sha> -> <worktree>` line.

#### Scenario: Fresh issue claimed

- **WHEN** `claim` runs for an issue with no existing branch
- **THEN** the worktree exists at the sibling path checked out on
  `foundry/issue-<issue>`, and the base file contains the fetched tip SHA

### Requirement: Existing claims resume or refuse safely

If branch `foundry/issue-<issue>` already exists with its worktree directory
present, the claim SHALL report the resume and exit 0 without modifying
anything. If the branch exists but the worktree directory is missing, the
claim MUST refuse with an inspection message and exit non-zero.

#### Scenario: Resume after an interrupted run

- **WHEN** `claim` runs again for an already-claimed issue with its worktree intact
- **THEN** it prints a `FOUNDRY: resumed claim` line and exits 0

#### Scenario: Branch without worktree

- **WHEN** `claim` runs for an issue whose branch exists but worktree directory does not
- **THEN** it prints a refusal naming the branch and path and exits non-zero

### Requirement: Non-repository target is rejected

When the target path is not a git repository, the claim MUST fail with a
clear error and exit non-zero before creating any state directory content
beyond what it needs to report the failure.

#### Scenario: Path is not a git repo

- **WHEN** `claim` runs with `TARGET_REPO` pointing at a non-git directory
- **THEN** it prints `FOUNDRY: <path> is not a git repository` and exits non-zero

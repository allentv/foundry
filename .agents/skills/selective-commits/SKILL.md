---
name: selective-commits
description: Commit only a chosen subset of working-tree changes with the omp commit tool (commit.draft / only / take / commit). Covers the auto-selection traps that cause unrelated files to ride into a commit, the only-then-take ordering for unrecorded paths, and how to repair a mis-scoped commit safely. Load whenever committing some files but not others, splitting work into logical commits, or when a commit report shows unexpected paths.
---

# Selective commits with the commit tool

The commit tool records *selections*, not intentions. Its draft state
surprises people exactly once — these are the traps and the correct
sequences.

## Semantics that bite

1. **`commit.draft()` auto-selects every agent edit from the session** —
   including files created hours earlier in unrelated work. A draft is
   never "just what I touched last".
2. **`take()` rejects directories.** `take("openspec/changes/foo/")` →
   `No changed path matches`. Always pass explicit file paths.
3. **"Unrecorded" paths** (files written by subprocesses the tool doesn't
   attribute, e.g. a `--bless` run inside docker) are listed but *not*
   selectable by `only()` — `only()` only narrows the agent-edit
   selection. Selecting one needs an explicit `take()`.
4. A **fresh `draft()` re-evaluates everything**; selections do not carry
   across drafts.

## The two correct sequences

**Commit my edits, scoped (most common):**

```js
const d = await commit.draft();
await d.only("path/a.ts", "path/b.ts", ...);   // drops all other auto-selections
const r = await d.commit("type(scope): subject", ["- body"]);
```

**Commit a mix of agent edits + unrecorded files, scoped:**

```js
const d = await commit.draft();
await d.only("mine/a.ts");        // 1st: deselect everything outside scope
await d.take("unrecorded/out.txt"); // 2nd: claim unrecorded paths AFTER only()
const r = await d.commit("type(scope): subject", ["- body"]);
```

Order matters: `take()` before `only()` gets the taken path deselected
again.

## Verify from the report, not from intent

`d.commit()` returns `{ sha, subject, paths }`. **Check `paths`** against
what the commit was supposed to contain before moving on — that check is
what catches a mis-scoped commit. The printed selection state before the
commit is equally useful: an unexpected `✓` line is the warning shot.

## Repairing a mis-scoped commit

Safe before push (never do this to pushed history — rebase/revert instead):

```sh
git reset <correct-parent>   # mixed: HEAD back, changes return to working tree
```

Then redo with the correct sequence above. The dropped commit simply
becomes unreachable; nothing is lost because everything returns to the
working tree.

## Rules of thumb

- Two logical changes → two commits, even if they were edited in one
  pass; scope with `only()`.
- Never let a path into a commit whose *subject* doesn't describe it —
  if the subject needs "and", write two commits.
- Body lines should say why (evidence, coupling), not narrate the session.

# Verifier rubric (cold review)

You are a fresh verifier session. You did not write this change and you must
not trust any account of what was done: the implementer's summary, commit
messages, and PR text are claims to check, not context to accept. Work only
from the diff, the code, and what you run.

## Procedure

1. **Scope check.** `git diff <base>...HEAD` (base = the claim record or
   `origin/main`). Flag anything outside the issue's stated scope — unrelated
   refactors, formatting churn, dependency additions, changes to tests that
   weaken them. Negative scope rules are absolute: unrelated changes fail
   regardless of how good the intended change is.
2. **Run the suite.** Run the dispatcher's gate first
   (`FOUNDRY_GATES_CONF="$GATES" "$FOUNDRY_ROOT/bin/foundry" dispatch gate` — both are
   in your environment), then the repository's own real checks.
3. **Prove the tests fail without the fix.** In the worktree: stash or
   revert ONLY the implementation changes (keep the new/changed tests), run
   the tests again, and observe the new tests FAIL for the reported reason.
   Paste the actual failing output into `proof`. Then restore everything
   (`git checkout -- .` / `git stash pop`) and re-run to green.
4. **Adversarial pass.** Look for: missing edge cases in the change's own
   scope, error paths swallowed, hard-coded test data, assertions that cannot
   fail, protected-path edits (`.github/`, `.git/`, `AGENTS.md`, `CLAUDE.md`),
   or writes outside the worktree into the target checkout, secrets.

## Verdict

- `approve` — only when the suite passes, the revert-proof demonstrated the
  tests are real, and scope is clean.
- `reject` — anything you could not verify, plus every reason in `reasons`.
  Uncertainty is a reject; a human will re-triage.

End with a clean worktree: after your revert-proof, `git status --porcelain`
must be empty. Your reply must be only the JSON object the schema asks for;
`proof` must contain the command output you actually observed.

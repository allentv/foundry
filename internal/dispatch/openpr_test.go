package dispatch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeClaimState creates the target checkout plus the sibling claim state
// (worktree, and optionally the lease record) and returns the worktree path.
func makeClaimState(t *testing.T, target, issue, base string) string {
	t.Helper()
	state := target + "-foundry"
	wt := filepath.Join(state, "worktrees", "job-"+issue)
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if base != "" {
		if err := os.MkdirAll(filepath.Join(state, "jobs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "jobs", issue+".base"), []byte(base+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return wt
}

func setOpenPREnv(t *testing.T, target, issue, verdict, reasons, proof string) {
	t.Setenv("TARGET_REPO", target)
	t.Setenv("ISSUE", issue)
	t.Setenv("VERDICT", verdict)
	t.Setenv("REASONS", reasons)
	t.Setenv("PROOF", proof)
}

func countGitPush(calls []call) int {
	return countWhere(calls, func(c call) bool {
		return c.name == "git" && len(c.args) > 0 && c.args[0] == "push"
	})
}

func countGHCalls(calls []call) int {
	return countWhere(calls, func(c call) bool { return c.name == "gh" })
}

// Task 1.5 / spec: work-handoff — approve + clean worktree pushes the
// claimed branch pinned to the recorded base SHA and opens a draft PR
// labeled factory:review; the issue gets factory:ready and the PR body
// carries the verifier's proof.
func TestOpenPRApproveOpensLeasePinnedDraftPR(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	wt := makeClaimState(t, target, "42", "BASESHA123")
	branch := "foundry/issue-42"
	setOpenPREnv(t, target, "42", "approve", "", "verified by @alice\nall gates green")

	calls := swapSeam(t, nil, func(c call) (string, error) {
		if c.name == "gh" && c.args[0] == "pr" {
			return "https://example.test/pr/9", nil
		}
		return "", nil
	})

	out, code := runCmd(t, "open-pr")
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %q", code, out)
	}
	want := "FOUNDRY: draft PR https://example.test/pr/9 (Closes #42)\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 6 {
		t.Fatalf("recorded %d calls, want 6: %+v", len(*calls), *calls)
	}
	wantCall(t, (*calls)[0], "capture", wt, "git", "status", "--porcelain")
	wantCall(t, (*calls)[1], "exec", wt, "git", "push",
		"--force-with-lease=refs/heads/foundry/issue-42:BASESHA123",
		"origin", "HEAD:refs/heads/foundry/issue-42")
	wantCall(t, (*calls)[2], "exec", target, "gh", "label", "create", "factory:review",
		"--color", "0E8A16", "--description", "Awaiting human review", "--force")
	wantCall(t, (*calls)[3], "exec", target, "gh", "label", "create", "factory:ready",
		"--color", "0E8A16", "--description", "Triaged: ready for the factory", "--force")
	wantCall(t, (*calls)[4], "exec", target, "gh", "issue", "edit", "42", "--add-label", "factory:ready")
	wantBody := "## Foundry draft PR for #42\n\nVerifier: `approve`. Proof:\n\n```\n" +
		"verified by &#64;alice\nall gates green\n```\n"
	wantCall(t, (*calls)[5], "capture", target, "gh", "pr", "create", "--draft",
		"--head", branch, "--title", "foundry: #42",
		"--body", wantBody, "--label", "factory:review")
	if body := (*calls)[5].args[7]; strings.Contains(body, "@") {
		t.Errorf("PR body still contains a raw @: %q", body)
	}
}

// Spec: work-handoff, "Verifier rejects" — park with evidence: label, one
// comment carrying verdict/reasons/proof, nothing pushed, no PR, exit 0.
func TestOpenPRRejectParksWithEvidence(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	wt := makeClaimState(t, target, "42", "BASESHA123")
	setOpenPREnv(t, target, "42", "reject", "could not verify the fix", "log output")

	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "open-pr")
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stdout = %q", code, out)
	}
	want := "FOUNDRY: parked #42 (verdict=reject)\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 4 {
		t.Fatalf("recorded %d calls, want 4 (status + park): %+v", len(*calls), *calls)
	}
	wantCall(t, (*calls)[0], "capture", wt, "git", "status", "--porcelain")
	wantCall(t, (*calls)[1], "exec", target, "gh", "label", "create", "factory:needs-human",
		"--color", "D93F0B", "--description", "Escalated: foundry run parked", "--force")
	wantCall(t, (*calls)[2], "exec", target, "gh", "issue", "edit", "42", "--add-label", "factory:needs-human")
	wantBody := "## Foundry parked #42\n\n" +
		"**Verifier verdict:** `reject`\n\n" +
		"could not verify the fix\n\n" +
		"### Proof\n\n```\nlog output\n```\n"
	wantCall(t, (*calls)[3], "exec", target, "gh", "issue", "comment", "42", "--body", wantBody)
	if body := (*calls)[3].args[4]; strings.Contains(body, "@") {
		t.Errorf("park comment still contains a raw @: %q", body)
	}
	if countGitPush(*calls) != 0 {
		t.Errorf("park path pushed the branch")
	}
	if countWhere(*calls, func(c call) bool { return c.args[0] == "pr" }) != 0 {
		t.Errorf("park path opened a PR")
	}
}

// Spec: work-handoff, "Dirty worktree at handoff" — even an approve verdict
// parks when git status --porcelain is non-empty, and nothing is pushed.
func TestOpenPRDirtyWorktreeParks(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	wt := makeClaimState(t, target, "42", "BASESHA123")
	setOpenPREnv(t, target, "42", "approve", "", "")

	calls := swapSeam(t, nil, func(c call) (string, error) {
		if c.name == "git" {
			return " M stray.txt", nil
		}
		return "", nil
	})

	out, code := runCmd(t, "open-pr")
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stdout = %q", code, out)
	}
	want := "FOUNDRY: worktree not clean at handoff:\n" +
		" M stray.txt\n" +
		"FOUNDRY: parked #42 (verdict=reject: dirty worktree at handoff)\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 4 {
		t.Fatalf("recorded %d calls, want 4 (status + park): %+v", len(*calls), *calls)
	}
	wantCall(t, (*calls)[0], "capture", wt, "git", "status", "--porcelain")
	if countGitPush(*calls) != 0 {
		t.Errorf("dirty worktree pushed the branch")
	}
	if countWhere(*calls, func(c call) bool { return hasArg(c.args, "factory:needs-human") }) != 2 {
		t.Errorf("dirty worktree did not park with factory:needs-human: %+v", *calls)
	}
}

// Spec: work-handoff, "missing claim record MUST park" — an approve verdict
// without a lease file parks instead of pushing.
func TestOpenPRMissingClaimParks(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	wt := makeClaimState(t, target, "42", "") // no jobs/42.base
	setOpenPREnv(t, target, "42", "approve", "no lease to honor", "")

	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "open-pr")
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stdout = %q", code, out)
	}
	want := "FOUNDRY: parked #42 (verdict=reject: missing claim record)\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 4 {
		t.Fatalf("recorded %d calls, want 4 (status + park): %+v", len(*calls), *calls)
	}
	wantCall(t, (*calls)[0], "capture", wt, "git", "status", "--porcelain")
	if countGitPush(*calls) != 0 {
		t.Errorf("missing claim record still pushed the branch")
	}
	cmIdx := indexWhere(*calls, func(c call) bool {
		return c.args[0] == "issue" && c.args[1] == "comment"
	})
	if cmIdx < 0 {
		t.Fatalf("no evidence comment recorded: %+v", *calls)
	}
	if body := (*calls)[cmIdx].args[4]; !strings.Contains(body, "`reject: missing claim record`") {
		t.Errorf("park comment body = %q, want the missing-claim verdict", body)
	}
}

// Spec: work-handoff, "Lease refusal is a hard failure" — refused push exits
// non-zero with no parking and no PR, leaving the run visibly red.
func TestOpenPRLeaseRefusalIsHardFailure(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	wt := makeClaimState(t, target, "42", "BASESHA123")
	setOpenPREnv(t, target, "42", "approve", "", "proof")

	calls := swapSeam(t, func(c call) int {
		if c.name == "git" && len(c.args) > 0 && c.args[0] == "push" {
			return 1 // lease refused: branch moved since claim
		}
		return 0
	}, nil)

	out, code := runCmd(t, "open-pr")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FOUNDRY: push refused (lease) for foundry/issue-42 — #42 needs a human.\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 2 {
		t.Fatalf("recorded %d calls, want 2 (status + push): %+v", len(*calls), *calls)
	}
	wantCall(t, (*calls)[1], "exec", wt, "git", "push",
		"--force-with-lease=refs/heads/foundry/issue-42:BASESHA123",
		"origin", "HEAD:refs/heads/foundry/issue-42")
	if n := countGHCalls(*calls); n != 0 {
		t.Errorf("lease refusal still made %d gh calls (parked or opened something)", n)
	}
}

// Shell oracle: a claim whose worktree directory is missing fails with an
// inspection message before touching git or gh.
func TestOpenPRMissingWorktreeFails(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(target+"-foundry", "worktrees", "job-42")
	setOpenPREnv(t, target, "42", "approve", "", "")

	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "open-pr")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FOUNDRY: worktree " + wt + " missing — claim #42 first.\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 0 {
		t.Errorf("missing worktree still made %d calls: %+v", len(*calls), *calls)
	}
}

// Shell oracle: a failed gh pr create is a hard failure with an explicit
// human-escalation line.
func TestOpenPRPrCreateFailureIsHardFailure(t *testing.T) {
	target := filepath.Join(t.TempDir(), "repo")
	makeClaimState(t, target, "42", "BASESHA123")
	setOpenPREnv(t, target, "42", "approve", "", "proof")

	calls := swapSeam(t, nil, func(c call) (string, error) {
		if c.name == "gh" && c.args[0] == "pr" && c.args[1] == "create" {
			return "", errors.New("gh: api down")
		}
		return "", nil
	})

	out, code := runCmd(t, "open-pr")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FOUNDRY: pr create failed for foundry/issue-42 — #42 needs a human.\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 6 {
		t.Errorf("recorded %d calls, want 6: %+v", len(*calls), *calls)
	}
}

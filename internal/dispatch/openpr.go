package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

func init() { register("open-pr", runOpenPR) }

// runOpenPR converts the verifier verdict into GitHub state through fixed
// code paths: approve + clean worktree pushes the claimed branch with a
// lease pin and opens a draft PR; anything else parks the issue with the
// evidence attached; a refused lease is a hard failure. Nothing ever
// merges (spec: work-handoff).
func runOpenPR(_ []string) int {
	target := trimRepo(execx.RequireEnv("TARGET_REPO"))
	issue := execx.RequireEnv("ISSUE")
	verdict := execx.RequireEnv("VERDICT")
	reasons := execx.EnvOr("REASONS", "")
	proof := execx.EnvOr("PROOF", "")
	// RECEIPT is optional and approve-path only: the park comment never
	// carries it (spec: work-handoff, "Draft PR carries the requirements
	// receipt").
	receipt := execx.EnvOr("RECEIPT", "")

	state := target + "-foundry"
	wt := filepath.Join(state, "worktrees", "job-"+issue)
	branch := "foundry/issue-" + issue

	// Park: label + one evidence comment, push nothing, open nothing, exit 0.
	park := func(v string) int {
		if !isDir(target) {
			return 1
		}
		if execx.ExecInherit(target, "gh", "label", "create", "factory:needs-human",
			"--color", "D93F0B", "--description", "Escalated: foundry run parked", "--force") != 0 {
			return 1
		}
		if execx.ExecInherit(target, "gh", "issue", "edit", issue, "--add-label", "factory:needs-human") != 0 {
			return 1
		}
		var b strings.Builder
		fmt.Fprintf(&b, "## Foundry parked #%s\n\n", issue)
		fmt.Fprintf(&b, "**Verifier verdict:** `%s`\n\n", v)
		fmt.Fprintf(&b, "%s\n", reasons)
		if proof != "" {
			fmt.Fprintf(&b, "\n### Proof\n\n```\n%s\n```\n", proof)
		}
		if execx.ExecInherit(target, "gh", "issue", "comment", issue, "--body", neutralizeAt(b.String())) != 0 {
			return 1
		}
		fmt.Printf("FOUNDRY: parked #%s (verdict=%s)\n", issue, v)
		return 0
	}

	if !isDir(wt) {
		fmt.Printf("FOUNDRY: worktree %s missing — claim #%s first.\n", wt, issue)
		return 1
	}

	status, _ := execx.Capture(wt, "git", "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		fmt.Println("FOUNDRY: worktree not clean at handoff:")
		fmt.Println(status)
		return park("reject: dirty worktree at handoff")
	}

	if verdict != "approve" {
		return park(verdict)
	}

	expected := ""
	if data, err := os.ReadFile(filepath.Join(state, "jobs", issue+".base")); err == nil {
		expected = strings.TrimRight(string(data), "\n")
	}
	if expected == "" {
		return park("reject: missing claim record")
	}

	// Lease: refuse if the branch moved since the claim (another hand landed
	// work). Refusal is a hard failure — no parking, no PR, run stays red.
	lease := "refs/heads/" + branch + ":" + expected
	if execx.ExecInherit(wt, "git", "push", "--force-with-lease="+lease,
		"origin", "HEAD:refs/heads/"+branch) != 0 {
		fmt.Printf("FOUNDRY: push refused (lease) for %s — #%s needs a human.\n", branch, issue)
		return 1
	}

	if !isDir(target) {
		return 1
	}
	if execx.ExecInherit(target, "gh", "label", "create", "factory:review",
		"--color", "0E8A16", "--description", "Awaiting human review", "--force") != 0 {
		return 1
	}
	if execx.ExecInherit(target, "gh", "label", "create", "factory:ready",
		"--color", "0E8A16", "--description", "Triaged: ready for the factory", "--force") != 0 {
		return 1
	}
	if execx.ExecInherit(target, "gh", "issue", "edit", issue, "--add-label", "factory:ready") != 0 {
		return 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## Foundry draft PR for #%s\n\n", issue)
	fmt.Fprintf(&b, "Verifier: `approve`. Proof:\n\n```\n%s\n```\n", proof)
	if r := strings.TrimSpace(receipt); r != "" {
		fmt.Fprintf(&b, "\n### Requirements receipt\n\n%s\n", r)
	}

	prURL, err := execx.Capture(target, "gh", "pr", "create", "--draft", "--head", branch,
		"--title", "foundry: #"+issue, "--body", neutralizeAt(b.String()), "--label", "factory:review")
	if err != nil {
		fmt.Printf("FOUNDRY: pr create failed for %s — #%s needs a human.\n", branch, issue)
		return 1
	}
	fmt.Printf("FOUNDRY: draft PR %s (Closes #%s)\n", prURL, issue)
	return 0
}

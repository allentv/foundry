package dispatch

import (
	"fmt"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

func init() { register("review-decide", runReview) }

// runReview turns a cold-review verdict into exactly one PR verdict label
// plus one report comment. The label is a recommendation: the command never
// approves, requests changes, or merges in GitHub's sense (spec: work-handoff).
func runReview(_ []string) int {
	target := execx.RequireEnv("TARGET_REPO")
	pr := execx.RequireEnv("PR")
	verdict := execx.RequireEnv("VERDICT")
	summary := execx.RequireEnv("SUMMARY")
	findings := execx.EnvOr("FINDINGS", "")

	var label, color string
	switch verdict {
	case "approve":
		label, color = "factory-approved", "0E8A16"
	case "request_changes":
		label, color = "factory-request-changes", "D93F0B"
	default:
		fmt.Printf("FOUNDRY_REVIEW: unknown verdict '%s'\n", verdict)
		return 1
	}

	if !isDir(target) {
		return 1
	}

	// Clear every prior verdict label first, so exactly one remains.
	for _, l := range []string{"factory-approved", "factory-request-changes", "factory-close"} {
		// Removal of an absent label fails; that is expected here.
		_, _ = execx.Capture(target, "gh", "pr", "edit", pr, "--remove-label", l)
	}
	if execx.ExecInherit(target, "gh", "label", "create", label,
		"--color", color, "--description", "Foundry review verdict", "--force") != 0 {
		return 1
	}

	// One report comment; every @ neutralized so no one gets notified.
	var b strings.Builder
	fmt.Fprintf(&b, "## Foundry review: %s\n\n", verdict)
	fmt.Fprintf(&b, "%s\n", summary)
	if findings != "" {
		fmt.Fprintf(&b, "\n### Findings\n\n%s\n", findings)
	}
	if execx.ExecInherit(target, "gh", "pr", "comment", pr, "--body", neutralizeAt(b.String())) != 0 {
		return 1
	}
	if execx.ExecInherit(target, "gh", "pr", "edit", pr, "--add-label", label) != 0 {
		return 1
	}

	fmt.Printf("FOUNDRY_REVIEW: pr=%s verdict=%s\n", pr, verdict)
	return 0
}

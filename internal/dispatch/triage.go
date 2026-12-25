package dispatch

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

func init() { register("triage-decide", runTriage) }

// runTriage computes the verdict in fixed code from the graded submission
// and turns it into GitHub state: exactly one verdict label, a priority
// label only when the issue carries none, and one safe report comment
// (spec: triage-verdicts).
func runTriage(_ []string) int {
	target := execx.RequireEnv("TARGET_REPO")
	issue := execx.RequireEnv("ISSUE")
	whatNow := execx.RequireEnv("WHAT_NOW")
	whatNext := execx.RequireEnv("WHAT_NEXT")
	whereStart := execx.RequireEnv("WHERE_START")
	reproduction := execx.RequireEnv("REPRODUCTION")
	confidence := execx.RequireEnv("CONFIDENCE")
	priority := execx.RequireEnv("PRIORITY")
	questions := execx.EnvOr("QUESTIONS", "")
	summary := execx.EnvOr("SUMMARY", "")

	// Fixed mapping: any sufficiency gap wins; else unconfirmed reproduction
	// needs a maintainer; else ready.
	verdict := "ready"
	if s := whatNow + whatNext + whereStart; strings.Contains(s, "missing") || strings.Contains(s, "partial") {
		verdict = "needs-info"
	} else if reproduction != "confirmed" {
		verdict = "needs-maintainer"
	}

	if !isDir(target) {
		return 1
	}

	// The three verdict labels exist idempotently on the repository.
	for _, create := range []struct{ name, color, desc string }{
		{"factory:needs-info", "FBCA04", "Waiting on reporter answers"},
		{"factory:needs-maintainer", "D9F30B", "Needs a maintainer decision"},
		{"factory:ready", "0E8A16", "Triaged: ready for the factory"},
	} {
		if execx.ExecInherit(target, "gh", "label", "create", create.name,
			"--color", create.color, "--description", create.desc, "--force") != 0 {
			return 1
		}
	}

	// Exactly one verdict label: drop the two others, then apply the chosen.
	add := "factory:" + verdict
	for _, l := range []string{"factory:needs-info", "factory:needs-maintainer", "factory:ready"} {
		if l != add {
			// Removal of an absent label fails; that is expected here.
			_, _ = execx.Capture(target, "gh", "issue", "edit", issue, "--remove-label", l)
		}
	}
	if execx.ExecInherit(target, "gh", "issue", "edit", issue, "--add-label", add) != 0 {
		return 1
	}

	// Priority: add only when the issue carries none (never override a human).
	if priority != "none" {
		have, err := execx.Capture(target, "gh", "issue", "view", issue, "--json", "labels",
			"--jq", `[.labels[].name | select(startswith("priority:"))] | length`)
		if err != nil {
			return 1
		}
		if n, convErr := strconv.Atoi(strings.TrimSpace(have)); convErr == nil && n == 0 {
			if execx.ExecInherit(target, "gh", "label", "create", "priority:"+priority,
				"--color", "1D76DB", "--description", "Factory-triaged priority", "--force") != 0 {
				return 1
			}
			if execx.ExecInherit(target, "gh", "issue", "edit", issue, "--add-label", "priority:"+priority) != 0 {
				return 1
			}
		}
	}

	// One report comment; every @ neutralized so no one gets notified.
	var b strings.Builder
	fmt.Fprintf(&b, "## Foundry triage: %s\n\n", verdict)
	fmt.Fprintf(&b, "**Confidence:** %s · **Reproduction:** %s · **Priority:** %s\n\n",
		confidence, reproduction, priority)
	fmt.Fprintf(&b, "%s\n", summary)
	if questions != "" {
		fmt.Fprintf(&b, "\n### Questions for the reporter\n\n%s\n", questions)
	}
	if execx.ExecInherit(target, "gh", "issue", "comment", issue, "--body", neutralizeAt(b.String())) != 0 {
		return 1
	}

	fmt.Printf("FOUNDRY_TRIAGE: verdict=%s reproduction=%s confidence=%s priority=%s\n",
		verdict, reproduction, confidence, priority)
	return 0
}

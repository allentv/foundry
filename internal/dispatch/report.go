package dispatch

import (
	"fmt"

	"github.com/allentv/foundry/internal/execx"
)

func init() { register("report", runReport) }

// runReport prints the in-flight factory state: open issues per queue
// label, open PRs per review label, the draft review backlog, and the
// local worktrees (spec: none — smoke-tested coverage).
func runReport(_ []string) int {
	target := execx.RequireEnv("TARGET_REPO")
	if !isDir(target) {
		return 1
	}

	date, _ := execx.Capture(target, "date", "-u", "+%Y-%m-%d %H:%M UTC")
	fmt.Printf("# Foundry in-flight report — %s\n", date)
	fmt.Println()

	fmt.Println("## Issues")
	for _, l := range []string{"factory", "factory:needs-info", "factory:needs-maintainer", "factory:ready", "factory:needs-human"} {
		fmt.Printf("  %s: %s open\n", l, ghCount(target, "issue", l))
	}

	fmt.Println()
	fmt.Println("## PRs")
	for _, l := range []string{"factory:review", "factory-approved", "factory-request-changes"} {
		fmt.Printf("  %s: %s open\n", l, ghCount(target, "pr", l))
	}
	if out, err := execx.Capture(target, "gh", "pr", "list", "--label", "factory:review",
		"--state", "open", "--json", "number,title,isDraft",
		"--jq", `.[] | "  #\(.number) \(if .isDraft then "[draft]" else "" end) \(.title)"`); err == nil && out != "" {
		fmt.Println(out)
	}

	fmt.Println()
	fmt.Println("## Worktrees")
	if out, err := execx.Capture(target, "git", "worktree", "list"); err == nil && out != "" {
		fmt.Println(out)
	}
	return 0
}

// ghCount returns the open-issue/open-PR count for a label, or "?" when gh
// cannot answer (shell oracle: `… || echo "?"`).
func ghCount(target, kind, label string) string {
	out, err := execx.Capture(target, "gh", kind, "list", "--label", label,
		"--state", "open", "--json", "number", "--jq", "length")
	if err != nil {
		return "?"
	}
	return out
}

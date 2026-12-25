package dispatch

import (
	"errors"
	"path/filepath"
	"testing"
)

// Task 1.7 — smoke test: the label/worktree sections render from fake
// gh/git output, including the "?" fallback for an unreachable count and
// the draft-detail line for the review backlog.
func TestReportRendersSectionsFromFakeOutput(t *testing.T) {
	target := t.TempDir()
	t.Setenv("TARGET_REPO", target)

	counts := map[string]string{
		"factory:needs-info":       "1",
		"factory:needs-maintainer": "0",
		"factory:ready":            "3",
		"factory:needs-human":      "4",
		"factory:review":           "5",
		"factory-approved":         "6",
		"factory-request-changes":  "7",
	}
	calls := swapSeam(t, nil, func(c call) (string, error) {
		switch c.name {
		case "date":
			return "2026-12-25 10:00 UTC", nil
		case "git":
			return "/work/repo  abc1234\n/work/repo-foundry/worktrees/job-42  def5678", nil
		}
		if flagValue(c.args, "--json") == "number,title,isDraft" {
			return "  #7 [draft] foundry: #42", nil
		}
		label := flagValue(c.args, "--label")
		if label == "factory" {
			return "", errors.New("gh is down")
		}
		n, ok := counts[label]
		if !ok {
			return "", errors.New("unexpected gh call: " + label)
		}
		return n, nil
	})

	out, code := runCmd(t, "report")
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %q", code, out)
	}
	want := "# Foundry in-flight report — 2026-12-25 10:00 UTC\n" +
		"\n" +
		"## Issues\n" +
		"  factory: ? open\n" +
		"  factory:needs-info: 1 open\n" +
		"  factory:needs-maintainer: 0 open\n" +
		"  factory:ready: 3 open\n" +
		"  factory:needs-human: 4 open\n" +
		"\n" +
		"## PRs\n" +
		"  factory:review: 5 open\n" +
		"  factory-approved: 6 open\n" +
		"  factory-request-changes: 7 open\n" +
		"  #7 [draft] foundry: #42\n" +
		"\n" +
		"## Worktrees\n" +
		"/work/repo  abc1234\n" +
		"/work/repo-foundry/worktrees/job-42  def5678\n"
	if out != want {
		t.Errorf("stdout =\n%q\nwant\n%q", out, want)
	}

	if len(*calls) != 11 {
		t.Fatalf("recorded %d calls, want 11: %+v", len(*calls), *calls)
	}
	wantCall(t, (*calls)[0], "capture", target, "date", "-u", "+%Y-%m-%d %H:%M UTC")
	wantCall(t, (*calls)[1], "capture", target, "gh", "issue", "list",
		"--label", "factory", "--state", "open", "--json", "number", "--jq", "length")
	wantCall(t, (*calls)[9], "capture", target, "gh", "pr", "list",
		"--label", "factory:review", "--state", "open", "--json", "number,title,isDraft",
		"--jq", `.[] | "  #\(.number) \(if .isDraft then "[draft]" else "" end) \(.title)"`)
	wantCall(t, (*calls)[10], "capture", target, "git", "worktree", "list")
}

// Shell oracle: `cd "$TARGET_REPO" || exit 1` — a missing target directory
// fails silently with exit 1 and runs nothing.
func TestReportMissingTargetDirFails(t *testing.T) {
	t.Setenv("TARGET_REPO", filepath.Join(t.TempDir(), "absent"))
	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "report")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty", out)
	}
	if len(*calls) != 0 {
		t.Errorf("report ran %d commands against a missing directory: %+v", len(*calls), *calls)
	}
}

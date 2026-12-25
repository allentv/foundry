package dispatch

import (
	"strings"
	"testing"
)

func setReviewEnv(t *testing.T, target, pr, verdict, summary, findings string) {
	t.Setenv("TARGET_REPO", target)
	t.Setenv("PR", pr)
	t.Setenv("VERDICT", verdict)
	t.Setenv("SUMMARY", summary)
	t.Setenv("FINDINGS", findings)
}

// Task 1.6 / spec: work-handoff — a review verdict clears every prior
// verdict label, applies exactly the new one, and posts exactly one report
// comment with @ neutralized. The label is a recommendation; the command
// never approves or merges in GitHub's sense (no such argv exists).
func TestReviewVerdictReplacesLabelAndPostsOneComment(t *testing.T) {
	cases := []struct {
		verdict, label, color, findings, wantBody string
	}{
		{"approve", "factory-approved", "0E8A16", "",
			"## Foundry review: approve\n\nSolid work by &#64;dev, one nit\n"},
		{"request_changes", "factory-request-changes", "D93F0B", "1. typo in line 10",
			"## Foundry review: request_changes\n\nSolid work by &#64;dev, one nit\n\n### Findings\n\n1. typo in line 10\n"},
	}
	for _, tc := range cases {
		t.Run(tc.verdict, func(t *testing.T) {
			target := t.TempDir()
			setReviewEnv(t, target, "9", tc.verdict, "Solid work by @dev, one nit", tc.findings)
			calls := swapSeam(t, nil, nil)

			out, code := runCmd(t, "review-decide")
			if code != 0 {
				t.Fatalf("exit = %d, stdout = %q", code, out)
			}
			want := "FOUNDRY_REVIEW: pr=9 verdict=" + tc.verdict + "\n"
			if out != want {
				t.Errorf("stdout = %q, want %q", out, want)
			}
			if len(*calls) != 6 {
				t.Fatalf("recorded %d calls, want 6: %+v", len(*calls), *calls)
			}
			// Prior verdict labels cleared first (silent removals), in order.
			wantCall(t, (*calls)[0], "capture", target, "gh", "pr", "edit", "9", "--remove-label", "factory-approved")
			wantCall(t, (*calls)[1], "capture", target, "gh", "pr", "edit", "9", "--remove-label", "factory-request-changes")
			wantCall(t, (*calls)[2], "capture", target, "gh", "pr", "edit", "9", "--remove-label", "factory-close")
			// Then the new label exists, the one comment posts, and only
			// afterward is the label applied to the PR.
			wantCall(t, (*calls)[3], "exec", target, "gh", "label", "create", tc.label,
				"--color", tc.color, "--description", "Foundry review verdict", "--force")
			wantCall(t, (*calls)[4], "exec", target, "gh", "pr", "comment", "9", "--body", tc.wantBody)
			wantCall(t, (*calls)[5], "exec", target, "gh", "pr", "edit", "9", "--add-label", tc.label)

			if n := countWhere(*calls, func(c call) bool {
				return c.args[0] == "pr" && c.args[1] == "comment"
			}); n != 1 {
				t.Errorf("posted %d comments, want exactly 1", n)
			}
			if body := (*calls)[4].args[4]; strings.Contains(body, "@") {
				t.Errorf("comment body still contains a raw @: %q", body)
			}
			// The label is only a recommendation: no approve/merge/review
			// verbs ever reach gh.
			for _, c := range *calls {
				if len(c.args) > 0 && (c.args[0] == "review" || hasArg(c.args, "merge")) {
					t.Errorf("review-decide attempted a GitHub review/merge action: %v", c.args)
				}
			}
		})
	}
}

// Task 1.6 / spec: work-handoff, "Unknown verdict is rejected" — exit 1
// with the unknown-verdict error and zero gh calls (labels untouched).
func TestReviewUnknownVerdictRejectedWithoutTouchingLabels(t *testing.T) {
	target := t.TempDir()
	setReviewEnv(t, target, "9", "reject", "not a review verdict", "")
	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "review-decide")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FOUNDRY_REVIEW: unknown verdict 'reject'\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(*calls) != 0 {
		t.Errorf("unknown verdict touched gh: %+v", *calls)
	}
}

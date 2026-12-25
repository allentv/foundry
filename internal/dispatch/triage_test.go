package dispatch

import (
	"strings"
	"testing"
)

func setTriageEnv(t *testing.T, target, issue, whatNow, whatNext, whereStart,
	reproduction, confidence, priority, questions, summary string) {
	t.Helper()
	t.Setenv("TARGET_REPO", target)
	t.Setenv("ISSUE", issue)
	t.Setenv("WHAT_NOW", whatNow)
	t.Setenv("WHAT_NEXT", whatNext)
	t.Setenv("WHERE_START", whereStart)
	t.Setenv("REPRODUCTION", reproduction)
	t.Setenv("CONFIDENCE", confidence)
	t.Setenv("PRIORITY", priority)
	t.Setenv("QUESTIONS", questions)
	t.Setenv("SUMMARY", summary)
}

var triageLabels = []string{"factory:needs-info", "factory:needs-maintainer", "factory:ready"}

// Task 1.4 / spec: triage-verdicts — fixed verdict mapping, exactly one
// verdict label applied while the two others are removed, and one comment
// per triage. gh argv is captured through the fake runner.
func TestTriageVerdictMappingAndLabelReplacement(t *testing.T) {
	labelCreates := [][]string{
		{"label", "create", "factory:needs-info", "--color", "FBCA04", "--description", "Waiting on reporter answers", "--force"},
		{"label", "create", "factory:needs-maintainer", "--color", "D9F30B", "--description", "Needs a maintainer decision", "--force"},
		{"label", "create", "factory:ready", "--color", "0E8A16", "--description", "Triaged: ready for the factory", "--force"},
	}
	cases := []struct {
		name                     string
		whatNow, whatNext, where string
		reproduction             string
		verdict                  string
		removed                  []string
	}{
		{"sufficiency gap wins", "partial", "answered", "answered", "confirmed",
			"needs-info", []string{"factory:needs-maintainer", "factory:ready"}},
		{"missing gap wins", "answered", "missing", "answered", "confirmed",
			"needs-info", []string{"factory:needs-maintainer", "factory:ready"}},
		{"unconfirmed reproduction", "answered", "answered", "answered", "not_confirmed",
			"needs-maintainer", []string{"factory:needs-info", "factory:ready"}},
		{"fully confirmed (prior label removed)", "answered", "answered", "answered", "confirmed",
			"ready", []string{"factory:needs-info", "factory:needs-maintainer"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := t.TempDir()
			setTriageEnv(t, target, "42", tc.whatNow, tc.whatNext, tc.where,
				tc.reproduction, "high", "none", "", "summary text")
			calls := swapSeam(t, nil, nil)

			out, code := runCmd(t, "triage-decide")
			if code != 0 {
				t.Fatalf("exit = %d, stdout = %q", code, out)
			}
			want := "FOUNDRY_TRIAGE: verdict=" + tc.verdict +
				" reproduction=" + tc.reproduction + " confidence=high priority=none\n"
			if out != want {
				t.Errorf("stdout = %q, want %q", out, want)
			}

			// The three verdict labels are created idempotently, in order.
			for i, argv := range labelCreates {
				wantCall(t, (*calls)[i], "exec", target, "gh", argv...)
			}

			// The two non-chosen labels are removed, in label order.
			var removed []string
			for _, c := range *calls {
				if c.kind == "capture" && len(c.args) == 5 && c.args[0] == "issue" &&
					c.args[1] == "edit" && c.args[3] == "--remove-label" {
					if c.dir != target {
						t.Errorf("remove-label dir = %q, want %q", c.dir, target)
					}
					removed = append(removed, c.args[4])
				}
			}
			if strings.Join(removed, ",") != strings.Join(tc.removed, ",") {
				t.Errorf("removed labels = %v, want %v", removed, tc.removed)
			}

			// Exactly one add-label, carrying the chosen verdict, after the
			// removals.
			addIdx := indexWhere(*calls, func(c call) bool {
				return c.kind == "exec" && len(c.args) == 5 && c.args[0] == "issue" &&
					c.args[1] == "edit" && c.args[3] == "--add-label"
			})
			if addIdx < 0 {
				t.Fatalf("no --add-label call recorded: %+v", *calls)
			}
			wantCall(t, (*calls)[addIdx], "exec", target, "gh",
				"issue", "edit", "42", "--add-label", "factory:"+tc.verdict)
			if countWhere(*calls, func(c call) bool { return hasArg(c.args, "--add-label") }) != 1 {
				t.Errorf("expected exactly one --add-label call (priority grade is none)")
			}
			if lastRemoval := indexWhere(*calls, func(c call) bool {
				return c.kind == "capture" && hasArg(c.args, "--remove-label")
			}); lastRemoval > addIdx {
				t.Errorf("removal at %d happened after add at %d", lastRemoval, addIdx)
			}

			// Exactly one report comment, after the verdict label is applied,
			// with the spec's message shape.
			cmIdx := indexWhere(*calls, func(c call) bool {
				return c.kind == "exec" && c.args[0] == "issue" && c.args[1] == "comment"
			})
			if cmIdx < 0 || countWhere(*calls, func(c call) bool {
				return c.args[0] == "issue" && c.args[1] == "comment"
			}) != 1 {
				t.Fatalf("expected exactly one issue comment, got calls %+v", *calls)
			}
			if cmIdx < addIdx {
				t.Errorf("comment at %d preceded the label add at %d", cmIdx, addIdx)
			}
			wantBody := "## Foundry triage: " + tc.verdict + "\n\n" +
				"**Confidence:** high · **Reproduction:** " + tc.reproduction + " · **Priority:** none\n\n" +
				"summary text\n"
			wantCall(t, (*calls)[cmIdx], "exec", target, "gh",
				"issue", "comment", "42", "--body", wantBody)

			// Every gh call runs in the target checkout (the shell's cd).
			for _, c := range *calls {
				if c.name == "gh" && c.dir != target {
					t.Errorf("gh %v ran in %q, want %q", c.args, c.dir, target)
				}
			}
		})
	}
}

// Spec: triage-verdicts, "Priority label never overrides a human" — the
// graded priority is added only when the issue carries no priority label.
func TestTriagePriorityLabelSemantics(t *testing.T) {
	t.Run("added when issue carries none", func(t *testing.T) {
		target := t.TempDir()
		setTriageEnv(t, target, "42", "answered", "answered", "answered",
			"confirmed", "high", "medium", "", "summary")
		calls := swapSeam(t, nil, func(c call) (string, error) {
			if c.name == "gh" && c.args[0] == "issue" && c.args[1] == "view" {
				return "0", nil
			}
			return "", nil
		})

		out, code := runCmd(t, "triage-decide")
		if code != 0 {
			t.Fatalf("exit = %d, stdout = %q", code, out)
		}
		want := "FOUNDRY_TRIAGE: verdict=ready reproduction=confirmed confidence=high priority=medium\n"
		if out != want {
			t.Errorf("stdout = %q, want %q", out, want)
		}
		viewIdx := indexWhere(*calls, func(c call) bool {
			return c.args[0] == "issue" && c.args[1] == "view"
		})
		if viewIdx < 0 {
			t.Fatal("priority lookup (gh issue view) never ran")
		}
		wantCall(t, (*calls)[viewIdx], "capture", target, "gh", "issue", "view", "42",
			"--json", "labels", "--jq",
			`[.labels[].name | select(startswith("priority:"))] | length`)
		createIdx := indexWhere(*calls, func(c call) bool {
			return hasArg(c.args, "priority:medium") && c.args[1] == "create"
		})
		if createIdx < 0 {
			t.Fatal("priority label was never created")
		}
		wantCall(t, (*calls)[createIdx], "exec", target, "gh", "label", "create",
			"priority:medium", "--color", "1D76DB",
			"--description", "Factory-triaged priority", "--force")
		addIdx := indexWhere(*calls, func(c call) bool {
			return hasArg(c.args, "priority:medium") && c.args[3] == "--add-label"
		})
		if addIdx < 0 {
			t.Fatal("priority label was never applied to the issue")
		}
		wantCall(t, (*calls)[addIdx], "exec", target, "gh",
			"issue", "edit", "42", "--add-label", "priority:medium")
	})

	t.Run("existing human priority untouched", func(t *testing.T) {
		target := t.TempDir()
		setTriageEnv(t, target, "42", "answered", "answered", "answered",
			"confirmed", "high", "medium", "", "summary")
		calls := swapSeam(t, nil, func(c call) (string, error) {
			if c.name == "gh" && c.args[0] == "issue" && c.args[1] == "view" {
				return "1", nil // issue already carries a priority label
			}
			return "", nil
		})

		out, code := runCmd(t, "triage-decide")
		if code != 0 {
			t.Fatalf("exit = %d, stdout = %q", code, out)
		}
		if countWhere(*calls, func(c call) bool {
			return c.args[0] == "issue" && c.args[1] == "view"
		}) != 1 {
			t.Error("priority lookup should run exactly once")
		}
		for _, c := range *calls {
			for _, a := range c.args {
				if strings.HasPrefix(a, "priority:") {
					t.Errorf("grade said medium but issue already prioritized; call touched %q: %v", a, c.args)
				}
			}
		}
	})

	t.Run("grade none adds nothing", func(t *testing.T) {
		target := t.TempDir()
		setTriageEnv(t, target, "42", "answered", "answered", "answered",
			"confirmed", "high", "none", "", "summary")
		calls := swapSeam(t, nil, nil)

		out, code := runCmd(t, "triage-decide")
		if code != 0 {
			t.Fatalf("exit = %d, stdout = %q", code, out)
		}
		if countWhere(*calls, func(c call) bool {
			return c.args[0] == "issue" && c.args[1] == "view"
		}) != 0 {
			t.Error("priority none must not consult existing priority labels")
		}
		for _, c := range *calls {
			for _, a := range c.args {
				if strings.HasPrefix(a, "priority:") {
					t.Errorf("priority none leaked a priority label call: %v", c.args)
				}
			}
		}
	})
}

// Task 1.4 / spec: triage-verdicts, "One safe report comment per triage" —
// numbered questions section plus @ -> &#64; neutralization everywhere.
func TestTriageCommentNeutralizesAtSigns(t *testing.T) {
	target := t.TempDir()
	setTriageEnv(t, target, "42", "answered", "answered", "answered",
		"confirmed", "high", "none",
		"1. Who is @maintainer?\n2. When will this ship?",
		"Thanks @alice for the report")
	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "triage-decide")
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %q", code, out)
	}
	cmIdx := indexWhere(*calls, func(c call) bool {
		return c.args[0] == "issue" && c.args[1] == "comment"
	})
	if cmIdx < 0 {
		t.Fatalf("no issue comment recorded: %+v", *calls)
	}
	body := (*calls)[cmIdx].args[4]
	want := "## Foundry triage: ready\n\n" +
		"**Confidence:** high · **Reproduction:** confirmed · **Priority:** none\n\n" +
		"Thanks &#64;alice for the report\n" +
		"\n### Questions for the reporter\n\n" +
		"1. Who is &#64;maintainer?\n2. When will this ship?\n"
	if body != want {
		t.Errorf("comment body = %q, want %q", body, want)
	}
	if strings.Contains(body, "@") {
		t.Errorf("comment body still contains a raw @: %q", body)
	}
}

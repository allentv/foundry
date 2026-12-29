package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/advisor"
)

// runFromOutput extracts the run id from a FOUNDRY_EVALUATE line.
func runFromOutput(t *testing.T, out string) string {
	t.Helper()
	i := strings.Index(out, "run=")
	if i < 0 {
		t.Fatalf("no run= in:\n%s", out)
	}
	rest := out[i+len("run="):]
	if j := strings.Index(rest, " "); j > 0 {
		return rest[:j]
	}
	t.Fatalf("malformed run token in:\n%s", out)
	return ""
}

// Task 3.2 — happy path: -comment posts exactly ONE mutation (the
// comment), whose body carries the run marker, the score, and the
// non-gating footer with no raw '@'; the posted marker is written.
func TestEvaluateCommentPostsOnce(t *testing.T) {
	target, stateDir := seedEvaluateJournal(t)
	setEvaluateEnv(t, target)

	calls := swapSeam(t, nil, func(c call) (string, error) {
		switch {
		case hasArg(c.args, "issue") && hasArg(c.args, "view"):
			return "factory:ready\n", nil
		case hasArg(c.args, "pr") && hasArg(c.args, "list"):
			return `[{"number":9,"labels":[{"name":"factory-approved"}]}]`, nil
		}
		return "", nil
	})

	out, code := runCaptured(t, func() int {
		return Commands["evaluate"]([]string{"-comment"})
	})
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, out)
	}
	run := runFromOutput(t, out)

	// Exactly one mutation through the seam: gh issue comment. No
	// label/edit calls exist — surfacing cannot gate.
	var execs []call
	for _, c := range *calls {
		if c.kind == "exec" {
			execs = append(execs, c)
		}
	}
	if len(execs) != 1 {
		t.Fatalf("mutations = %d (%v), want exactly 1: the comment", len(execs), execs)
	}
	body := execs[0].args[len(execs[0].args)-1]
	wantCall(t, execs[0], "exec", target, "gh", "issue", "comment", "42", "--body", body)
	for _, want := range []string{
		"<!-- foundry-eval:" + run + " -->",
		"Score: 90/100",
		"non-gating",
		"never changes verdicts, labels, or gates",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("comment body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "@") {
		t.Errorf("comment body contains a raw @ (must be neutralized):\n%s", body)
	}

	art := artifactPath(t, stateDir)
	if _, err := os.Stat(art + ".posted"); err != nil {
		t.Errorf("posted marker missing: %v", err)
	}

	// Repeat for the SAME run skips the post entirely (marker
	// idempotency): zero new mutations, loud skip line.
	before := len(*calls)
	res := advisor.Result{Run: run, Artifact: art, Score: 90, Band: "good"}
	out2, code := runCaptured(t, func() int {
		return postEvaluationComment(target, "42", "dagu/rubrics/evaluate.md", res)
	})
	if code != 0 {
		t.Fatalf("repeat exit = %d\n%s", code, out2)
	}
	if !strings.Contains(out2, "comment already posted for run="+run) {
		t.Errorf("skip line missing:\n%s", out2)
	}
	if len(*calls) != before {
		t.Errorf("repeat posted again: %d -> %d mutations", before, len(*calls))
	}
}

// Task 3.2 — a failed comment is loud and non-zero, the artifact stays
// written, and no marker is left behind (a retry may still post).
func TestEvaluateCommentFailureKeepsArtifact(t *testing.T) {
	target, stateDir := seedEvaluateJournal(t)
	setEvaluateEnv(t, target)

	calls := swapSeam(t,
		func(c call) int {
			return 1 // gh comment fails (e.g. missing credential)
		},
		func(c call) (string, error) {
			switch {
			case hasArg(c.args, "issue") && hasArg(c.args, "view"):
				return "factory:ready\n", nil
			case hasArg(c.args, "pr") && hasArg(c.args, "list"):
				return `[{"number":9,"labels":[{"name":"factory-approved"}]}]`, nil
			}
			return "", nil
		})

	out, code := runCaptured(t, func() int {
		return Commands["evaluate"]([]string{"-comment"})
	})
	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY: evaluate: comment failed on #42") ||
		!strings.Contains(out, "gh credential") {
		t.Errorf("failure line does not name the prerequisite:\n%s", out)
	}
	// Artifact survives the failed comment.
	if art := artifactPath(t, stateDir); art == "" {
		t.Fatal("artifact lost after comment failure")
	}
	// No marker: a retry may still attempt the post.
	matches, err := filepath.Glob(filepath.Join(stateDir, "evaluations", "42", "*.posted"))
	if err != nil || len(matches) != 0 {
		t.Errorf("marker written despite failure: %v %v", matches, err)
	}
	// The evaluation's own reads still happened; the only exec was the
	// failed comment.
	execs := 0
	for _, c := range *calls {
		if c.kind == "exec" {
			execs++
		}
	}
	if execs != 1 {
		t.Errorf("exec calls = %d, want 1 (the failed comment)", execs)
	}
}

package dispatch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/journal"
)

// seedEvaluateJournal builds a temp target + sibling state dir with a
// journal: one intent, one approve verdict (PR #9), one gate FAIL with
// exit code 1. Expected score: 30 + 20 + 15 + 10 + 15 = 90.
func seedEvaluateJournal(t *testing.T) (target, stateDir string) {
	t.Helper()
	target = t.TempDir()
	stateDir = journal.StateDir(target)
	t.Cleanup(func() { _ = os.RemoveAll(stateDir) })
	l, err := journal.Open(stateDir, "42")
	if err != nil {
		t.Fatalf("journal.Open: %v", err)
	}
	if _, err := l.Append("intent", "", map[string]any{"task": "implement"}); err != nil {
		t.Fatalf("Append intent: %v", err)
	}
	if _, err := l.Append("verdict", "verdict:9:sha2:approve",
		map[string]any{"verdict": "approve", "pr": "9", "sha": "sha2"}); err != nil {
		t.Fatalf("Append verdict: %v", err)
	}
	if _, err := l.Append("gate", "", map[string]any{"verdict": "FAIL", "exit_code": 1}); err != nil {
		t.Fatalf("Append gate: %v", err)
	}
	return target, stateDir
}

func setEvaluateEnv(t *testing.T, target string) {
	t.Helper()
	t.Setenv("TARGET_REPO", target)
	t.Setenv("ISSUE", "42")
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs repo root: %v", err)
	}
	t.Setenv("FOUNDRY_ROOT", root)
}

func artifactPath(t *testing.T, stateDir string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(stateDir, "evaluations", "42", "*.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("evaluations glob: %v (matches %v)", err, matches)
	}
	return matches[0]
}

// Task 5.1 — happy path: the command scores the run, prints one
// FOUNDRY_EVALUATE line, and touches GitHub only with read-only label
// view/list calls (zero mutations through the exec seam).
func TestEvaluateHappyPath(t *testing.T) {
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

	out, code := runCmd(t, "evaluate")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY_EVALUATE: issue=42 run=") ||
		!strings.Contains(out, " score=90 rounds=1 gate_failures=1 artifact=") {
		t.Errorf("output missing FOUNDRY_EVALUATE line:\n%s", out)
	}

	// Exactly two gh calls, both read-only views, both through the seam.
	if len(*calls) != 2 {
		t.Fatalf("calls = %d, want 2: %v", len(*calls), *calls)
	}
	for i, c := range *calls {
		if c.kind != "capture" {
			t.Errorf("call %d is a %s (mutation); evaluate must read only", i, c.kind)
		}
	}
	wantCall(t, (*calls)[0], "capture", target, "gh", "issue", "view", "42",
		"--json", "labels", "--jq", ".labels[].name")
	wantCall(t, (*calls)[1], "capture", target, "gh", "pr", "list", "--state", "all",
		"--json", "number,labels")

	data, err := os.ReadFile(artifactPath(t, stateDir))
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	art := string(data)
	for _, sub := range []string{
		"Score: 90/100 (excellent)",
		"- issue #42: factory:ready",
		"- PR #9: factory-approved",
		"exit code 1",
		"1 verdict round: seq 2 `approve` → label `factory-approved`",
	} {
		if !strings.Contains(art, sub) {
			t.Errorf("artifact missing %q\n%s", sub, art)
		}
	}
}

// Task 5.2 — offline floor: gh unavailable (Capture errors, no binary on
// PATH), the evaluation still completes from journal evidence alone and
// the artifact says the labels were unavailable.
func TestEvaluateOfflineNoGh(t *testing.T) {
	target, stateDir := seedEvaluateJournal(t)
	setEvaluateEnv(t, target)

	ghMissing := fmt.Errorf(`gh: exec: "gh": executable file not found in $PATH`)
	calls := swapSeam(t, nil, func(c call) (string, error) { return "", ghMissing })

	out, code := runCmd(t, "evaluate")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY_EVALUATE: issue=42 ") {
		t.Errorf("output missing FOUNDRY_EVALUATE line:\n%s", out)
	}
	if len(*calls) != 2 {
		t.Errorf("offline run should still attempt both label reads through the seam: %v", *calls)
	}
	data, err := os.ReadFile(artifactPath(t, stateDir))
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	art := string(data)
	for _, sub := range []string{
		"Score: 90/100 (excellent)",
		"## Findings",
		"1 verdict round: seq 2 `approve` → label `factory-approved`",
		"gate failures: seq 3 `FAIL` exit code 1",
		"## Wall-clock",
		"## Cost footprint",
		"issue labels unavailable: " + ghMissing.Error() + " — evaluated from journal evidence alone (offline floor)",
		"PR labels unavailable: " + ghMissing.Error() + " — evaluated from journal evidence alone (offline floor)",
	} {
		if !strings.Contains(art, sub) {
			t.Errorf("offline artifact missing %q", sub)
		}
	}
}

// Refusal shape: with no journal recorded there is a FOUNDRY: refusal,
// exit 1, and gh is never called (refused before any label read).
func TestEvaluateRefusesWithoutJournal(t *testing.T) {
	target := t.TempDir()
	setEvaluateEnv(t, target)
	calls := swapSeam(t, nil, nil)

	out, code := runCmd(t, "evaluate")
	if code != 1 {
		t.Errorf("exit code = %d, want 1; output:\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY: evaluate refused: no journal for issue 42") {
		t.Errorf("output missing FOUNDRY refusal line:\n%s", out)
	}
	if len(*calls) != 0 {
		t.Errorf("refused run must not touch gh, got: %v", *calls)
	}
}

// evaluateChildEnv marks the re-exec'd test process that runs the
// command itself, so RequireEnv's os.Exit(1) refusal can be observed.
const evaluateChildEnv = "FOUNDRY_EVALUATE_TEST_CHILD"

// Refusal shape for missing env: FOUNDRY: line on stderr, exit 1
// (execx.RequireEnv exits the process, so the command runs in a child
// of this test binary).
func TestEvaluateMissingEnvRefusal(t *testing.T) {
	if os.Getenv(evaluateChildEnv) == "1" {
		_ = Commands["evaluate"](nil)
		t.Fatal("evaluate returned instead of refusing on missing TARGET_REPO")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestEvaluateMissingEnvRefusal$")
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TARGET_REPO=") || strings.HasPrefix(kv, "ISSUE=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, evaluateChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("child run: %v\n%s", err, out)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", code, out)
	}
	if !strings.Contains(string(out), "FOUNDRY: environment variable not set: TARGET_REPO") {
		t.Fatalf("missing FOUNDRY refusal line; output:\n%s", out)
	}
}

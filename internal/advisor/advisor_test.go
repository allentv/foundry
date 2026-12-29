package advisor

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/journal"
)

// fixture is a temp target checkout plus its sibling state dir with a
// crafted journal: intents, a cost-bearing delivery, two verdict rounds,
// a recovery, a gate FAIL with exit code, and a checkpoint mid-log.
type fixture struct {
	target   string
	stateDir string
}

func seed(t *testing.T) fixture {
	t.Helper()
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "keep.txt"), []byte("untouched"), 0o644); err != nil {
		t.Fatalf("seed target file: %v", err)
	}
	stateDir := journal.StateDir(target)
	t.Cleanup(func() { _ = os.RemoveAll(stateDir) })

	l, err := journal.Open(stateDir, "42")
	if err != nil {
		t.Fatalf("journal.Open: %v", err)
	}
	steps := []struct {
		kind    string
		eventID string
		payload any
	}{
		{"intent", "", map[string]any{"task": "implement health endpoint"}},
		{"delivery", "", map[string]any{"spawn": "implement", "cost_usd": 0.25}},
		{"verdict", "verdict:9:sha1:request_changes", map[string]any{"verdict": "request_changes", "pr": "9", "sha": "sha1"}},
		{"intent", "", map[string]any{"task": "rework after review"}},
		{"recovery", "", map[string]any{"reason": "session terminated"}},
		{"verdict", "verdict:9:sha2:approve", map[string]any{"verdict": "approve", "pr": "9", "sha": "sha2"}},
		{"gate", "", map[string]any{
			"verdict":   "FAIL",
			"exit_code": 1,
			"checks":    []map[string]any{{"name": "lint", "exit": 1}, {"name": "test", "exit": 0}},
		}},
	}
	for _, s := range steps {
		if _, err := l.Append(s.kind, s.eventID, s.payload); err != nil {
			t.Fatalf("Append %s: %v", s.kind, err)
		}
	}
	if err := l.WriteCheckpoint(5, "two rounds in flight; gate pending"); err != nil {
		t.Fatalf("WriteCheckpoint: %v", err)
	}
	return fixture{target: target, stateDir: stateDir}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs repo root: %v", err)
	}
	return root
}

func rubricPath(t *testing.T) string {
	t.Helper()
	t.Setenv("FOUNDRY_ROOT", repoRoot(t))
	p, err := ResolveRubric()
	if err != nil {
		t.Fatalf("ResolveRubric: %v", err)
	}
	return p
}

// snapshot hashes every file under root (path -> content hash) so a
// before/after comparison proves byte-identical state.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		got[rel] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return got
}

func mustContain(t *testing.T, name string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(name, sub) {
			t.Errorf("artifact missing %q\n--- artifact ---\n%s", sub, name)
		}
	}
}

// Task 5.1 / spec: run-advisor — the seeded run produces an artifact
// stating rubric, score, rounds, rework, gate failures, wall-clock, and
// the recorded cost footprint, with every finding keyed to journal
// sequences/verdict labels/gate exit codes; the factory state around the
// artifact stays byte-identical and the target checkout untouched.
func TestSeededRunArtifactAndReadOnly(t *testing.T) {
	fx := seed(t)
	rubric := rubricPath(t)

	beforeState := snapshot(t, fx.stateDir)
	beforeTarget := snapshot(t, fx.target)

	res, err := Evaluate(Config{
		StateDir: fx.stateDir,
		Issue:    "42",
		Rubric:   rubric,
		Labels: Labels{
			Issue: []string{"factory:ready"},
			PRs:   map[string][]string{"9": {"factory-request-changes"}},
		},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	// Headline numbers: C1 30 + C2 13 (2 rounds) + C3 5 (2 rework events)
	// + C4 10 (1 gate failure) + C5 15 = 73, band good.
	if res.Score != 73 || res.Band != "good" {
		t.Errorf("score/band = %d/%s, want 73/good", res.Score, res.Band)
	}
	if res.Rounds != 2 || res.Rework != 2 || res.GateFailures != 1 || res.Escalations != 0 {
		t.Errorf("rounds=%d rework=%d gate=%d esc=%d, want 2/2/1/0",
			res.Rounds, res.Rework, res.GateFailures, res.Escalations)
	}
	if res.Cost != "0.25 (1 recorded entries)" {
		t.Errorf("cost = %q, want recorded total", res.Cost)
	}
	if !strings.HasPrefix(res.Artifact, filepath.Join(fx.stateDir, "evaluations", "42")+string(filepath.Separator)) {
		t.Errorf("artifact %s not under evaluations/42", res.Artifact)
	}

	data, err := os.ReadFile(res.Artifact)
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	art := string(data)
	mustContain(t, art,
		"- Run: "+res.Run,
		"- Rubric: "+rubric+" (sha256 ",
		"Score: 73/100 (good)",
		"| **Total** | **100** | **73** |",
		"Checkpoint: seq 5 — two rounds in flight; gate pending",
		"2 verdict rounds: seq 3 `request_changes` → label `factory-request-changes`, seq 6 `approve` → label `factory-approved`",
		"rework observed: seq 4 (intent after first verdict), seq 5 (recovery)",
		"gate failures: seq 7 `FAIL` exit code 1 [lint=1, test=0]",
		"seq 7 FAIL (exit code 1)",
		"seq 2: cost_usd=0.25",
		"## Wall-clock",
		"elapsed:",
		"- issue #42: factory:ready",
		"- PR #9: factory-request-changes",
	)
	if strings.Contains(art, "not recorded") && strings.Contains(art, "## Cost footprint\n\n- not recorded") {
		t.Errorf("cost recorded but artifact also says not recorded")
	}

	// Out-of-loop: everything outside evaluations/ is byte-identical.
	afterState := snapshot(t, fx.stateDir)
	for rel, want := range beforeState {
		if afterState[rel] != want {
			t.Errorf("factory state file changed: %s", rel)
		}
		delete(afterState, rel)
	}
	for rel := range afterState {
		if !strings.HasPrefix(rel, "evaluations"+string(filepath.Separator)) {
			t.Errorf("unexpected new file in state dir: %s", rel)
		}
	}
	// No writes into the target checkout.
	afterTarget := snapshot(t, fx.target)
	if len(afterTarget) != len(beforeTarget) {
		t.Errorf("target file set changed: %d -> %d", len(beforeTarget), len(afterTarget))
	}
	for rel, want := range beforeTarget {
		if afterTarget[rel] != want {
			t.Errorf("target checkout file changed: %s", rel)
		}
	}
}

// Task 5.1 / spec: per-run artifacts — the same issue evaluated twice
// yields two distinct artifacts; neither overwrites the other.
func TestSecondRunWritesDistinctArtifact(t *testing.T) {
	fx := seed(t)
	rubric := rubricPath(t)
	cfg := Config{StateDir: fx.stateDir, Issue: "42", Rubric: rubric}

	first, err := Evaluate(cfg)
	if err != nil {
		t.Fatalf("first Evaluate: %v", err)
	}
	second, err := Evaluate(cfg)
	if err != nil {
		t.Fatalf("second Evaluate: %v", err)
	}
	if first.Run == second.Run || first.Artifact == second.Artifact {
		t.Fatalf("runs collided: %q == %q", first.Run, second.Run)
	}
	for _, p := range []string{first.Artifact, second.Artifact} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("artifact missing: %v", err)
		}
	}
	// Each artifact labels its own run identity.
	f1, _ := os.ReadFile(first.Artifact)
	f2, _ := os.ReadFile(second.Artifact)
	if !strings.Contains(string(f1), "- Run: "+first.Run) ||
		!strings.Contains(string(f2), "- Run: "+second.Run) {
		t.Errorf("artifacts do not state their own run IDs")
	}
	if string(f1) == string(f2) {
		t.Errorf("artifacts are identical; run identity must differ")
	}
}

// Task 5.2 / spec: offline evaluation — with every label read failed
// (no gh, no network), the artifact is still complete and says the
// labels were unavailable (offline floor).
func TestOfflineEvaluationFromJournalOnly(t *testing.T) {
	fx := seed(t)
	res, err := Evaluate(Config{
		StateDir: fx.stateDir,
		Issue:    "42",
		Rubric:   rubricPath(t),
		Labels: Labels{
			IssueErr: `gh: executable file not found in $PATH`,
			PRErr:    `gh: executable file not found in $PATH`,
		},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	data, err := os.ReadFile(res.Artifact)
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	art := string(data)
	mustContain(t, art,
		"Score: 73/100 (good)",
		"## Findings",
		"2 verdict rounds: seq 3 `request_changes`",
		"gate failures: seq 7 `FAIL` exit code 1",
		"## Wall-clock",
		"## Cost footprint",
		"issue labels unavailable: gh: executable file not found in $PATH — evaluated from journal evidence alone (offline floor)",
		"PR labels unavailable: gh: executable file not found in $PATH — evaluated from journal evidence alone (offline floor)",
	)
	if res.Score != 73 {
		t.Errorf("offline score = %d, want 73 (journal evidence alone)", res.Score)
	}
}

// Spec: read-only respect for factory state — with no journal there is
// a refusal, and the refusal creates nothing.
func TestRefusesWithoutJournal(t *testing.T) {
	target := t.TempDir()
	stateDir := journal.StateDir(target)
	t.Cleanup(func() { _ = os.RemoveAll(stateDir) })

	_, err := Evaluate(Config{StateDir: stateDir, Issue: "42", Rubric: rubricPath(t)})
	if err == nil || !strings.Contains(err.Error(), "no journal for issue 42") {
		t.Fatalf("error = %v, want no-journal refusal", err)
	}
	if _, statErr := os.Stat(stateDir); statErr == nil {
		t.Errorf("refusal created the state dir; must write nothing")
	}
	// Unsafe issue names cannot escape the state dir.
	fx := seed(t)
	if _, err := Evaluate(Config{StateDir: fx.stateDir, Issue: "../evil", Rubric: rubricPath(t)}); err == nil ||
		!strings.Contains(err.Error(), "unsafe issue name") {
		t.Fatalf("error = %v, want unsafe-issue refusal", err)
	}
}

// Task 5.2 — the rubric resolves from FOUNDRY_ROOT (as the dagu
// workflows set it) and refuses when it cannot be found.
func TestResolveRubric(t *testing.T) {
	root := repoRoot(t)
	t.Setenv("FOUNDRY_ROOT", root)
	p, err := ResolveRubric()
	if err != nil {
		t.Fatalf("ResolveRubric: %v", err)
	}
	if want := filepath.Join(root, "dagu", "rubrics", "evaluate.md"); p != want {
		t.Errorf("path = %s, want %s", p, want)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("rubric not readable: %v", err)
	}

	t.Setenv("FOUNDRY_ROOT", t.TempDir())
	if _, err := ResolveRubric(); err == nil {
		t.Errorf("ResolveRubric succeeded with a checkout missing %s", rubricRel)
	}
}

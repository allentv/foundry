package dispatch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// TestEndToEndRecoveryReconcile walks the full scenario from task 6.2:
// terminate a run mid-workflow, restart through the recovery entry
// point, deliver a PR comment while down, and assert one convergent
// follow-up, one escalation max, and a readable evaluation artifact —
// with `git status --porcelain` clean in the target checkout
// throughout.
func TestEndToEndRecoveryReconcile(t *testing.T) {
	target, _ := newClone(t)
	setClaimEnv(t, target, "77")
	setRegistry(t, target)
	state := journal.StateDir(target)
	wt := filepath.Join(state, "worktrees", "job-77")
	lease := filepath.Join(state, "jobs", "77.base")

	targetClean := func(phase string) {
		t.Helper()
		out, err := execx.Capture(target, "git", "status", "--porcelain")
		if err != nil {
			t.Fatalf("%s: git status: %v %s", phase, err, out)
		}
		if strings.TrimSpace(out) != "" {
			t.Fatalf("%s: target checkout dirty:\n%s", phase, out)
		}
	}
	targetClean("start")

	// The live level: one PR for issue 77 carrying a comment that
	// arrives while the session is down.
	fx := &ghFixture{
		self: fixtureSelf,
		prList: `[{"number":3,"headRefName":"foundry/issue-77","headRefOid":"e2e0",` +
			`"isDraft":false,"updatedAt":"2026-12-29T05:00:00Z","labels":[{"name":"factory:review"}]}]`,
		prView: `{"comments":[{"author":{"login":"maintainer"},"body":"while you were down",` +
			`"createdAt":"2026-12-29T05:01:00Z","url":"https://x/e2e"}],"reviews":[]}`,
		issueList: `[]`,
	}

	// Phase 1 — session 1 claims (real git), records history, ages the
	// worktree HEAD for later staleness, and dies mid-workflow at the
	// spawn boundary.
	if out, code := runCmd(t, "claim"); code != 0 {
		t.Fatalf("claim: exit=%d %s", code, out)
	}
	old := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	t.Setenv("GIT_AUTHOR_DATE", old.Format(time.RFC3339))
	t.Setenv("GIT_COMMITTER_DATE", old.Format(time.RFC3339))
	if out, err := execx.Capture(wt, "git", "commit", "--amend", "--no-edit"); err != nil {
		t.Fatalf("age worktree HEAD: %v %s", err, out)
	}
	log, err := journal.Open(state, "77")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := log.Append("comment", "comment:https://x/pre", nil); err != nil {
		t.Fatal(err)
	}
	if err := log.WriteCheckpoint(1, "session 1: claim resumed, review in flight"); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Append("intent", "", "in-flight work"); err != nil {
		t.Fatal(err)
	}
	crashed := false
	starts := swapStart(t, func(c startCall) error {
		if !crashed {
			crashed = true
			panic("simulated process death mid-workflow")
		}
		return nil
	})
	_, _ = func() (bool, error) {
		defer func() { _ = recover() }()
		return writeAheadSpawn(target, "77", journal.Message{
			EventID: "comment:https://x/crashed", Kind: "comment",
		}, []string{"review", target, "3"})
	}()
	if !crashed {
		t.Fatal("crash simulation did not run")
	}
	targetClean("after crash")

	// Phase 2 — restart through the recovery entry point: lease
	// resumed, surviving queue announced, context rebuilt, and the
	// comment delivered while down reconciled into exactly one
	// follow-up spawn.
	calls := swapWithGit(t, fx.respond)
	out2, code := runCmd(t, "recover")
	if code != 0 {
		t.Fatalf("recover: exit=%d\n%s", code, out2)
	}
	for _, want := range []string{
		"FOUNDRY: resumed claim foundry/issue-77",
		"FOUNDRY: recover: inbox comment comment:https://x/crashed",
		`FOUNDRY: recover: checkpoint seq=1 summary="session 1: claim resumed, review in flight"`,
		"FOUNDRY: recover: tail entries=2 quarantined=0",
		"FOUNDRY: recover: reconcile events=1 ignored=0 queued=1 spawned=1",
	} {
		if !strings.Contains(out2, want) {
			t.Errorf("recover missing %q:\n%s", want, out2)
		}
	}
	// One convergent follow-up: another pass over the same live level
	// spawns nothing new (the crashed attempt + the recovery spawn are
	// the only review launches).
	out3, code := runCmd(t, "watch")
	if code != 0 {
		t.Fatalf("convergence watch: exit=%d\n%s", code, out3)
	}
	if !strings.Contains(out3, "events=1 ignored=0 queued=0 spawned=0") {
		t.Errorf("second pass not convergent:\n%s", out3)
	}
	reviewSpawns := 0
	for _, c := range *starts {
		if len(c.argv) > 0 && c.argv[0] == "review" {
			reviewSpawns++
		}
	}
	if reviewSpawns != 2 {
		t.Errorf("review spawns = %d, want 2 (1 crashed attempt + 1 recovery follow-up)", reviewSpawns)
	}
	targetClean("after recovery")

	// Phase 3 — one escalation max: every progress source is aged past
	// the TTL; the first watch escalates once, the second applies
	// nothing (episode dedupe).
	// Rewrites the journal as history from `old`: the watchdog reads
	// entry timestamps as well as file mtimes, so a fixture that only
	// aged mtimes would read as freshly active.
	ageJournal := func() {
		t.Helper()
		l, err := journal.Open(state, "77")
		if err != nil {
			t.Fatal(err)
		}
		entries, quarantined, err := l.Replay()
		if err != nil || len(quarantined) != 0 {
			t.Fatalf("replay: err=%v q=%+v", err, quarantined)
		}
		var b strings.Builder
		for _, e := range entries {
			e.TS = old.Format(time.RFC3339Nano)
			line, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(line)
			b.WriteByte('\n')
		}
		p := filepath.Join(state, "journal", "77.log")
		if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	age := func() {
		t.Helper()
		ageJournal()
		for _, p := range []string{lease, wt, filepath.Join(state, "jobs"),
			filepath.Join(state, "worktrees"),
			filepath.Join(state, "journal")} {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatalf("chtimes %s: %v", p, err)
			}
		}
	}
	age()
	outA, code := runCmd(t, "watch")
	if code != 0 {
		t.Fatalf("escalating watch: exit=%d\n%s", code, outA)
	}
	if !strings.Contains(outA, "FOUNDRY: watch: escalated #77 (stale)") {
		t.Errorf("no escalation in:\n%s", outA)
	}
	countComments := func() int {
		n := 0
		for _, c := range *calls {
			if c.name == "gh" {
				for _, a := range c.args {
					if a == "comment" {
						n++
						break
					}
				}
			}
		}
		return n
	}
	if countComments() != 1 {
		t.Fatalf("escalation comments = %d, want 1", countComments())
	}
	age() // the escalation write re-aged the journal; staleness restored
	outB, code := runCmd(t, "watch")
	if code != 0 {
		t.Fatalf("repeat watch: exit=%d\n%s", code, outB)
	}
	if strings.Contains(outB, "escalated #77") {
		t.Errorf("second escalation of the same episode:\n%s", outB)
	}
	if countComments() != 1 {
		t.Errorf("escalation comments after repeat = %d, want 1 (max)", countComments())
	}
	targetClean("after escalations")

	// Phase 4 — a readable evaluation artifact: evaluate scores the run
	// offline and writes one artifact citing the rubric and score.
	if wd, err := os.Getwd(); err == nil {
		// go test runs in the package dir; the rubric resolves from the
		// repo root (ResolveRubric honors FOUNDRY_ROOT).
		t.Setenv("FOUNDRY_ROOT", filepath.Clean(filepath.Join(wd, "..", "..")))
	}
	outE, code := runCmd(t, "evaluate")
	if code != 0 {
		t.Fatalf("evaluate: exit=%d\n%s", code, outE)
	}
	arts, err := filepath.Glob(filepath.Join(state, "evaluations", "77", "*.md"))
	if err != nil || len(arts) == 0 {
		t.Fatalf("no evaluation artifact: glob=%v err=%v\n%s", arts, err, outE)
	}
	body, err := os.ReadFile(arts[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- Rubric: ", "Score: "} {
		if !strings.Contains(string(body), want) {
			t.Errorf("artifact %s missing %q", arts[0], want)
		}
	}
	targetClean("after evaluate")
}

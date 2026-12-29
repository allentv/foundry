package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// setRegistry points the target registry at a temp XDG config with the
// given targets (empty = no registry file at all).
func setRegistry(t *testing.T, targets ...string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if len(targets) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Join(dir, "foundry"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "foundry", "targets"),
		[]byte(strings.Join(targets, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Task 3.3: a run with no registered targets refuses with exit 2 and a
// line naming the registry — misconfiguration, not a silent pass.
func TestWatchRefusesWithoutTargets(t *testing.T) {
	setRegistry(t) // no registry file
	out, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 2 {
		t.Errorf("exit = %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY: watch refused: no targets registered") {
		t.Errorf("refusal line missing:\n%s", out)
	}
}

// Task 3.3: a run without credentials refuses with exit 2 naming the
// missing prerequisite and records NOTHING — no state dir is created.
func TestWatchRefusesWithoutCredential(t *testing.T) {
	target := t.TempDir()
	setRegistry(t, target)
	swapSeam(t, nil, func(c call) (string, error) {
		if strings.HasPrefix(strings.Join(c.args, " "), "api user") {
			return "", errNoCredential()
		}
		return "", errUnexpectedArgs(strings.Join(c.args, " "))
	})
	swapStart(t, nil)

	out, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 2 {
		t.Errorf("exit = %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "FOUNDRY: watch refused: GitHub credential unavailable") {
		t.Errorf("refusal does not name the missing prerequisite:\n%s", out)
	}
	if !strings.Contains(out, "auth login") {
		t.Errorf("refusal does not name the fix:\n%s", out)
	}
	if _, err := os.Stat(target + "-foundry"); !os.IsNotExist(err) {
		t.Errorf("state dir created despite refusal (err=%v)", err)
	}
}

// Task 3.3: one failing target leaves a diagnosable FOUNDRY: error line
// with its phase while the other target still reconciles; the run
// exits non-zero.
func TestWatchIsolatesFailingTarget(t *testing.T) {
	good := t.TempDir()
	bad := t.TempDir()
	setRegistry(t, good, bad)

	fx := &ghFixture{
		self:   fixtureSelf,
		prList: fixturePRList,
		prView: `{"comments":[
			{"author":{"login":"human"},"body":"hello","createdAt":"2026-12-29T03:00:00Z","url":"https://x/w1"}
		],"reviews":[]}`,
		// first list query (good target) returns the PR fixture; the
		// failing target errors below by directory.
		issueList:  `[]`,
		failPrList: map[string]bool{bad: true},
	}
	fx.swap(t)
	swapStart(t, nil)

	out, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1 (partial pass)\n%s", code, out)
	}
	if !strings.Contains(out, "target="+bad+" failed at fetch") {
		t.Errorf("no diagnosable failure line for the bad target:\n%s", out)
	}
	if !strings.Contains(out, "target="+good+" events=") {
		t.Errorf("healthy target not reported:\n%s", out)
	}
	// The healthy target reconciled: journal exists; the failing one
	// recorded nothing (fetch failed before any write).
	if _, err := os.Stat(filepath.Join(good+"-foundry", "journal", "9.log")); err != nil {
		t.Errorf("healthy target has no journal: %v", err)
	}
	if _, err := os.Stat(bad + "-foundry"); !os.IsNotExist(err) {
		t.Errorf("failing target recorded something (err=%v)", err)
	}
}

// runQuiet runs fn with os.Stdout pointed at /dev/null and returns its
// exit code. Unlike runCaptured there is no reader goroutine, so it is
// safe inside a testing/synctest bubble (a goroutine blocked on a real
// pipe would freeze virtual time).
func runQuiet(fn func() int) int {
	old := os.Stdout
	dev, err := os.Open(os.DevNull)
	if err != nil {
		panic(err)
	}
	os.Stdout = dev
	defer func() { os.Stdout = old; _ = dev.Close() }()
	return fn()
}

// Task 4.3 (spec run-watchdog): a multi-hour-stale claim escalates
// through the handoff's fixed label+comment path — exactly one comment
// per episode across repeated passes (the second pass finds the claim
// still stale but the escalation recorded), and a freshened lease is
// untouched.
func TestWatchEscalatesStaleClaimExactlyOnce(t *testing.T) {
	target := t.TempDir()
	setRegistry(t, target)
	state := journal.StateDir(target)

	old := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC) // well past the 2h TTL

	// Claim fixture: lease file + worktree with an old HEAD commit and
	// old mtimes — every progress source is stale.
	jobs := filepath.Join(state, "jobs")
	if err := os.MkdirAll(jobs, 0o755); err != nil {
		t.Fatal(err)
	}
	lease := filepath.Join(jobs, "42.base")
	if err := os.WriteFile(lease, []byte(strings.Repeat("ab", 20)), 0o644); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(state, "worktrees", "job-42")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_AUTHOR_DATE", old.Format(time.RFC3339))
	t.Setenv("GIT_COMMITTER_DATE", old.Format(time.RFC3339))
	for _, args := range [][]string{
		{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "T"},
	} {
		if out, err := execx.Capture(wt, "git", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "old"}} {
		if out, err := execx.Capture(wt, "git", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	ageState := func(paths ...string) {
		for _, p := range paths {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatalf("chtimes %s: %v", p, err)
			}
		}
	}
	ageState(lease, wt, jobs, filepath.Join(state, "worktrees"))

	fx := &ghFixture{self: fixtureSelf, prList: `[]`, issueList: `[]`}
	calls := swapWithGit(t, fx.respond)
	swapStart(t, nil)

	// countExec counts recorded gh calls carrying the distinctive arg
	// token ("label" / "edit" / "comment"): escalation execs are
	// gh label …, gh issue edit …, gh issue comment …, while the
	// read-only captures use api/list/view and never these tokens.
	countExec := func(token string) int {
		n := 0
		for _, c := range *calls {
			if c.name != "gh" {
				continue
			}
			for _, a := range c.args {
				if a == token {
					n++
					break
				}
			}
		}
		return n
	}

	// Pass 1: stale claim escalates — label + edit + exactly one comment.
	out1, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 0 {
		t.Fatalf("pass 1 exit = %d\n%s", code, out1)
	}
	if !strings.Contains(out1, "FOUNDRY: watch: escalated #42 (stale)") {
		t.Errorf("no escalation line in pass 1:\n%s", out1)
	}
	if countExec("label") != 1 || countExec("edit") != 1 || countExec("comment") != 1 {
		t.Errorf("park path calls = label:%d edit:%d comment:%d, want 1/1/1",
			countExec("label"), countExec("edit"), countExec("comment"))
	}
	esc := journalEntries(t, target, "42")
	found := false
	for _, e := range esc {
		if e.Kind == "escalation" && strings.HasPrefix(e.EventID, "escalation:stale:42:") {
			found = true
		}
	}
	if !found {
		t.Errorf("journal lacks the escalation entry: %+v", esc)
	}

	// Pass 2: claim still stale (mtimes re-aged), but the episode is
	// recorded — zero new park calls, no second comment.
	ageState(lease, wt, jobs, filepath.Join(state, "worktrees"))
	jlog := filepath.Join(state, "journal", "42.log")
	ageState(jlog, filepath.Join(state, "journal"))
	out2, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 0 {
		t.Fatalf("pass 2 exit = %d\n%s", code, out2)
	}
	if strings.Contains(out2, "escalated #42") {
		t.Errorf("second pass escalated the same episode again:\n%s", out2)
	}
	if countExec("label") != 1 || countExec("comment") != 1 {
		t.Errorf("after pass 2: label:%d comment:%d, want 1/1 (episode dedupe)",
			countExec("label"), countExec("comment"))
	}

	// Pass 3: fresh lease → active claim → untouched (no new calls).
	if err := os.Chtimes(lease, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	out3, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 0 {
		t.Fatalf("pass 3 exit = %d\n%s", code, out3)
	}
	if strings.Contains(out3, "escalated #42") {
		t.Errorf("active claim escalated:\n%s", out3)
	}
	if countExec("comment") != 1 {
		t.Errorf("active claim produced park calls: comments=%d", countExec("comment"))
	}
}

// Task 3.3: one pass = one rate-bounded tick — gh queries draw from the
// shared limiter; bubble time proves the budget, not wall-clock luck.
func TestWatchPassIsOneRateBoundedTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		setRegistry(t, target)
		seedHistory(t, target, "9")
		fx := &ghFixture{
			self:      fixtureSelf,
			prList:    fixturePRList,
			prView:    `{"comments":[],"reviews":[]}`,
			issueList: `[]`,
		}
		fx.swap(t)
		swapStart(t, nil)

		start := time.Now()
		code := runQuiet(func() int {
			return Commands["watch"]([]string{"-rate", "10", "-burst", "1"})
		})
		elapsed := time.Since(start)
		if code != 0 {
			t.Fatalf("exit = %d", code)
		}
		// pr list + pr view + issue list = 3 queries, burst 1, rate 10/s
		// → ~200ms of shared throttling inside this single pass.
		if elapsed < 150*time.Millisecond {
			t.Errorf("elapsed = %v, want the shared limiter to bound the tick", elapsed)
		}
	})
}

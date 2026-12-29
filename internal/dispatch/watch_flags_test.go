package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// Task 2.1: non-positive tuning flags refuse with exit 2 before any
// target or state is touched.
func TestWatchRefusesNonPositiveThresholds(t *testing.T) {
	target := t.TempDir()
	setRegistry(t, target)
	for _, args := range [][]string{{"-ttl", "0s"}, {"-ttl", "-5m"}, {"-round-cap", "0"}} {
		out, code := runCaptured(t, func() int { return Commands["watch"](args) })
		if code != 2 {
			t.Errorf("args %v: exit = %d, want 2\n%s", args, code, out)
		}
		if !strings.Contains(out, "FOUNDRY: watch refused: -ttl and -round-cap must be positive") {
			t.Errorf("args %v: refusal line missing:\n%s", args, out)
		}
	}
}

// Task 2.2: -ttl overrides the stale threshold in both directions — a
// 30m-idle claim is untouched at the default 2h TTL, escalates once at
// -ttl 10m, and with only the lease fresh it stays untouched even at
// -ttl 10m.
func TestWatchTTLOverrideControlsStaleness(t *testing.T) {
	target := t.TempDir()
	setRegistry(t, target)
	state := journal.StateDir(target)
	idle := time.Now().Add(-30 * time.Minute)

	// Claim fixture with 30-minute-old evidence: lease, worktree HEAD,
	// and journal all aged to the same instant.
	jobs := filepath.Join(state, "jobs")
	wt := filepath.Join(state, "worktrees", "job-42")
	for _, d := range []string{jobs, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lease := filepath.Join(jobs, "42.base")
	if err := os.WriteFile(lease, []byte(strings.Repeat("ab", 20)), 0o644); err != nil {
		t.Fatal(err)
	}
	age(t, lease, idle)
	age(t, jobs, idle)

	t.Setenv("GIT_AUTHOR_DATE", idle.Format(time.RFC3339))
	t.Setenv("GIT_COMMITTER_DATE", idle.Format(time.RFC3339))
	for _, args := range [][]string{
		{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "T"},
	} {
		if out, err := execx.Capture(wt, "git", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("claim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "old"}} {
		if out, err := execx.Capture(wt, "git", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	age(t, wt, idle)

	l, err := journal.Open(state, "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("intent", "", "in flight"); err != nil {
		t.Fatal(err)
	}
	ageJournal(t, l.Path(), idle)
	age(t, l.Path(), idle)

	fx := &ghFixture{self: fixtureSelf, prList: `[]`, issueList: `[]`}
	calls := swapWithGit(t, fx.respond)
	swapStart(t, nil)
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

	// Default TTL (2h): 30m idle is active — untouched.
	out1, code := runCaptured(t, func() int { return Commands["watch"](nil) })
	if code != 0 {
		t.Fatalf("default pass exit = %d\n%s", code, out1)
	}
	if strings.Contains(out1, "escalated #42") {
		t.Errorf("default 2h TTL treated 30m idle as stale:\n%s", out1)
	}
	if countExec("label") != 0 {
		t.Errorf("default pass parked the claim: %d label calls", countExec("label"))
	}

	// Custom TTL: 30m idle > 10m — escalates once.
	out2, code := runCaptured(t, func() int {
		return Commands["watch"]([]string{"-ttl", "10m"})
	})
	if code != 0 {
		t.Fatalf("custom TTL pass exit = %d\n%s", code, out2)
	}
	if !strings.Contains(out2, "FOUNDRY: watch: escalated #42 (stale)") {
		t.Errorf("custom TTL did not escalate the idle claim:\n%s", out2)
	}
	if countExec("label") != 1 {
		t.Errorf("label calls after custom pass = %d, want 1", countExec("label"))
	}

	// Active at the custom TTL: only the lease is fresh (journal aged
	// back), so 10m must not park it — and no second escalation.
	age(t, lease, time.Now())
	ageJournal(t, l.Path(), idle)
	age(t, l.Path(), idle)
	out3, code := runCaptured(t, func() int {
		return Commands["watch"]([]string{"-ttl", "10m"})
	})
	if code != 0 {
		t.Fatalf("active pass exit = %d\n%s", code, out3)
	}
	if strings.Contains(out3, "escalated #42") {
		t.Errorf("active claim escalated at custom TTL:\n%s", out3)
	}
	if countExec("label") != 1 {
		t.Errorf("label calls after active pass = %d, want still 1", countExec("label"))
	}
}

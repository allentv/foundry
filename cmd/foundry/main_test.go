package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/board"
)

func TestNoArgsPrintsUsageAndExitsZero(t *testing.T) {
	if got := run(nil); got != 0 {
		t.Fatalf("run(nil) = %d, want 0", got)
	}
}

func TestUnknownCliCommandFails(t *testing.T) {
	if got := run([]string{"definitely-not-a-command"}); got != 1 {
		t.Fatalf("unknown command exit = %d, want 1", got)
	}
}

func TestDispatchWithoutSubcommandFails(t *testing.T) {
	if got := run([]string{"dispatch"}); got != 1 {
		t.Fatalf("dispatch without subcommand exit = %d, want 1", got)
	}
}

func TestUnknownDispatchCommandFails(t *testing.T) {
	if got := run([]string{"dispatch", "definitely-not-a-command"}); got != 1 {
		t.Fatalf("unknown dispatch command exit = %d, want 1", got)
	}
}

func TestHelpRoutesToUsage(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		if got := run([]string{arg}); got != 0 {
			t.Fatalf("run(%q) = %d, want 0", arg, got)
		}
	}
}

// TestDashboardResolvesThroughBoardRegistry pins the third registry:
// dashboard must be registered by internal/board's init() and routed to
// by run(), not fall through to the unknown-command fallback.
func TestDashboardResolvesThroughBoardRegistry(t *testing.T) {
	fn, ok := board.Commands["dashboard"]
	if !ok || fn == nil {
		t.Fatal(`board.Commands["dashboard"] missing — dashboard registers via init()`)
	}

	code, stderr := captureRun(t, []string{"dashboard"})
	if code != 1 {
		t.Errorf("run(dashboard) = %d, want 1 (usage, no repos)", code)
	}
	if !strings.Contains(stderr, "usage: allentv-foundry dashboard") {
		t.Errorf("stderr = %q, want dashboard usage", stderr)
	}
	if strings.Contains(stderr, "unknown command") {
		t.Errorf("stderr = %q, dashboard must not hit the unknown-command fallback", stderr)
	}
}

// captureRun runs the dispatcher with os.Stderr redirected.
func captureRun(t *testing.T, args []string) (int, string) {
	t.Helper()
	er, ew, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = ew
	code := run(args)
	os.Stderr = old
	_ = ew.Close()
	errOut, _ := io.ReadAll(er)
	_ = er.Close()
	return code, string(errOut)
}

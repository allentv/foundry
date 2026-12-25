package main

import "testing"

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

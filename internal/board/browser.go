package board

import (
	"fmt"
	"os"
	"runtime"

	"github.com/allentv/foundry/internal/execx"
)

// Browser auto-open (spec: "Interactive start opens the browser",
// design decision D6): after a successful bind, UI mode opens the
// system browser at the printed URL — but only when stdout is a
// terminal. Redirected output (tests, sandbox, CI, pipes) must stay
// byte-identical to a print-only start, so the gate is part of the
// seam, not of the caller.

// stdoutIsTTY reports whether stdout is a character device (an
// interactive terminal). Swappable so tests can fake the interactive
// case; the default is the real stat.
var stdoutIsTTY = func() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// openBrowser launches the system browser at url through the detached
// exec seam — best-effort by contract: an absent or failing opener
// must never change the start path or exit code (the URL is already
// printed). Swapped in tests alongside stdoutIsTTY.
var openBrowser = func(url string) {
	var argv []string
	switch runtime.GOOS {
	case "darwin":
		argv = []string{"open", url}
	case "windows":
		argv = []string{"cmd", "/c", "start", "", url}
	default:
		argv = []string{"xdg-open", url}
	}
	if err := execx.Start("", argv[0], os.DevNull, argv[1:]...); err != nil {
		fmt.Fprintf(os.Stderr, "allentv-foundry: cannot open the browser: %v\n", err)
	}
}

// maybeOpenBrowser is the one call site, from the bind callback: the
// URL print happens first and unconditionally; the open is attempted
// only on a terminal (spec: "Non-interactive start only prints").
func maybeOpenBrowser(url string) {
	if !stdoutIsTTY() {
		return
	}
	openBrowser(url)
}

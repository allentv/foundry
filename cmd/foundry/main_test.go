package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/board"
	"github.com/allentv/foundry/internal/execx"
)

// Task 2.3 — BREAKING: bare invocation with an empty or missing target
// registry fails fast as dashboard does: full usage, the usage error,
// exit 1, and no port ever bound.
func TestNoArgsWithoutRegistryFailsFast(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	addrs := swapBoardServe(t)
	code, stdout, stderr := captureRunOut(t, nil)
	if code != 1 {
		t.Errorf("run(nil) = %d, want 1 (no recorded targets)", code)
	}
	if !strings.Contains(stdout, "Usage:") {
		t.Errorf("stdout = %q, want the usage block", stdout)
	}
	if want := "allentv-foundry: usage: allentv-foundry dashboard <repo>... [--port N]\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if len(*addrs) != 0 {
		t.Errorf("listener attempted at %v — no port may bind", *addrs)
	}
}

// Task 2.3 — a registry naming an existing checkout serves the
// dashboard at the default port and prints the URL.
func TestNoArgsWithRegistryServesDashboard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	writeRegistryFile(t, dir+"\n")
	swapGitSeam(t)
	addrs := swapBoardServe(t)

	code, stdout, stderr := captureRunOut(t, nil)
	if code != 0 {
		t.Fatalf("run(nil) = %d, want 0 (stderr %q)", code, stderr)
	}
	if want := "http://127.0.0.1:7417\n"; stdout != want {
		t.Errorf("stdout = %q, want the printed URL %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if len(*addrs) != 1 || (*addrs)[0] != "127.0.0.1:7417" {
		t.Errorf("bound addrs = %v, want [127.0.0.1:7417]", *addrs)
	}
}

// Task 2.4 — a registry whose only line is a deleted checkout fails
// fast with usage: skip-with-warning, zero valid lines, no bind.
func TestNoArgsWithOnlyStaleRegistryFailsFast(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	gone := t.TempDir() + "/deleted-checkout"
	writeRegistryFile(t, gone+"\n")
	swapGitSeam(t)
	addrs := swapBoardServe(t)

	code, stdout, stderr := captureRunOut(t, nil)
	if code != 1 {
		t.Errorf("run(nil) = %d, want 1 (every recorded target stale)", code)
	}
	if !strings.Contains(stdout, "Usage:") {
		t.Errorf("stdout = %q, want the usage block", stdout)
	}
	if !strings.Contains(stderr, "allentv-foundry: skipping stale target: "+gone) {
		t.Errorf("stderr = %q, want the stale-line warning", stderr)
	}
	if !strings.Contains(stderr, "allentv-foundry: usage: allentv-foundry dashboard") {
		t.Errorf("stderr = %q, want the dashboard usage error", stderr)
	}
	if len(*addrs) != 0 {
		t.Errorf("listener attempted at %v — no port may bind", *addrs)
	}
}

// swapBoardServe swaps board's serving seam: the default fake invokes
// onBound (what production does once the listener is up) and records
// every address so tests can assert no listener was ever attempted.
func swapBoardServe(t *testing.T) *[]string {
	t.Helper()
	addrs := &[]string{}
	old := board.ServeHTTP
	board.ServeHTTP = func(addr string, h http.Handler, onBound func()) error {
		*addrs = append(*addrs, addr)
		onBound()
		return nil
	}
	t.Cleanup(func() { board.ServeHTTP = old })
	return addrs
}

// swapGitSeam fakes the read-only git reads the registry boot performs:
// a checkout guard passes and the origin remote resolves to acme/api.
func swapGitSeam(t *testing.T) {
	t.Helper()
	old := execx.Capture
	execx.Capture = func(dir, name string, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		switch joined {
		case "rev-parse --git-dir":
			return "", nil
		case "ls-remote --get-url origin":
			return "https://github.com/acme/api.git", nil
		default:
			t.Errorf("unexpected capture: %s %v", name, args)
			return "", nil
		}
	}
	t.Cleanup(func() { execx.Capture = old })
}

// writeRegistryFile writes the target registry under XDG_CONFIG_HOME
// (tests set it to a temp dir first).
func writeRegistryFile(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "foundry", "targets")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// captureRunOut runs the dispatcher with both streams redirected.
func captureRunOut(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	or, ow, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	er, ew, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = ow, ew
	code := run(args)
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = ow.Close()
	_ = ew.Close()
	out, _ := io.ReadAll(or)
	errOut, _ := io.ReadAll(er)
	_ = or.Close()
	_ = er.Close()
	return code, string(out), string(errOut)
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

package dispatch

import (
	"io"
	"os"
	"sync"
	"testing"

	"github.com/allentv/foundry/internal/execx"
)

// call records one invocation made through the execx seam.
type call struct {
	kind string // "exec" (ExecInherit) or "capture" (Capture)
	dir  string
	name string
	args []string
}

// swapSeam installs recording fakes over execx's runner seams and restores
// them when the test finishes (design decision 4). onExec/onCapture may be
// nil: the defaults record the call and return 0 / "" with no error.
func swapSeam(t *testing.T, onExec func(c call) int, onCapture func(c call) (string, error)) *[]call {
	t.Helper()
	var mu sync.Mutex
	calls := &[]call{}
	// Appends are mutex-guarded: pool workers record concurrently (task
	// 3.2); reads of the slice happen after the run, ordered by the
	// pool's WaitGroup.
	record := func(c call) {
		mu.Lock()
		*calls = append(*calls, c)
		mu.Unlock()
	}
	oldExec, oldCapture := execx.ExecInherit, execx.Capture
	execx.ExecInherit = func(dir, name string, args ...string) int {
		c := call{"exec", dir, name, args}
		record(c)
		if onExec != nil {
			return onExec(c)
		}
		return 0
	}
	execx.Capture = func(dir, name string, args ...string) (string, error) {
		c := call{"capture", dir, name, args}
		record(c)
		if onCapture != nil {
			return onCapture(c)
		}
		return "", nil
	}
	t.Cleanup(func() {
		execx.ExecInherit, execx.Capture = oldExec, oldCapture
	})
	return calls
}

// runCaptured runs fn with os.Stdout redirected into a pipe and returns
// everything it printed plus fn's exit code.
func runCaptured(t *testing.T, fn func() int) (string, int) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	code := func() (code int) {
		defer func() {
			_ = w.Close()
			os.Stdout = old
		}()
		return fn()
	}()
	out := <-done
	_ = r.Close()
	return out, code
}

// runCmd invokes a registered dispatch command with its stdout captured.
func runCmd(t *testing.T, name string) (string, int) {
	t.Helper()
	fn, ok := Commands[name]
	if !ok {
		t.Fatalf("dispatch command %q not registered", name)
	}
	return runCaptured(t, func() int { return fn(nil) })
}

// isCall reports whether c is exactly kind/name with exactly args.
func isCall(c call, kind, name string, args ...string) bool {
	if c.kind != kind || c.name != name || len(c.args) != len(args) {
		return false
	}
	for i := range args {
		if c.args[i] != args[i] {
			return false
		}
	}
	return true
}

// wantCall asserts the full shape of one recorded call. An empty dir skips
// the directory check (claim's git calls use the process directory and -C).
func wantCall(t *testing.T, c call, kind, dir, name string, args ...string) {
	t.Helper()
	if !isCall(c, kind, name, args...) || (dir != "" && c.dir != dir) {
		t.Fatalf("call = %s dir=%q %s %q\nwant = %s dir=%q %s %q",
			c.kind, c.dir, c.name, c.args, kind, dir, name, args)
	}
}

// indexWhere returns the position of the first matching call, else -1.
func indexWhere(calls []call, pred func(call) bool) int {
	for i, c := range calls {
		if pred(c) {
			return i
		}
	}
	return -1
}

// countWhere counts matching calls.
func countWhere(calls []call, pred func(call) bool) int {
	n := 0
	for _, c := range calls {
		if pred(c) {
			n++
		}
	}
	return n
}

// hasArg reports whether any argument equals s.
func hasArg(args []string, s string) bool {
	for _, a := range args {
		if a == s {
			return true
		}
	}
	return false
}

// flagValue returns the value following flag in args, or "".
func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestCommandInventory(t *testing.T) {
	want := map[string]bool{
		"claim":         true,
		"gate":          true,
		"triage-decide": true,
		"open-pr":       true,
		"review-decide": true,
		"report":        true,
		"evaluate":      true,
		"watch":         true,
		"recover":       true,
		"prune":         true,
		"context":       true,
	}
	if len(Commands) != len(want) {
		t.Fatalf("Commands has %d entries, want %d: %v", len(Commands), len(want), Commands)
	}
	for name := range want {
		if _, ok := Commands[name]; !ok {
			t.Errorf("dispatch command %q not registered", name)
		}
	}
}

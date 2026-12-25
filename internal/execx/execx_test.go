package execx

import (
	"strings"
	"testing"
)

// Recorder captures forwarded arguments; installed as the seam and restored
// automatically (task 1.1: argv/env/dir are forwarded exactly).
type recorder struct {
	dir  string
	name string
	args []string
	out  string // last Capture stdout
	err  error  // last Capture error
}

// swapExec installs recording fakes over both seams and restores them.
// whenCapture is optional; a nil Capture records argv and returns "" .
func swapExec(t *testing.T, code int, whenCapture func(r *recorder) (string, error)) *recorder {
	t.Helper()
	r := &recorder{}
	old := ExecInherit
	ExecInherit = func(dir, name string, args ...string) int {
		r.dir, r.name, r.args = dir, name, args
		return code
	}
	oldCap := Capture
	Capture = func(dir, name string, args ...string) (string, error) {
		r.dir, r.name, r.args = dir, name, args
		if whenCapture == nil {
			r.out, r.err = "", nil
		} else {
			r.out, r.err = whenCapture(r)
		}
		return r.out, r.err
	}
	t.Cleanup(func() { ExecInherit = old; Capture = oldCap })
	return r
}

func TestExecInheritForwardsDirNameArgsAndExitCode(t *testing.T) {
	r := swapExec(t, 3, nil)
	if got := ExecInherit("/tmp/work", "gh", "issue", "view", "42"); got != 3 {
		t.Fatalf("exit code = %d, want 3", got)
	}
	if r.dir != "/tmp/work" || r.name != "gh" {
		t.Fatalf("forwarded dir/name = %q/%q", r.dir, r.name)
	}
	if len(r.args) != 3 || r.args[0] != "issue" || r.args[2] != "42" {
		t.Fatalf("forwarded args = %#v", r.args)
	}
}

func TestCaptureForwardsAndReturnsStdout(t *testing.T) {
	r := swapExec(t, 0, func(*recorder) (string, error) { return "hello", nil })
	out, err := Capture("/w", "git", "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out != "hello" {
		t.Fatalf("captured = %q, want hello", out)
	}
	if r.dir != "/w" || r.name != "git" || len(r.args) != 2 {
		t.Fatalf("forwarded = %q %q %#v", r.dir, r.name, r.args)
	}
}

func TestDefaultSeamPassesEnvironmentThrough(t *testing.T) {
	t.Setenv("EXECX_PROBE", "probe-value")
	out, err := Capture("", "sh", "-c", "printf '%s' \"$EXECX_PROBE\"")
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	if out != "probe-value" {
		t.Fatalf("stdout = %q, want probe-value (parent env must pass through)", out)
	}
}

func TestDefaultCaptureReportsNonZeroExit(t *testing.T) {
	_, err := Capture("", "sh", "-c", "echo boom >&2; exit 4")
	if err == nil {
		t.Fatal("expected error for exit 4")
	}
	if !strings.Contains(err.Error(), "exit 4") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error should carry exit code and stderr: %v", err)
	}
}

func TestEnvOr(t *testing.T) {
	t.Setenv("EXECX_OR", "set")
	if got := EnvOr("EXECX_OR", "def"); got != "set" {
		t.Fatalf("EnvOr set = %q", got)
	}
	if got := EnvOr("EXECX_OR_MISSING", "def"); got != "def" {
		t.Fatalf("EnvOr missing = %q", got)
	}
}

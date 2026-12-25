// Package execx provides the process-execution seam shared by the cli,
// dispatch, and board command packages. ExecInherit, Capture, and Start
// are package-level function variables so tests swap them for
// recorders/fakes without PATH stubbing (design decision #4; Start added
// by openspec change add-board-actions).
package execx

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ExecFunc runs name with dir as cwd and the process stdio attached,
// returning the child's exit code (127 when the binary is missing).
type ExecFunc func(dir, name string, args ...string) int

// CaptureFunc runs name with dir as cwd and returns trimmed stdout;
// a non-zero exit yields an error carrying the exit code and stderr tail.
type CaptureFunc func(dir, name string, args ...string) (string, error)

// ExecInherit and Capture are the live seams; tests replace and restore them.
var (
	ExecInherit ExecFunc    = execInheritDefault
	Capture     CaptureFunc = captureDefault
)

func execInheritDefault(dir, name string, args ...string) int {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "FOUNDRY: %s: %v\n", name, err)
		return 127
	}
	return 0
}

func captureDefault(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	stdout := strings.TrimRight(out.String(), "\n")
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return stdout, fmt.Errorf("%s %s: exit %d: %s",
				name, strings.Join(args, " "), ee.ExitCode(), strings.TrimSpace(errBuf.String()))
		}
		return stdout, fmt.Errorf("%s: %w", name, err)
	}
	return stdout, nil
}

// RequireEnv returns the value of key, or fails the dispatch command with a
// FOUNDRY-prefixed message and exit 1 when it is unset or empty.
func RequireEnv(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		fmt.Fprintf(os.Stderr, "FOUNDRY: environment variable not set: %s\n", key)
		os.Exit(1)
	}
	return v
}

// EnvOr returns the value of key, or def when unset or empty.
func EnvOr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

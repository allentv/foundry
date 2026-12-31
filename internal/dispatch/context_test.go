package dispatch

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/execx"
)

// runContextBoth runs runContext with os.Stdout and os.Stderr each
// redirected into a pipe, returning the exit code, stdout, stderr.
func runContextBoth(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	re, we, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	os.Stdout, os.Stderr = wo, we
	code := runContext(args)
	_ = wo.Close()
	_ = we.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	out, _ := io.ReadAll(ro)
	errOut, _ := io.ReadAll(re)
	return code, string(out), string(errOut)
}

// swapCapture points execx.Capture at respond for the test duration
// and returns the recorder of every invocation.
func swapCapture(t *testing.T, respond func(dir, name string, args ...string) (string, error)) *[][]string {
	t.Helper()
	var calls [][]string
	old := execx.Capture
	execx.Capture = func(dir, name string, args ...string) (string, error) {
		calls = append(calls, append([]string{name}, args...))
		return respond(dir, name, args...)
	}
	t.Cleanup(func() { execx.Capture = old })
	return &calls
}

func setContextEnv(t *testing.T) string {
	t.Helper()
	target := t.TempDir()
	t.Setenv("TARGET_REPO", target)
	t.Setenv("ISSUE", "7")
	return target
}

func TestContextDepthValidationRefusesBeforeRunning(t *testing.T) {
	setContextEnv(t)
	calls := swapCapture(t, func(dir, name string, args ...string) (string, error) {
		t.Errorf("no process may run for an invalid depth: %s %v", name, args)
		return "", nil
	})

	code, out, errOut := runContextBoth(t, []string{"-depth", "full"})
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if out != "" {
		t.Errorf("stdout must stay empty on refusal, got %q", out)
	}
	if !strings.Contains(errOut, "-depth must be shallow or pack") {
		t.Errorf("usage error must name valid values, got %q", errOut)
	}
	if len(*calls) != 0 {
		t.Errorf("invalid depth must run nothing, ran %v", *calls)
	}
}

func TestContextInvalidLimitRefused(t *testing.T) {
	setContextEnv(t)
	code, _, errOut := runContextBoth(t, []string{"-limit", "0"})
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "-limit must be positive") {
		t.Errorf("want limit refusal, got %q", errOut)
	}
}

func TestContextUnknownFlagRefused(t *testing.T) {
	setContextEnv(t)
	code, _, _ := runContextBoth(t, []string{"-bogus"})
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
}

func TestContextShallowIsByteCompatible(t *testing.T) {
	setContextEnv(t)
	fixture := `{"title":"T","body":"B","labels":[{"name":"l"}]}`
	calls := swapCapture(t, func(dir, name string, args ...string) (string, error) {
		want := []string{"issue", "view", "7", "--json", "title,body,labels"}
		if len(args) != len(want) {
			t.Errorf("shallow query = %v, want %v", args, want)
			return "", nil
		}
		for i := range want {
			if args[i] != want[i] {
				t.Errorf("shallow query = %v, want %v", args, want)
				break
			}
		}
		return fixture, nil
	})

	code, out, errOut := runContextBoth(t, nil)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, errOut)
	}
	if out != fixture+"\n" {
		t.Errorf("stdout not byte-compatible with gh output:\n got %q\nwant %q", out, fixture+"\n")
	}
	if strings.Contains(out, "FOUNDRY") {
		t.Error("stdout must carry no FOUNDRY lines (it feeds agent stdin)")
	}
	if !strings.Contains(errOut, "FOUNDRY: context issue=7 depth=shallow sections=1 related=0 bytes=") {
		t.Errorf("stderr missing footprint line: %q", errOut)
	}
	if len(*calls) != 1 {
		t.Errorf("shallow must make one gh call, made %d: %v", len(*calls), *calls)
	}
}

func TestContextPackWithoutCredentialRefused(t *testing.T) {
	setContextEnv(t)
	calls := swapCapture(t, func(dir, name string, args ...string) (string, error) {
		if name == "gh" {
			return "", os.ErrPermission // no usable login
		}
		return "", nil
	})

	code, out, errOut := runContextBoth(t, []string{"-depth", contextpackDepthPack})
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if out != "" {
		t.Errorf("no pack may be emitted without a credential, got %q", out)
	}
	if !strings.Contains(errOut, "FOUNDRY: context refused:") || !strings.Contains(errOut, "credential") {
		t.Errorf("refusal must name the missing credential: %q", errOut)
	}
	// Exactly the preflight ran — no issue read, no git, no external fetch.
	if len(*calls) != 1 || (*calls)[0][1] != "api" || (*calls)[0][2] != "user" {
		t.Errorf("only gh api user may run before refusal, ran %v", *calls)
	}
}

// contextpackDepthPack mirrors contextpack.DepthPack without importing
// the package into this file's assertion literals.
const contextpackDepthPack = "pack"

func TestContextPackStdoutCarriesOnlyPack(t *testing.T) {
	setContextEnv(t)
	swapCapture(t, func(dir, name string, args ...string) (string, error) {
		switch {
		case name == "git":
			return "https://github.com/acme/repo.git", nil
		case len(args) >= 2 && args[0] == "api" && args[1] == "user":
			return "allen", nil
		case len(args) >= 2 && args[0] == "issue" && args[1] == "view":
			return `{"title":"T","body":"B","labels":[],"state":"OPEN"}`, nil
		case len(args) >= 2 && args[0] == "api" && args[1] == "graphql":
			return `{"data":{"repository":{"issue":{"timelineItems":{"nodes":[]}}}}}`, nil
		case len(args) > 3 && args[0] == "api" && args[3] == "search/issues":
			return `{"total_count":0,"items":[]}`, nil
		}
		return "", nil
	})

	code, out, errOut := runContextBoth(t, []string{"-depth", "pack"})
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, errOut)
	}
	if strings.Contains(out, "FOUNDRY") {
		t.Error("stdout must carry only pack content")
	}
	for _, want := range []string{"# Deep context pack — issue 7", "## Current issue", "## Related work", "## Run history"} {
		if !strings.Contains(out, want) {
			t.Errorf("pack missing %q", want)
		}
	}
	if !strings.Contains(errOut, "FOUNDRY: context issue=7 depth=pack sections=3 related=0 bytes=") {
		t.Errorf("stderr missing footprint: %q", errOut)
	}
}

package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gateUnsetMsg = "FOUNDRY_GATE: MISCONFIGURED FOUNDRY_GATES_CONF not set (path to the checks conf — kept outside the target repo, e.g. foundry/gates.conf)"

// unsetEnv removes key from the process environment for the duration of the
// test (t.Setenv can only set, never unset).
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	old, had := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unsetenv %s: %v", key, err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func writeConf(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gates.conf")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write conf: %v", err)
	}
	return p
}

// assertGate runs gate and checks the exact stdout line and exit code.
func assertGate(t *testing.T, wantLine string, wantCode int) {
	t.Helper()
	out, code := runCmd(t, "gate")
	if out != wantLine+"\n" {
		t.Errorf("stdout = %q, want %q", out, wantLine+"\n")
	}
	if code != wantCode {
		t.Errorf("exit = %d, want %d", code, wantCode)
	}
}

// Task 1.2: the fail-closed matrix — unset/missing/empty/malformed conf all
// yield a MISCONFIGURED verdict with exit 2 and run no checks
// (spec: gate-checks, "Fail closed on unusable configuration").
func TestGateMisconfiguredMatrix(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		unsetEnv(t, "FOUNDRY_GATES_CONF")
		calls := swapSeam(t, nil, nil)
		assertGate(t, gateUnsetMsg, 2)
		if len(*calls) != 0 {
			t.Errorf("gate ran %d commands, want 0", len(*calls))
		}
	})

	t.Run("empty value", func(t *testing.T) {
		t.Setenv("FOUNDRY_GATES_CONF", "")
		calls := swapSeam(t, nil, nil)
		assertGate(t, gateUnsetMsg, 2)
		if len(*calls) != 0 {
			t.Errorf("gate ran %d commands, want 0", len(*calls))
		}
	})

	t.Run("missing file", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "absent.conf")
		t.Setenv("FOUNDRY_GATES_CONF", missing)
		calls := swapSeam(t, nil, nil)
		assertGate(t, "FOUNDRY_GATE: MISCONFIGURED missing="+missing, 2)
		if len(*calls) != 0 {
			t.Errorf("gate ran %d commands, want 0", len(*calls))
		}
	})

	t.Run("empty file", func(t *testing.T) {
		conf := writeConf(t, "")
		t.Setenv("FOUNDRY_GATES_CONF", conf)
		calls := swapSeam(t, nil, nil)
		assertGate(t, "FOUNDRY_GATE: MISCONFIGURED no checks in "+conf, 2)
		if len(*calls) != 0 {
			t.Errorf("gate ran %d commands, want 0", len(*calls))
		}
	})

	t.Run("comments only", func(t *testing.T) {
		conf := writeConf(t, "# nothing here\n\n# still nothing\n")
		t.Setenv("FOUNDRY_GATES_CONF", conf)
		calls := swapSeam(t, nil, nil)
		assertGate(t, "FOUNDRY_GATE: MISCONFIGURED no checks in "+conf, 2)
		if len(*calls) != 0 {
			t.Errorf("gate ran %d commands, want 0", len(*calls))
		}
	})

	// A malformed line exits 2 without running any check — including when
	// valid checks precede it (spec: gate-checks, "Malformed check line").
	malformed := []struct{ name, content, badLine string }{
		{"no equals sign", "run the tests\n", "run the tests"},
		{"empty name", "=true\n", "=true"},
		{"empty command", "test=\n", "test="},
		{"valid then malformed", "good=true\nbroken line\n", "broken line"},
	}
	for _, tc := range malformed {
		t.Run("malformed: "+tc.name, func(t *testing.T) {
			conf := writeConf(t, tc.content)
			t.Setenv("FOUNDRY_GATES_CONF", conf)
			calls := swapSeam(t, nil, nil)
			assertGate(t, "FOUNDRY_GATE: MISCONFIGURED malformed line in "+conf+": "+tc.badLine, 2)
			if len(*calls) != 0 {
				t.Errorf("gate ran %d checks before failing closed, want 0", len(*calls))
			}
		})
	}
}

// Task 1.2: all checks pass -> exit 0 with PASS checks=<n> and one OK line
// per check (spec: gate-checks, "All checks pass").
func TestGateAllChecksPass(t *testing.T) {
	conf := writeConf(t, "unit=go test ./...\ngofmt=gofmt -l .\n")
	t.Setenv("FOUNDRY_GATES_CONF", conf)
	calls := swapSeam(t, nil, nil)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	out, code := runCmd(t, "gate")
	want := "gate: unit OK\ngate: gofmt OK\nFOUNDRY_GATE: PASS checks=2\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
	if len(*calls) != 2 {
		t.Fatalf("gate ran %d commands, want 2", len(*calls))
	}
	for i, cmd := range []string{"go test ./...", "gofmt -l ."} {
		wantCall(t, (*calls)[i], "exec", wd, "sh", "-c", cmd)
	}
}

// Task 1.2: one failing check -> exit 1 with FAIL failed=<n> checks=<n> and
// per-check gate: lines; remaining checks still run (spec: gate-checks,
// "One check fails").
func TestGateOneCheckFails(t *testing.T) {
	conf := writeConf(t, "good=true\nbad=false\n")
	t.Setenv("FOUNDRY_GATES_CONF", conf)
	calls := swapSeam(t, func(c call) int {
		if hasArg(c.args, "false") {
			return 1
		}
		return 0
	}, nil)

	out, code := runCmd(t, "gate")
	want := "gate: good OK\ngate: bad FAIL\nFOUNDRY_GATE: FAIL failed=1 checks=2\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if len(*calls) != 2 {
		t.Errorf("gate ran %d commands, want 2 (a failed check must not stop the run)", len(*calls))
	}
}

// Spec: gate-checks, "Checks run in the worktree" — commands execute with
// the invocation's working directory. This one runs a real shell through
// the default seam: the check only passes if sh inherits the test's cwd.
func TestGateChecksRunInCallerWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := writeConf(t, "here=test -f marker.txt\n")
	t.Setenv("FOUNDRY_GATES_CONF", conf)
	t.Chdir(dir)

	out, code := runCmd(t, "gate")
	if code != 0 {
		t.Errorf("exit = %d, want 0 (check did not run in %s); stdout = %q", code, dir, out)
	}
	if !strings.Contains(out, "gate: here OK\n") {
		t.Errorf("stdout = %q, want a gate: here OK line", out)
	}
}

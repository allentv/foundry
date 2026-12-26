package cli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestRootDirFOUNDRY_ROOTOverride verifies the env override wins — it is
// returned verbatim, with no executable-relative lookup or marker check.
func TestRootDirFOUNDRY_ROOTOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "some-checkout") // no dagu/ inside
	t.Setenv("FOUNDRY_ROOT", override)
	if got := RootDir(); got != override {
		t.Fatalf("RootDir() = %q, want %q", got, override)
	}
}

// TestRootDirExecutableResolution re-executes the test binary from a copied
// location to exercise os.Executable-based resolution: the checkout is two
// directory levels above <root>/bin/<exe>, validated by the dagu/ marker,
// and symlinks are followed.
func TestRootDirExecutableResolution(t *testing.T) {
	const childEnv = "FOUNDRY_CLI_ROOT_CHILD"
	if os.Getenv(childEnv) == "1" {
		// Child mode: perform the assertion (or die with the oracle
		// message) in this process and let the test framework exit.
		want := os.Getenv("FOUNDRY_CLI_ROOT_WANT")
		if got := RootDir(); got != want {
			t.Fatalf("RootDir() = %q, want %q", got, want)
		}
		return
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// copyExe places a runnable copy of this test binary at <dir>/<name>.
	copyExe := func(dir, name string) string {
		t.Helper()
		dst := filepath.Join(dir, name)
		src, err := os.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = src.Close() }()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(out, src); err != nil {
			_ = out.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
		return dst
	}

	// runChild executes the binary at bin with FOUNDRY_ROOT stripped from
	// the environment and returns combined output + exit code.
	runChild := func(bin, want string) (string, int) {
		t.Helper()
		cmd := exec.Command(bin, "-test.run=^TestRootDirExecutableResolution$")
		var env []string
		for _, e := range os.Environ() {
			if strings.HasPrefix(e, "FOUNDRY_ROOT=") ||
				strings.HasPrefix(e, "FOUNDRY_CLI_ROOT_CHILD=") ||
				strings.HasPrefix(e, "FOUNDRY_CLI_ROOT_WANT=") {
				continue
			}
			env = append(env, e)
		}
		env = append(env, childEnv+"=1", "FOUNDRY_CLI_ROOT_WANT="+want)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		code := 0
		if err != nil {
			ee, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("running %s: %v", bin, err)
			}
			code = ee.ExitCode()
		}
		return string(out), code
	}

	// resolved returns the symlink-resolved checkout path, the value
	// RootDir derives from a fully resolved executable path.
	resolved := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}

	t.Run("checkout marker present", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "dagu"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		bin := copyExe(filepath.Join(root, "bin"), "foundry")
		out, code := runChild(bin, resolved(root))
		if code != 0 {
			t.Errorf("child exit = %d, want 0; output:\n%s", code, out)
		}
	})

	t.Run("symlinked install", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "dagu"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		bin := copyExe(filepath.Join(root, "bin"), "foundry")
		link := filepath.Join(t.TempDir(), "allentv-foundry")
		if err := os.Symlink(bin, link); err != nil {
			t.Fatal(err)
		}
		out, code := runChild(link, resolved(root))
		if code != 0 {
			t.Errorf("child exit = %d, want 0; output:\n%s", code, out)
		}
	})

	t.Run("missing dagu marker fails", func(t *testing.T) {
		root := t.TempDir() // deliberately no dagu/ dir
		if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		bin := copyExe(filepath.Join(root, "bin"), "foundry")
		out, code := runChild(bin, "")
		if code != 1 {
			t.Errorf("child exit = %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "does not look like a foundry checkout (no dagu/ dir)") {
			t.Errorf("output missing the marker failure message:\n%s", out)
		}
	})
}

// TestUsageListsEveryCommand pins the top-level help text the main
// dispatcher prints for no-args, help, and unknown commands.
func TestUsageListsEveryCommand(t *testing.T) {
	_, out := captureStdout(t, func() int { Usage(); return 0 })
	for _, want := range []string{
		"allentv-foundry — local-first software factory",
		// Task 2.5: bare invocation is UI mode (add-ui-mode BREAKING).
		"allentv-foundry                              no args: serve the board UI from the recorded targets",
		"allentv-foundry doctor",
		"allentv-foundry issue     <repo> <title>",
		"allentv-foundry triage    <repo> <issue>",
		"allentv-foundry implement <repo> <issue>",
		"allentv-foundry review    <repo> <pr>",
		"allentv-foundry report    <repo>",
		// Task 2.3: target registry entry points (add-target-onboarding).
		"allentv-foundry target add    <path>",
		"allentv-foundry target remove <target>",
		"allentv-foundry upgrade",
		"allentv-foundry help | version",
		"--dry",
		"--body-file FILE",
		"--gates FILE",
		"--stop-if N",
		"--base NAME",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("usage missing %q", want)
		}
	}
}

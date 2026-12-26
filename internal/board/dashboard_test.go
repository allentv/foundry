package board

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// swapServe replaces the serving seam, recording every addr it was called
// with — guard-path tests assert the list stays empty (no listener
// attempt), success tests assert the bound address. The default fake
// invokes onBound, so tests see exactly what production prints once the
// listener is up.
func swapServe(t *testing.T, fn func(addr string, h http.Handler, onBound func()) error) *[]string {
	t.Helper()
	addrs := &[]string{}
	old := ServeHTTP
	ServeHTTP = func(addr string, h http.Handler, onBound func()) error {
		*addrs = append(*addrs, addr)
		if fn != nil {
			return fn(addr, h, onBound)
		}
		onBound()
		return nil
	}
	t.Cleanup(func() { ServeHTTP = old })
	return addrs
}

// runCapture runs fn with os.Stdout/os.Stderr redirected, returning the
// exit code plus captured stdout and stderr.
func runCapture(t *testing.T, fn func() int) (int, string, string) {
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
	code := fn()
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = ow.Close()
	_ = ew.Close()
	out, _ := io.ReadAll(or)
	errOut, _ := io.ReadAll(er)
	_ = or.Close()
	_ = er.Close()
	return code, string(out), string(errOut)
}

// Task 3.3: with no repo arguments dashboard prints per-command usage to
// stderr and exits 1 without ever attempting to bind a port.
func TestDashboardNoArgsUsageWithoutServing(t *testing.T) {
	addrs := swapServe(t, nil)
	code, stdout, stderr := runCapture(t, func() int { return cmdDashboard(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "allentv-foundry: usage: allentv-foundry dashboard <repo>... [--port N]\n"
	if stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty (no URL without a bind)", stdout)
	}
	if len(*addrs) != 0 {
		t.Errorf("listener attempted at %v", *addrs)
	}
}

// Task 3.3 guard paths: a repo argument that is not a git checkout fails
// fast in the allentv-foundry: guard style, before any port is bound.
func TestDashboardRejectsNonCheckout(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-dir")

	t.Run("not a directory", func(t *testing.T) {
		addrs := swapServe(t, nil)
		code, _, stderr := runCapture(t, func() int {
			return cmdDashboard([]string{missing})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		want := "allentv-foundry: not a directory: " + missing + "\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
		if len(*addrs) != 0 {
			t.Errorf("listener attempted at %v", *addrs)
		}
	})

	t.Run("not a git repository", func(t *testing.T) {
		dir := t.TempDir()
		swapCapture(t, func(c call) (string, error) {
			return "", errors.New("not a git repository")
		})
		addrs := swapServe(t, nil)
		code, _, stderr := runCapture(t, func() int {
			return cmdDashboard([]string{dir})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		want := "allentv-foundry: not a git repository: " + dir + "\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
		if len(*addrs) != 0 {
			t.Errorf("listener attempted at %v", *addrs)
		}
	})

	t.Run("no origin remote", func(t *testing.T) {
		dir := t.TempDir()
		swapCapture(t, func(c call) (string, error) {
			// git ls-remote --get-url echoes the name when unconfigured.
			if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
				return "origin", nil
			}
			return "", nil
		})
		addrs := swapServe(t, nil)
		code, _, stderr := runCapture(t, func() int {
			return cmdDashboard([]string{dir})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if !strings.Contains(stderr, "allentv-foundry: "+dir) ||
			!strings.Contains(stderr, "no origin remote") {
			t.Errorf("stderr = %q, want guard-prefixed no-origin message", stderr)
		}
		if len(*addrs) != 0 {
			t.Errorf("listener attempted at %v", *addrs)
		}
	})
}

// Task 3.3: --port must parse as an integer; anything else errors out
// with exit 1, still without binding.
func TestDashboardRejectsInvalidPort(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing value", []string{"--port"}},
		{"not a number", []string{"--port", "abc"}},
		{"zero", []string{"--port", "0"}},
		{"out of range", []string{"--port", "70000"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addrs := swapServe(t, nil)
			code, _, stderr := runCapture(t, func() int {
				return cmdDashboard(tc.args)
			})
			if code != 1 {
				t.Errorf("exit = %d, want 1", code)
			}
			want := "allentv-foundry: --port needs a number\n"
			if stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if len(*addrs) != 0 {
				t.Errorf("listener attempted at %v", *addrs)
			}
		})
	}

	t.Run("unknown option", func(t *testing.T) {
		addrs := swapServe(t, nil)
		code, _, stderr := runCapture(t, func() int {
			return cmdDashboard([]string{"--bogus"})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if stderr != "allentv-foundry: unknown option: --bogus\n" {
			t.Errorf("stderr = %q", stderr)
		}
		if len(*addrs) != 0 {
			t.Errorf("listener attempted at %v", *addrs)
		}
	})
}

// Task 3.3: valid targets bind the configured port on 127.0.0.1 and print
// the URL before serving; the default is 7417.
func TestDashboardBindsAndPrintsURL(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     func(dir string) []string
		wantAddr string
	}{
		{"default port", func(dir string) []string { return []string{dir} }, "127.0.0.1:7417"},
		{"explicit port", func(dir string) []string { return []string{dir, "--port", "7500"} }, "127.0.0.1:7500"},
		{"port before repos", func(dir string) []string { return []string{"--port", "8085", dir} }, "127.0.0.1:8085"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // a successful bind records the registry
			swapCapture(t, func(c call) (string, error) {
				if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
					return "https://github.com/acme/api.git", nil
				}
				return "", nil
			})
			addrs := swapServe(t, nil)
			code, stdout, stderr := runCapture(t, func() int {
				return cmdDashboard(tc.args(dir))
			})
			if code != 0 {
				t.Errorf("exit = %d, want 0 (stderr %q)", code, stderr)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			if want := "http://" + tc.wantAddr + "\n"; stdout != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			if len(*addrs) != 1 || (*addrs)[0] != tc.wantAddr {
				t.Errorf("bound addrs = %v, want [%s]", *addrs, tc.wantAddr)
			}
		})
	}
}

// Task 2.2: a successful start records the (absolutized) targets in the
// registry, one path per line.
func TestDashboardRecordsTargetRegistry(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := t.TempDir()
	swapCapture(t, func(c call) (string, error) {
		if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
			return "https://github.com/acme/api.git", nil
		}
		return "", nil
	})
	swapServe(t, nil)
	code, stdout, stderr := runCapture(t, func() int {
		return cmdDashboard([]string{dir})
	})
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if stdout == "" || stderr != "" {
		t.Errorf("stdout = %q, stderr = %q, want the URL only on stdout", stdout, stderr)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(xdg, "foundry", "targets"))
	if err != nil {
		t.Fatalf("registry not written: %v", err)
	}
	if want := abs + "\n"; string(raw) != want {
		t.Errorf("registry = %q, want %q", string(raw), want)
	}
}

// Task 2.2: the no-args fail-fast path binds nothing and writes no
// registry.
func TestDashboardNoArgsWritesNoRegistry(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	addrs := swapServe(t, nil)
	code, _, _ := runCapture(t, func() int { return cmdDashboard(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if len(*addrs) != 0 {
		t.Errorf("listener attempted at %v", *addrs)
	}
	if _, err := os.Stat(filepath.Join(xdg, "foundry", "targets")); !os.IsNotExist(err) {
		t.Errorf("registry stat = %v, want not-exist (no write on the fail-fast path)", err)
	}
}

// repoFromRemoteURL covers the remote-URL forms a checkout can carry.
func TestRepoFromRemoteURL(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"https://github.com/acme/api.git", "acme/api"},
		{"https://github.com/acme/api", "acme/api"},
		{"https://github.com/acme/api/", "acme/api"},
		{"https://user@github.com/acme/api.git", "acme/api"},
		{"git@github.com:acme/api.git", "acme/api"},
		{"git@github.com:acme/api", "acme/api"},
		{"ssh://git@github.com/acme/api.git", "acme/api"},
		{"git://github.com/acme/api.git", "acme/api"},
	} {
		got, err := repoFromRemoteURL(tc.raw)
		if err != nil {
			t.Errorf("repoFromRemoteURL(%q) error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("repoFromRemoteURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	for _, raw := range []string{"", "origin", "acme", "https://github.com"} {
		if got, err := repoFromRemoteURL(raw); err == nil {
			t.Errorf("repoFromRemoteURL(%q) = %q, want error", raw, got)
		}
	}
}

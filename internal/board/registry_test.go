package board

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Task 2.1 — write → read round-trip: recordTargets stores absolutized
// paths, one per line, and readRegistry returns them unchanged.
func TestRegistryRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dirs := []string{"/src/api", "/src/web"}
	if err := recordTargets(dirs); err != nil {
		t.Fatalf("recordTargets: %v", err)
	}
	got := readRegistry()
	if !reflect.DeepEqual(got, dirs) {
		t.Errorf("readRegistry = %q, want %q", got, dirs)
	}

	raw, err := os.ReadFile(registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if want := "/src/api\n/src/web\n"; string(raw) != want {
		t.Errorf("registry file = %q, want one path per line %q", string(raw), want)
	}

	// A relative input is absolutized on write.
	if err := recordTargets([]string{"some/where"}); err != nil {
		t.Fatalf("recordTargets relative: %v", err)
	}
	abs, err := filepath.Abs("some/where")
	if err != nil {
		t.Fatal(err)
	}
	if got := readRegistry(); !reflect.DeepEqual(got, []string{abs}) {
		t.Errorf("readRegistry after relative write = %q, want [%q]", got, abs)
	}
}

// Task 2.1 — a missing or empty registry reads as no targets.
func TestRegistryMissingOrEmpty(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := readRegistry(); got != nil {
		t.Errorf("missing registry: readRegistry = %q, want nil", got)
	}

	path := registryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"", "\n", "  \n\n\t\n"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := readRegistry(); got != nil {
			t.Errorf("registry %q: readRegistry = %q, want nil", content, got)
		}
	}
}

// Task 2.4 — a deleted path beside a valid one is skipped with a
// warning and the valid target still serves; a registry of only stale
// lines reports no usable target without ever reaching the serve seam.
func TestRegistryStaleLinesSkipped(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	valid := t.TempDir()
	gone := filepath.Join(t.TempDir(), "deleted-checkout")
	writeRegistry(t, gone+"\n"+valid+"\n")

	swapCapture(t, func(c call) (string, error) {
		if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
			return "https://github.com/acme/api.git", nil
		}
		return "", nil // rev-parse: a live checkout
	})
	addrs := swapServe(t, nil)

	code, stdout, stderr := runCapture(t, func() int {
		ok, code := StartFromRegistry()
		if !ok {
			t.Error("ok = false, want true with one valid line")
		}
		return code
	})
	if code != 0 {
		t.Errorf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if want := "http://127.0.0.1:7417\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if want := "allentv-foundry: skipping stale target: " + gone + "\n"; stderr != want {
		t.Errorf("stderr = %q, want the stale-line warning %q", stderr, want)
	}
	if len(*addrs) != 1 || (*addrs)[0] != "127.0.0.1:7417" {
		t.Errorf("bound addrs = %v, want one default bind", *addrs)
	}

	// Only stale lines: fail fast — no serve attempt, no URL.
	writeRegistry(t, gone+"\n"+gone+"-2\n")
	_, _, stderr = runCapture(t, func() int {
		ok, code := StartFromRegistry()
		if ok {
			t.Error("ok = true, want false when every line is stale")
		}
		return code
	})
	if len(*addrs) != 1 {
		t.Errorf("bound addrs = %v, want no second bind", *addrs)
	}
	if !strings.Contains(stderr, "skipping stale target: "+gone) {
		t.Errorf("stderr = %q, want the stale-line warning", stderr)
	}
}

// writeRegistry writes raw lines to the registry for test fixtures.
func writeRegistry(t *testing.T, content string) {
	t.Helper()
	path := registryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

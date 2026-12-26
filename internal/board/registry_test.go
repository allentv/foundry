package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/registry"
)

// The registry read/write round-trip tests moved to internal/registry.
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
	path := registry.Path()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

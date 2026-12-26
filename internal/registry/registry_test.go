package registry

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/execx"
)

// swapCapture installs a recording fake over the execx capture seam and
// restores it when the test finishes (the seam both command packages'
// tests swap).
func swapCapture(t *testing.T, on func(dir string, args []string) (string, error)) *[][]string {
	t.Helper()
	calls := &[][]string{}
	old := execx.Capture
	execx.Capture = func(dir, name string, args ...string) (string, error) {
		*calls = append(*calls, append([]string{name}, args...))
		if on != nil {
			return on(dir, args)
		}
		return "", nil
	}
	t.Cleanup(func() { execx.Capture = old })
	return calls
}

// Task 1.1 — Record → Read round-trip: paths are stored absolutized,
// one per line.
func TestRegistryRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dirs := []string{"/src/api", "/src/web"}
	if err := Record(dirs); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if got := Read(); !reflect.DeepEqual(got, dirs) {
		t.Errorf("Read = %q, want %q", got, dirs)
	}

	raw, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	if want := "/src/api\n/src/web\n"; string(raw) != want {
		t.Errorf("registry file = %q, want one path per line %q", string(raw), want)
	}

	// A relative input is absolutized on write.
	if err := Record([]string{"some/where"}); err != nil {
		t.Fatalf("Record relative: %v", err)
	}
	abs, err := filepath.Abs("some/where")
	if err != nil {
		t.Fatal(err)
	}
	if got := Read(); !reflect.DeepEqual(got, []string{abs}) {
		t.Errorf("Read after relative write = %q, want [%q]", got, abs)
	}
}

// Task 1.1 — a missing or empty registry reads as no targets.
func TestRegistryMissingOrEmpty(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := Read(); got != nil {
		t.Errorf("missing registry: Read = %q, want nil", got)
	}

	if err := os.MkdirAll(filepath.Dir(Path()), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"", "\n", "  \n\n\t\n"} {
		if err := os.WriteFile(Path(), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Read(); got != nil {
			t.Errorf("registry %q: Read = %q, want nil", content, got)
		}
	}
}

// Task 1.2 — Add appends (absolutized, no duplicates) and Remove drops
// exactly the matching line; the write path leaves no temp files behind
// (atomic rename) and a refused mutation leaves the registry unchanged.
func TestRegistryAddRemove(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	other := t.TempDir()

	if err := Add("/src/api"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := Add("/src/api/"); err != nil { // same path, trailing slash
		if !errors.Is(err, ErrRecorded) {
			t.Errorf("Add duplicate = %v, want ErrRecorded", err)
		}
	}
	if got := Read(); !reflect.DeepEqual(got, []string{"/src/api"}) {
		t.Fatalf("Read after adds = %q, want one line", got)
	}

	if err := Add(other); err != nil {
		t.Fatalf("Add second: %v", err)
	}
	if err := Remove("/src/api"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if got := Read(); !reflect.DeepEqual(got, []string{other}) {
		t.Errorf("Read after remove = %q, want [%q]", got, other)
	}

	// Refused removal: unchanged registry, sentinel error.
	if err := Remove("/src/gone"); !errors.Is(err, ErrNotRecorded) {
		t.Errorf("Remove unknown = %v, want ErrNotRecorded", err)
	}
	if got := Read(); !reflect.DeepEqual(got, []string{other}) {
		t.Errorf("Read after refused remove = %q, want [%q]", got, other)
	}

	// Atomic write: no temp files left in the registry directory.
	entries, err := os.ReadDir(filepath.Dir(Path()))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "targets" {
			t.Errorf("stray file in registry dir: %s", e.Name())
		}
	}
}

// Task 1.1 — the target guards keep the pinned message texts.
func TestCheckoutDirGuards(t *testing.T) {
	swapCapture(t, nil) // rev-parse succeeds through the fake seam
	gone := filepath.Join(t.TempDir(), "deleted")
	if _, err := CheckoutDir(gone); err == nil || !strings.HasPrefix(err.Error(), "not a directory: ") {
		t.Errorf("CheckoutDir missing = %v, want not-a-directory message", err)
	}
	notGit := t.TempDir()
	swapCapture(t, func(dir string, args []string) (string, error) {
		return "", errors.New("exit 128")
	})
	if _, err := CheckoutDir(notGit); err == nil || !strings.HasPrefix(err.Error(), "not a git repository: ") {
		t.Errorf("CheckoutDir non-git = %v, want not-a-git-repository message", err)
	}
}

// Task 1.1 — remote-URL forms a checkout can carry.
func TestSlugFromRemoteURL(t *testing.T) {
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
		got, err := SlugFromRemoteURL(tc.raw)
		if err != nil {
			t.Errorf("SlugFromRemoteURL(%q) error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("SlugFromRemoteURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	for _, raw := range []string{"", "origin", "acme", "https://github.com"} {
		if got, err := SlugFromRemoteURL(raw); err == nil {
			t.Errorf("SlugFromRemoteURL(%q) = %q, want error", raw, got)
		}
	}
}

// Task 1.1 — Slug derives through the capture seam; a bare "origin"
// echo (no remote configured) and a capture failure both refuse.
func TestSlug(t *testing.T) {
	swapCapture(t, func(dir string, args []string) (string, error) {
		return "git@github.com:acme/api.git", nil
	})
	if got, err := Slug("/src/api"); err != nil || got != "acme/api" {
		t.Errorf("Slug = %q, %v, want acme/api", got, err)
	}

	swapCapture(t, func(dir string, args []string) (string, error) { return "origin", nil })
	if _, err := Slug("/src/api"); err == nil || !strings.Contains(err.Error(), "no origin remote") {
		t.Errorf("Slug without remote = %v, want no-origin-remote refusal", err)
	}

	swapCapture(t, func(dir string, args []string) (string, error) { return "", errors.New("boom") })
	if _, err := Slug("/src/api"); err == nil || !strings.Contains(err.Error(), "cannot read origin remote") {
		t.Errorf("Slug capture failure = %v, want cannot-read-origin-remote refusal", err)
	}
}

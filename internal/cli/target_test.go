package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/registry"
)

// fakeOrigin answers ls-remote --get-url with an acme/api URL — the
// slug-derivation half of the seam; rev-parse (the git-check half)
// passes through the recorder's default success.
func fakeOrigin(r *recorder) {
	r.capFn = func(c call) (string, error) {
		if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
			return "git@github.com:acme/api.git", nil
		}
		return "", nil
	}
}

// Task 2.1 — add records the absolutized path, prints the derived slug,
// and leaves the target tree untouched.
func TestTargetAddRecordsAndPrintsSlug(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r := swapSeams(t)
	fakeOrigin(r)
	repo := targetRepo(t)
	before := dirEntries(t, repo)

	code, out := captureStdout(t, func() int {
		return cmdTarget([]string{"add", repo})
	})
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if want := "acme/api\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := registry.Read(); len(got) != 1 || got[0] != abs {
		t.Errorf("registry = %q, want [%q]", got, abs)
	}
	if after := dirEntries(t, repo); len(after) != len(before) {
		t.Errorf("target tree changed: %v -> %v", before, after)
	}
}

// Task 2.1 — a non-git path refuses in the guard style with the
// registry untouched.
func TestTargetAddRefusesNonGitPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) {
		return "", errors.New("exit 128")
	}
	dir := targetRepo(t)
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}

	_, errOut := captureStderr(t, func() int {
		return cmdTarget([]string{"add", dir})
	})
	if want := "allentv-foundry: not a git repository: " + abs + "\n"; errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if got := registry.Read(); got != nil {
		t.Errorf("registry = %q, want empty", got)
	}
}

// Task 2.1 — an already-recorded path refuses, registry unchanged.
func TestTargetAddRefusesDuplicate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r := swapSeams(t)
	fakeOrigin(r)
	repo := targetRepo(t)
	if err := registry.Record([]string{repo}); err != nil {
		t.Fatal(err)
	}

	_, errOut := captureStderr(t, func() int {
		return cmdTarget([]string{"add", repo})
	})
	abs, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	if want := "allentv-foundry: already recorded: " + abs + "\n"; errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if got := registry.Read(); len(got) != 1 || got[0] != abs {
		t.Errorf("registry = %q, want the seeded line unchanged", got)
	}
}

// Task 2.2 — remove by path drops exactly the matching line (trailing
// slash accepted), leaving the other intact.
func TestTargetRemoveDropsMatchingLine(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	if err := registry.Record([]string{a, b}); err != nil {
		t.Fatal(err)
	}

	code, out := captureStdout(t, func() int {
		return cmdTarget([]string{"remove", a + "/"})
	})
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if want := a + "\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if got := registry.Read(); len(got) != 1 || got[0] != b {
		t.Errorf("registry = %q, want [%q]", got, b)
	}
}

// Task 2.2 — remove by slug derives each recorded line's slug through
// the seam and drops only the match.
func TestTargetRemoveBySlug(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) {
		switch strings.Join(c.args, " ") {
		case "ls-remote --get-url origin":
			if c.dir == a {
				return "https://github.com/acme/api.git", nil
			}
			return "https://github.com/acme/web.git", nil
		}
		return "", nil // rev-parse: a live checkout
	}
	if err := registry.Record([]string{a, b}); err != nil {
		t.Fatal(err)
	}

	code, out := captureStdout(t, func() int {
		return cmdTarget([]string{"remove", "acme/api"})
	})
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if want := a + "\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if got := registry.Read(); len(got) != 1 || got[0] != b {
		t.Errorf("registry = %q, want [%q]", got, b)
	}
}

// Task 2.2 — an unrecorded target refuses with the registry unchanged.
func TestTargetRemoveUnknownRefuses(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r := swapSeams(t)
	fakeOrigin(r)
	dir := t.TempDir()
	if err := registry.Record([]string{dir}); err != nil {
		t.Fatal(err)
	}

	_, errOut := captureStderr(t, func() int {
		return cmdTarget([]string{"remove", "acme/other"})
	})
	if want := "allentv-foundry: not recorded: acme/other\n"; errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if got := registry.Read(); len(got) != 1 || got[0] != dir {
		t.Errorf("registry = %q, want the seeded line unchanged", got)
	}
}

// Argument guards: missing pieces and unknown subcommands fail fast.
func TestTargetUsageGuards(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "usage: allentv-foundry target add <path> | target remove <target>"},
		{[]string{"add"}, "usage: allentv-foundry target add <path>"},
		{[]string{"remove"}, "usage: allentv-foundry target remove <target>"},
		{[]string{"frobnicate"}, "unknown target command: frobnicate"},
	} {
		_, errOut := captureStderr(t, func() int { return cmdTarget(tc.args) })
		if !strings.Contains(errOut, tc.want) {
			t.Errorf("cmdTarget(%q) stderr = %q, want it to contain %q",
				tc.args, errOut, tc.want)
		}
	}
}

package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// dirEntries lists a directory's entry names — used to prove the target
// tree is untouched by issue.
func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestIssueCreatesFromBundledTemplate(t *testing.T) {
	root := fixtureRoot(t)
	t.Setenv("PATH", toolDir(t, "dagu", "gh"))
	r := swapSeams(t)
	repo := targetRepo(t)
	before := dirEntries(t, repo)

	code := cmdIssue([]string{repo, "Add health endpoint"})
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.execs) != 1 {
		t.Fatalf("exec calls = %d, want exactly 1 (the gh issue create)", len(r.execs))
	}
	got := r.execs[0]
	want := []string{"issue", "create", "--title", "Add health endpoint",
		"--body-file", filepath.Join(root, "templates", "issue-task.md")}
	if got.dir != abs || got.name != "gh" || !equalArgs(got.args, want) {
		t.Errorf("invocation = %+v, want gh in %s with %q", got, abs, want)
	}
	// The target tree is untouched: the body file is foundry's template,
	// never a file inside the checkout.
	if after := dirEntries(t, repo); !reflect.DeepEqual(after, before) {
		t.Errorf("target tree changed: %v → %v", before, after)
	}
}

// Spec: "Composed body override" — --body-file FILE replaces the
// bundled template, the caller's file is passed through verbatim, and
// the target tree is untouched here too.
func TestIssueBodyFileOverride(t *testing.T) {
	fixtureRoot(t)
	t.Setenv("PATH", toolDir(t, "dagu", "gh"))
	r := swapSeams(t)
	repo := targetRepo(t)
	before := dirEntries(t, repo)

	bodyFile := filepath.Join(t.TempDir(), "ui-body.md")
	writeFile(t, bodyFile, "## Scope\n\nfrom the UI form\n")

	code := cmdIssue([]string{repo, "Add health endpoint", "--body-file", bodyFile})
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if len(r.execs) != 1 {
		t.Fatalf("exec calls = %d, want exactly 1 (the gh issue create)", len(r.execs))
	}
	got := r.execs[0]
	want := []string{"issue", "create", "--title", "Add health endpoint",
		"--body-file", bodyFile}
	if got.name != "gh" || !equalArgs(got.args, want) {
		t.Errorf("invocation = %+v, want the caller body file %q", got, want)
	}
	if after := dirEntries(t, repo); !reflect.DeepEqual(after, before) {
		t.Errorf("target tree changed: %v → %v", before, after)
	}
}

// Guards for the new option: a missing value and a body file that does
// not exist fail fast in the allentv-foundry: style.
func TestIssueBodyFileGuards(t *testing.T) {
	t.Run("missing value", func(t *testing.T) {
		fixtureRoot(t)
		code, errOut := captureStderr(t, func() int {
			return cmdIssue([]string{"/src/api", "Title", "--body-file"})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if errOut != "allentv-foundry: --body-file needs a path\n" {
			t.Errorf("stderr = %q", errOut)
		}
	})

	t.Run("not a file", func(t *testing.T) {
		fixtureRoot(t)
		missing := filepath.Join(t.TempDir(), "nope.md")
		code, errOut := captureStderr(t, func() int {
			return cmdIssue([]string{"/src/api", "Title", "--body-file", missing})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if errOut != "allentv-foundry: body file not found: "+missing+"\n" {
			t.Errorf("stderr = %q", errOut)
		}
	})
}

func TestIssueAcceptsAndIgnoresSharedFlags(t *testing.T) {
	fixtureRoot(t)
	t.Setenv("PATH", toolDir(t, "dagu", "gh"))
	r := swapSeams(t)
	repo := targetRepo(t)

	// --dry/--gates/--stop-if are accepted for issue and have no effect on
	// the gh invocation (the wrapper parses them in its shared loop too).
	if code := cmdIssue([]string{repo, "Title", "--dry", "--gates", "/g/x.conf"}); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if len(r.execs) != 1 || r.execs[0].name != "gh" {
		t.Fatalf("exec calls = %+v, want a single gh call", r.execs)
	}
}

func TestIssueArgumentGuards(t *testing.T) {
	t.Run("missing title", func(t *testing.T) {
		fixtureRoot(t)
		code, errOut := captureStderr(t, func() int { return cmdIssue([]string{"/src/api"}) })
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if errOut != "allentv-foundry: usage: allentv-foundry issue <repo> <title>\n" {
			t.Errorf("stderr = %q", errOut)
		}
	})

	t.Run("not a directory", func(t *testing.T) {
		fixtureRoot(t)
		missing := filepath.Join(t.TempDir(), "nope")
		code, errOut := captureStderr(t, func() int {
			return cmdIssue([]string{missing, "Title"})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if errOut != "allentv-foundry: not a directory: "+missing+"\n" {
			t.Errorf("stderr = %q", errOut)
		}
	})

	t.Run("gh missing", func(t *testing.T) {
		fixtureRoot(t)
		swapSeams(t) // git check passes through the fake seam
		t.Setenv("PATH", toolDir(t, "dagu"))
		repo := targetRepo(t)

		code, errOut := captureStderr(t, func() int {
			return cmdIssue([]string{repo, "Title"})
		})
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if errOut != "allentv-foundry: gh not on PATH — install the GitHub CLI and run gh auth login\n" {
			t.Errorf("stderr = %q", errOut)
		}
	})
}

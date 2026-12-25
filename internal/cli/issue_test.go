package cli

import (
	"path/filepath"
	"testing"
)

func TestIssueCreatesFromBundledTemplate(t *testing.T) {
	root := fixtureRoot(t)
	t.Setenv("PATH", toolDir(t, "dagu", "gh"))
	r := swapSeams(t)
	repo := targetRepo(t)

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

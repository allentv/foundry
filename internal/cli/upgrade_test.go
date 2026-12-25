package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestVersionUsesFOUNDRY_ROOTAndDescribe(t *testing.T) {
	root := fixtureRoot(t)
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) { return "v0.2.0-7-gabc123", nil }

	code, out := captureStdout(t, func() int { return cmdVersion(nil) })
	if code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
	if out != "foundry v0.2.0-7-gabc123\n" {
		t.Errorf("stdout = %q", out)
	}
	// FOUNDRY_ROOT override flows into the git invocation's directory.
	if len(r.caps) != 1 {
		t.Fatalf("capture calls = %d, want 1", len(r.caps))
	}
	got := r.caps[0]
	if got.dir != root || got.name != "git" || !equalArgs(got.args, []string{"describe", "--tags", "--always"}) {
		t.Errorf("capture = %+v, want git describe in %s", got, root)
	}
}

func TestVersionFallsBackToDev(t *testing.T) {
	fixtureRoot(t)
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) { return "", errors.New("no tags") }

	code, out := captureStdout(t, func() int { return cmdVersion(nil) })
	if code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
	if out != "foundry dev\n" {
		t.Errorf("stdout = %q, want %q", out, "foundry dev\n")
	}
}

func TestUpgradeFastForwardsCheckout(t *testing.T) {
	root := fixtureRoot(t)
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) {
		for _, a := range c.args {
			if a == "describe" {
				return "v0.2.0", nil
			}
		}
		return "", nil // rev-parse --git-dir succeeds
	}

	code, out := captureStdout(t, func() int { return cmdUpgrade(nil) })
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if out != "foundry: updated to v0.2.0\n" {
		t.Errorf("stdout = %q", out)
	}
	// Exactly one child process: git pull --ff-only in the checkout.
	if len(r.execs) != 1 {
		t.Fatalf("exec calls = %d, want 1: %+v", len(r.execs), r.execs)
	}
	pull := r.execs[0]
	if pull.dir != root || pull.name != "git" || !equalArgs(pull.args, []string{"pull", "--ff-only"}) {
		t.Errorf("pull = %+v, want git pull --ff-only in %s", pull, root)
	}
	// git checks run through the capture seam in the checkout too.
	if len(r.caps) != 2 || r.caps[0].dir != root || r.caps[1].dir != root {
		t.Errorf("capture calls = %+v, want rev-parse + describe in %s", r.caps, root)
	}
}

func TestUpgradeRejectsNonCheckoutRoot(t *testing.T) {
	fixtureRoot(t)
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) { return "", errors.New("not a git repository") }

	code, errOut := captureStderr(t, func() int { return cmdUpgrade(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if !strings.HasSuffix(errOut, " is not a git checkout\n") {
		t.Errorf("stderr = %q, want ... is not a git checkout", errOut)
	}
	if len(r.execs) != 0 {
		t.Errorf("git pull must not run, got %+v", r.execs)
	}
}

func TestUpgradePullFailure(t *testing.T) {
	fixtureRoot(t)
	r := swapSeams(t)
	r.execCode = 1

	code, errOut := captureStderr(t, func() int { return cmdUpgrade(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "allentv-foundry: update failed — if pinned to a tag, re-run install.sh with FOUNDRY_REF=main\n"
	if errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
}

func TestUpgradeRejectsArguments(t *testing.T) {
	fixtureRoot(t)
	code, errOut := captureStderr(t, func() int { return cmdUpgrade([]string{"extra"}) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if errOut != "allentv-foundry: upgrade takes no arguments\n" {
		t.Errorf("stderr = %q", errOut)
	}
}

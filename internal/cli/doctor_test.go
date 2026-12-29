package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// doctorFiles is the required-file inventory written literally (never
// derived from requiredFiles, so the test and the code can't agree on a
// mistake): shell artifacts dropped, bin/foundry required.
var doctorFiles = []string{
	"policy/CHARTER.md",
	"policy/TRUST.md",
	"gates.conf",
	"extension/index.ts",
	"dagu/triage.yaml",
	"dagu/implement.yaml",
	"dagu/review.yaml",
	"dagu/report.yaml",
	"dagu/watch.yaml",
	"dagu/rubrics/triage.md",
	"dagu/rubrics/verify.md",
	"dagu/rubrics/review.md",
	"dagu/rubrics/evaluate.md",
	"dagu/prompts/implement.md",
	"webui/dist/index.html",
	"bin/foundry",
}

// doctorFixture builds a complete checkout fixture and points the doctor
// at it; tools and gh auth are left to the caller.
func doctorFixture(t *testing.T) (root, cfg string) {
	t.Helper()
	root = t.TempDir()
	for _, f := range doctorFiles {
		content := ""
		if f == "policy/CHARTER.md" {
			content = "# Foundry Charter\n\n## Protected paths\n"
		}
		if f == "policy/TRUST.md" {
			content = "# Trust Register\n\n## Assumptions\n"
		}
		writeFile(t, filepath.Join(root, f), content)
	}
	t.Setenv("FOUNDRY_ROOT", root)
	cfg = t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("FOUNDRY_CHARTER", "")
	return root, cfg
}

func TestDoctorAllPass(t *testing.T) {
	root, cfg := doctorFixture(t)
	tools := toolDir(t, "omp", "dagu", "gh")
	t.Setenv("PATH", tools)
	r := swapSeams(t) // gh auth status succeeds

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", code, out)
	}

	for _, want := range []string{
		"ok   : omp on PATH (" + filepath.Join(tools, "omp") + ")\n",
		"ok   : dagu on PATH (" + filepath.Join(tools, "dagu") + ")\n",
		"ok   : gh on PATH\n",
		"ok   : gh authenticated\n",
		"ok   : charter has '## Protected paths'\n",
		"ok   : register has '## Assumptions'\n",
		"note : FOUNDRY_CHARTER unset (charter gate inert outside workflows)\n",
		"doctor: all checks passed\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	for _, f := range doctorFiles {
		if !strings.Contains(out, "ok   : exists: "+f+"\n") {
			t.Errorf("output missing exists line for %s:\n%s", f, out)
		}
	}
	// Shell artifacts must not be part of the required-file list.
	for _, relic := range []string{"policy/gates.sh", "scripts/claim.sh", "scripts/report.sh"} {
		if strings.Contains(out, relic) {
			t.Errorf("output must not require shell artifact %s:\n%s", relic, out)
		}
	}

	// The wrapper's tail: checkout/config/state lines, in order, at the end.
	wantTail := "checkout: " + root + "\n" +
		"config  : " + cfg + "/foundry/gates.conf (per-target: <repo-basename>.conf)\n" +
		"state   : <repo>-foundry/ next to each target checkout\n"
	if !strings.HasSuffix(out, wantTail) {
		t.Errorf("output must end with:\n%s\ngot:\n%s", wantTail, out)
	}

	// gh auth runs through the seam, in the checkout, before any checks fail.
	if len(r.caps) != 1 || r.caps[0].dir != root ||
		!equalArgs(r.caps[0].args, []string{"auth", "status"}) || r.caps[0].name != "gh" {
		t.Errorf("gh auth capture = %+v, want gh auth status in %s", r.caps, root)
	}

	// The scratch dir doctor creates for agent GH sessions.
	if st, err := os.Stat(filepath.Join(root, ".gh-empty")); err != nil || !st.IsDir() {
		t.Errorf(".gh-empty scratch dir not created: %v", err)
	}
}

func TestDoctorMissingTools(t *testing.T) {
	tests := []struct {
		name    string
		missing string
		present []string
		want    string
	}{
		{
			name:    "omp",
			missing: "omp",
			present: []string{"dagu", "gh"},
			want:    "FAIL : omp on PATH\n       fix: curl -fsSL https://omp.sh/install | sh\n",
		},
		{
			name:    "dagu",
			missing: "dagu",
			present: []string{"omp", "gh"},
			want: "FAIL : dagu on PATH\n       fix: re-run foundry's install.sh, or install the release " +
				"binary: https://docs.dagu.sh/getting-started/installation (NOT npm — it ships an incompatible v1)\n",
		},
		{
			name:    "gh",
			missing: "gh",
			present: []string{"omp", "dagu"},
			want:    "FAIL : gh on PATH\n       fix: install https://cli.github.com/ then run: gh auth login\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doctorFixture(t)
			t.Setenv("PATH", toolDir(t, tc.present...))
			swapSeams(t)

			code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
			if code != 1 {
				t.Errorf("exit = %d, want 1", code)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("output missing %q:\n%s", tc.want, out)
			}
			if !strings.Contains(out, "doctor: problems found\n") {
				t.Errorf("missing problems-found footer:\n%s", out)
			}
		})
	}
}

func TestDoctorGhNotAuthenticated(t *testing.T) {
	doctorFixture(t)
	t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) { return "", os.ErrPermission }

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FAIL : gh authenticated\n       fix: gh auth login\n"
	if !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestDoctorMissingCharterSection(t *testing.T) {
	root, _ := doctorFixture(t)
	// Rewrite the charter without the machine-read heading.
	writeFile(t, filepath.Join(root, "policy/CHARTER.md"), "# Foundry Charter\n\nno heading here\n")
	t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
	swapSeams(t)

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FAIL : charter has '## Protected paths'\n" +
		"       fix: restore the section — the gate fail-closes without it\n"
	if !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestDoctorMissingTrustRegisterHasRestoreFix(t *testing.T) {
	root, _ := doctorFixture(t)
	if err := os.Remove(filepath.Join(root, "policy/TRUST.md")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
	swapSeams(t)

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FAIL : exists: policy/TRUST.md\n" +
		"       fix: restore from git: git checkout -- policy/TRUST.md\n"
	if !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestDoctorMissingTrustRegisterHeading(t *testing.T) {
	root, _ := doctorFixture(t)
	// Rewrite the register without the Assumptions heading.
	writeFile(t, filepath.Join(root, "policy/TRUST.md"), "# Trust Register\n\nno heading here\n")
	t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
	swapSeams(t)

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FAIL : register has '## Assumptions'\n" +
		"       fix: restore from git: git checkout -- policy/TRUST.md\n"
	if !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestDoctorMissingBinaryHasBuildFix(t *testing.T) {
	root, _ := doctorFixture(t)
	if err := os.Remove(filepath.Join(root, "bin/foundry")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
	swapSeams(t)

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FAIL : exists: bin/foundry\n       fix: " + doctorFixBin + "\n"
	if !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestDoctorMissingRequiredFileHasRestoreFix(t *testing.T) {
	root, _ := doctorFixture(t)
	if err := os.Remove(filepath.Join(root, "dagu/triage.yaml")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
	swapSeams(t)

	code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FAIL : exists: dagu/triage.yaml\n       fix: restore from git: git checkout -- dagu/triage.yaml\n"
	if !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestDoctorCharterEnv(t *testing.T) {
	t.Run("readable", func(t *testing.T) {
		root, _ := doctorFixture(t)
		charter := filepath.Join(root, "policy/CHARTER.md")
		t.Setenv("FOUNDRY_CHARTER", charter)
		t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
		swapSeams(t)

		code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
		if code != 0 {
			t.Errorf("exit = %d, want 0", code)
		}
		if !strings.Contains(out, "ok   : FOUNDRY_CHARTER readable\n") {
			t.Errorf("missing readable line:\n%s", out)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		root, _ := doctorFixture(t)
		missing := filepath.Join(root, "policy/NOPE.md")
		t.Setenv("FOUNDRY_CHARTER", missing)
		t.Setenv("PATH", toolDir(t, "omp", "dagu", "gh"))
		swapSeams(t)

		code, out := captureStdout(t, func() int { return cmdDoctor(nil) })
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		want := "FAIL : FOUNDRY_CHARTER=" + missing + "\n" +
			"       fix: unset FOUNDRY_CHARTER or point it at policy/CHARTER.md\n"
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	})
}

func TestDoctorRejectsArguments(t *testing.T) {
	fixtureRoot(t)
	code, errOut := captureStderr(t, func() int { return cmdDoctor([]string{"extra"}) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if errOut != "allentv-foundry: doctor takes no arguments\n" {
		t.Errorf("stderr = %q", errOut)
	}
}

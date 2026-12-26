package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/execx"
)

// --- test helpers ---------------------------------------------------------

// call records one forwarded execx invocation.
type call struct {
	dir  string
	name string
	args []string
}

// recorder is the swapped execx seam: it records every ExecInherit/Capture
// invocation. Capture results come from capFn (nil = success), the
// ExecInherit exit code from execCode.
type recorder struct {
	execCode int
	capFn    func(c call) (string, error)
	execs    []call
	caps     []call
}

// swapSeams installs the recorder over both execx seams and restores them.
func swapSeams(t *testing.T) *recorder {
	t.Helper()
	r := &recorder{}
	oldExec, oldCap := execx.ExecInherit, execx.Capture
	execx.ExecInherit = func(dir, name string, args ...string) int {
		r.execs = append(r.execs, call{dir, name, append([]string(nil), args...)})
		return r.execCode
	}
	execx.Capture = func(dir, name string, args ...string) (string, error) {
		c := call{dir, name, append([]string(nil), args...)}
		r.caps = append(r.caps, c)
		if r.capFn != nil {
			return r.capFn(c)
		}
		return "", nil
	}
	t.Cleanup(func() { execx.ExecInherit, execx.Capture = oldExec, oldCap })
	return r
}

// fixtureRoot points FOUNDRY_ROOT at a fresh temp dir for the test and
// replaces PATH with an empty directory so ambient tools never leak in;
// tests that need tools set PATH again on top.
func fixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("FOUNDRY_ROOT", root)
	t.Setenv("PATH", toolDir(t))
	return root
}

// toolDir builds a PATH directory holding executable stubs for tools.
func toolDir(t *testing.T, tools ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range tools {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// targetRepo creates the target directory the commands will validate.
func targetRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "api")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// captureStdout runs fn with os.Stdout redirected and returns its code and
// everything printed.
func captureStdout(t *testing.T, fn func() int) (int, string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	code := fn()
	os.Stdout = old
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

// captureStderr is captureStdout for os.Stderr.
func captureStderr(t *testing.T, fn func() int) (int, string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	code := fn()
	os.Stderr = old
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

func equalArgs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// --- registration ---------------------------------------------------------

func TestCommandInventory(t *testing.T) {
	for _, name := range []string{"issue", "triage", "implement", "review", "report", "upgrade", "version", "doctor", "target"} {
		if Commands[name] == nil {
			t.Errorf("command %q not registered", name)
		}
	}
	for _, name := range []string{"help", "-h", "--help"} {
		if _, ok := Commands[name]; ok {
			t.Errorf("%q must not be registered — help routing lives in main", name)
		}
	}
}

// --- PATH bootstrap (wrapper logic) ---------------------------------------

func TestBootstrapPATH(t *testing.T) {
	oldArgs0 := os.Args[0]
	defer func() { os.Args[0] = oldArgs0 }()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	exeDir := filepath.Dir(exe)

	// Invoked with a path: both the invoked dir and the exe dir join PATH,
	// exe dir in front (it is prepended last).
	os.Args[0] = "/opt/foundry/bin/allentv-foundry"
	t.Setenv("PATH", "/usr/bin")
	bootstrapPATH()
	if got, want := os.Getenv("PATH"), exeDir+":/opt/foundry/bin:/usr/bin"; got != want {
		t.Errorf("PATH = %q, want %q", got, want)
	}

	// Bare name found through PATH: only the exe dir joins.
	os.Args[0] = "allentv-foundry"
	t.Setenv("PATH", "/usr/bin")
	bootstrapPATH()
	if got, want := os.Getenv("PATH"), exeDir+":/usr/bin"; got != want {
		t.Errorf("PATH = %q, want %q", got, want)
	}

	// A dir already on PATH is not prepended again.
	os.Args[0] = "/opt/foundry/bin/allentv-foundry"
	t.Setenv("PATH", exeDir+":/usr/bin")
	bootstrapPATH()
	if got, want := os.Getenv("PATH"), "/opt/foundry/bin:"+exeDir+":/usr/bin"; got != want {
		t.Errorf("PATH = %q, want %q", got, want)
	}
}

// --- option loop ----------------------------------------------------------

func TestParseOptionsSuccess(t *testing.T) {
	o, code, done := parseOptions([]string{"--dry", "--gates", "/g/f.conf", "--stop-if", "5", "--base", "trunk"})
	if done {
		t.Fatal("parseOptions reported done for valid flags")
	}
	if code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if !o.dry || o.gates != "/g/f.conf" || o.stopIf != "5" || o.base != "trunk" {
		t.Fatalf("parsed options = %+v", o)
	}
}

func TestParseOptionsErrors(t *testing.T) {
	tests := []struct {
		args   []string
		want   string // exact stderr line
		code   int
		stdout bool
	}{
		{[]string{"--gates"}, "allentv-foundry: --gates needs a path\n", 1, false},
		{[]string{"--stop-if"}, "allentv-foundry: --stop-if needs a number\n", 1, false},
		{[]string{"--base"}, "allentv-foundry: --base needs a branch name\n", 1, false},
		{[]string{"--bogus"}, "allentv-foundry: unknown option: --bogus\n", 1, false},
	}
	for _, tc := range tests {
		code, errOut := captureStderr(t, func() int {
			_, code, done := parseOptions(tc.args)
			if !done {
				t.Error("expected parseOptions to be done")
			}
			return code
		})
		if code != tc.code {
			t.Errorf("%v: exit = %d, want %d", tc.args, code, tc.code)
		}
		if errOut != tc.want {
			t.Errorf("%v: stderr = %q, want %q", tc.args, errOut, tc.want)
		}
	}

	// -h anywhere in the option loop prints usage and exits 0.
	code, out := captureStdout(t, func() int {
		_, code, done := parseOptions([]string{"--dry", "-h"})
		if !done || code != 0 {
			t.Errorf("(-h) done/code = %v/%d, want true/0", done, code)
		}
		return code
	})
	if code != 0 || !strings.Contains(out, "Usage:") {
		t.Errorf("(-h) exit = %d, usage printed = %v", code, strings.Contains(out, "Usage:"))
	}
}

// --- workflow invocation --------------------------------------------------

func TestWorkflowDaguArgv(t *testing.T) {
	tests := []struct {
		name     string
		run      func(args []string) int
		args     func(repo string) []string
		wantArgv func(root, absRepo string) []string
	}{
		{
			name: "triage",
			run:  cmdTriage,
			args: func(repo string) []string { return []string{repo + "/", "12"} },
			wantArgv: func(root, abs string) []string {
				return []string{"start", filepath.Join(root, "dagu", "triage.yaml"), "--",
					"foundry=" + root, "repo=" + abs, "issue=12"}
			},
		},
		{
			name: "implement dry",
			run:  cmdImplement,
			args: func(repo string) []string { return []string{repo, "7", "--dry", "--stop-if", "5"} },
			wantArgv: func(root, abs string) []string {
				return []string{"dry", filepath.Join(root, "dagu", "implement.yaml"), "--",
					"foundry=" + root, "repo=" + abs, "issue=7",
					"gates=" + filepath.Join(root, "gates.conf"), "stop_if=5"}
			},
		},
		{
			name: "review ignores stop-if",
			run:  cmdReview,
			args: func(repo string) []string { return []string{repo, "9", "--stop-if", "7"} },
			wantArgv: func(root, abs string) []string {
				return []string{"start", filepath.Join(root, "dagu", "review.yaml"), "--",
					"foundry=" + root, "repo=" + abs, "pr=9"}
			},
		},
		{
			name: "report",
			run:  cmdReport,
			args: func(repo string) []string { return []string{repo} },
			wantArgv: func(root, abs string) []string {
				return []string{"start", filepath.Join(root, "dagu", "report.yaml"), "--",
					"foundry=" + root, "repo=" + abs}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtureRoot(t)
			writeFile(t, filepath.Join(root, "gates.conf"), "")
			t.Setenv("PATH", toolDir(t, "dagu"))
			r := swapSeams(t)
			repo := targetRepo(t)

			if code := tc.run(tc.args(repo)); code != 0 {
				t.Fatalf("exit = %d, want 0", code)
			}
			if len(r.execs) != 1 {
				t.Fatalf("exec calls = %d, want 1", len(r.execs))
			}
			abs, err := filepath.Abs(repo)
			if err != nil {
				t.Fatal(err)
			}
			got := r.execs[0]
			if got.dir != "" || got.name != "dagu" {
				t.Errorf("invocation = dir %q name %q, want cwd + dagu", got.dir, got.name)
			}
			want := tc.wantArgv(root, abs)
			if !equalArgs(got.args, want) {
				t.Errorf("argv =\n%q\nwant\n%q", got.args, want)
			}
		})
	}
}

func TestImplementExportsFOUNDRY_BASE(t *testing.T) {
	root := fixtureRoot(t)
	writeFile(t, filepath.Join(root, "gates.conf"), "")
	t.Setenv("PATH", toolDir(t, "dagu"))
	t.Setenv("FOUNDRY_BASE", "")
	swapSeams(t)
	repo := targetRepo(t)

	if code := cmdImplement([]string{repo, "7", "--base", "trunk"}); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got := os.Getenv("FOUNDRY_BASE"); got != "trunk" {
		t.Errorf("FOUNDRY_BASE = %q, want trunk", got)
	}
}

// --- gates lookup ---------------------------------------------------------

func TestResolveGatesLookupOrder(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(t.TempDir(), "api")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	perRepo := filepath.Join(cfg, "foundry", "api.conf")
	shared := filepath.Join(cfg, "foundry", "gates.conf")
	bundled := filepath.Join(root, "gates.conf")
	explicit := filepath.Join(cfg, "foundry", "custom.conf")

	// Nothing exists → bundled default.
	if got := resolveGates(root, repo, ""); got != bundled {
		t.Errorf("empty config: got %q, want bundled %q", got, bundled)
	}

	// Shared user conf beats the bundled default.
	writeFile(t, shared, "")
	if got := resolveGates(root, repo, ""); got != shared {
		t.Errorf("shared: got %q, want %q", got, shared)
	}

	// Per-repo conf (named after the repo directory basename) beats shared.
	writeFile(t, perRepo, "")
	if got := resolveGates(root, repo, ""); got != perRepo {
		t.Errorf("per-repo: got %q, want %q", got, perRepo)
	}

	// Explicit --gates beats everything.
	writeFile(t, explicit, "")
	if got := resolveGates(root, repo, explicit); got != explicit {
		t.Errorf("explicit: got %q, want %q", got, explicit)
	}
}

func TestResolveGatesHomeFallback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()
	repo := targetRepo(t)
	shared := filepath.Join(home, ".config", "foundry", "gates.conf")
	writeFile(t, shared, "")
	if got := resolveGates(root, repo, ""); got != shared {
		t.Errorf("got %q, want HOME-based %q", got, shared)
	}
}

func TestImplementPassesResolvedGates(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	root := fixtureRoot(t)
	writeFile(t, filepath.Join(root, "gates.conf"), "")
	perRepo := filepath.Join(cfg, "foundry", "api.conf")
	shared := filepath.Join(cfg, "foundry", "gates.conf")
	writeFile(t, perRepo, "")
	writeFile(t, shared, "")
	t.Setenv("PATH", toolDir(t, "dagu"))
	r := swapSeams(t)
	repo := targetRepo(t) // directory basename: api

	if code := cmdImplement([]string{repo, "7"}); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	argv := r.execs[0].args
	want := "gates=" + perRepo
	for _, a := range argv {
		if a == want {
			return
		}
	}
	t.Errorf("argv %q missing %q", argv, want)
}

func TestImplementMissingGatesConfFails(t *testing.T) {
	root := fixtureRoot(t) // no bundled gates.conf, empty config dir
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PATH", toolDir(t, "dagu"))
	r := swapSeams(t)
	repo := targetRepo(t)

	code, errOut := captureStderr(t, func() int { return cmdImplement([]string{repo, "7"}) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "allentv-foundry: gates conf not found: " + filepath.Join(root, "gates.conf") +
		" (create it outside the target repo)\n"
	if errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if len(r.execs) != 0 {
		t.Errorf("dagu must not run, got %v", r.execs)
	}

	// An explicit --gates that does not exist fails with its own path.
	code, errOut = captureStderr(t, func() int {
		return cmdImplement([]string{repo, "7", "--gates", "/nope/gates.conf"})
	})
	if code != 1 || !strings.Contains(errOut, "gates conf not found: /nope/gates.conf") {
		t.Errorf("explicit missing: exit = %d, stderr = %q", code, errOut)
	}
}

// --- argument guards ------------------------------------------------------

func TestWorkflowUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		run  func(args []string) int
		args []string
		want string
	}{
		{"triage no args", cmdTriage, nil, "allentv-foundry: usage: allentv-foundry triage <repo> <issue> [options]\n"},
		{"triage repo only", cmdTriage, []string{"/src/api"}, "allentv-foundry: usage: allentv-foundry triage <repo> <issue> [options]\n"},
		{"implement no args", cmdImplement, nil, "allentv-foundry: usage: allentv-foundry implement <repo> <issue> [options]\n"},
		{"review no args", cmdReview, nil, "allentv-foundry: usage: allentv-foundry review <repo> <pr> [options]\n"},
		{"review missing pr", cmdReview, []string{"/src/api"}, "allentv-foundry: usage: allentv-foundry review <repo> <pr> [options]\n"},
		{"report no args", cmdReport, nil, "allentv-foundry: usage: allentv-foundry report <repo> [options]\n"},
		{"report stray positional", cmdReport, []string{"/src/api", "extra"}, "allentv-foundry: unknown option: extra\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixtureRoot(t)
			code, errOut := captureStderr(t, func() int { return tc.run(tc.args) })
			if code != 1 {
				t.Errorf("exit = %d, want 1", code)
			}
			if errOut != tc.want {
				t.Errorf("stderr = %q, want %q", errOut, tc.want)
			}
		})
	}
}

func TestRepoGuardNotADirectory(t *testing.T) {
	fixtureRoot(t)
	missing := filepath.Join(t.TempDir(), "no-such-dir")
	code, errOut := captureStderr(t, func() int { return cmdReport([]string{missing}) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "allentv-foundry: not a directory: " + missing + "\n"
	if errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
}

func TestRepoGuardNotAGitRepository(t *testing.T) {
	fixtureRoot(t)
	r := swapSeams(t)
	r.capFn = func(c call) (string, error) {
		for _, a := range c.args {
			if a == "rev-parse" {
				return "", errors.New("not a git repository")
			}
		}
		return "", nil
	}
	t.Setenv("PATH", toolDir(t, "dagu"))
	repo := targetRepo(t)
	abs, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}

	code, errOut := captureStderr(t, func() int { return cmdReport([]string{repo}) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "allentv-foundry: not a git repository: " + abs + "\n"
	if errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if len(r.execs) != 0 {
		t.Errorf("dagu must not run, got %v", r.execs)
	}
}

func TestDaguMissingMessage(t *testing.T) {
	fixtureRoot(t)
	r := swapSeams(t)            // git check passes through the fake seam
	t.Setenv("PATH", toolDir(t)) // no tools at all
	repo := targetRepo(t)

	code, errOut := captureStderr(t, func() int { return cmdTriage([]string{repo, "12"}) })
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "allentv-foundry: " + daguMissingMsg + "\n"
	if errOut != want {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if !strings.Contains(errOut, "do NOT install from npm") {
		t.Errorf("missing the npm warning: %q", errOut)
	}
	if len(r.execs) != 0 {
		t.Errorf("dagu must not run, got %v", r.execs)
	}
}

// Command implementations shared plumbing: option parsing, target-repo
// guards, gates resolution, and the PATH bootstrap — all ported from the
// bin/allentv-foundry wrapper (the behavioral oracle), including its
// message texts and check ordering.
package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

// fail prints an allentv-foundry-prefixed message to stderr (the wrapper's
// die()) and returns exit code 1 instead of exiting, so handlers stay
// testable.
func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "allentv-foundry: "+format+"\n", a...)
	return 1
}

// daguMissingMsg and ghMissingMsg are the wrapper's tool-check messages,
// verbatim (including the npm warning).
const (
	daguMissingMsg = "dagu not on PATH — re-run install.sh, or see https://docs.dagu.sh/getting-started/installation (do NOT install from npm: it ships an incompatible v1)"
	ghMissingMsg   = "gh not on PATH — install the GitHub CLI and run gh auth login"
)

// bootstrapPATH ports the wrapper's PATH fix-up: prepend the directory the
// command was invoked from (only meaningful when os.Args[0] carries a path)
// and the resolved executable's bin dir, skipping any dir already on PATH,
// so dagu is reachable even when the invoking shell has not added the right
// bin dir yet.
func bootstrapPATH() {
	var dirs []string
	if strings.Contains(os.Args[0], "/") {
		if d, err := filepath.Abs(filepath.Dir(os.Args[0])); err == nil {
			dirs = append(dirs, d)
		}
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	p := os.Getenv("PATH")
	for _, d := range dirs {
		if d == "" || strings.Contains(":"+p+":", ":"+d+":") {
			continue
		}
		p = d + ":" + p
	}
	_ = os.Setenv("PATH", p)
}

// configDir is ${XDG_CONFIG_HOME:-$HOME/.config}.
func configDir() string {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return v
	}
	return os.Getenv("HOME") + "/.config"
}

// options mirrors the wrapper's shared flag loop state.
type options struct {
	dry    bool
	gates  string
	stopIf string
	base   string
}

// parseOptions runs the wrapper's option loop over the arguments that
// follow the positionals. done=false means parsing succeeded and the
// caller continues; otherwise code is the exit code to return (0 after
// printing usage for -h/--help, 1 for a printed error).
func parseOptions(args []string) (o options, code int, done bool) {
	for len(args) > 0 {
		switch args[0] {
		case "--dry":
			o.dry = true
		case "--gates":
			if len(args) < 2 {
				return o, fail("--gates needs a path"), true
			}
			o.gates = args[1]
			args = args[1:]
		case "--stop-if":
			if len(args) < 2 {
				return o, fail("--stop-if needs a number"), true
			}
			o.stopIf = args[1]
			args = args[1:]
		case "--base":
			if len(args) < 2 {
				return o, fail("--base needs a branch name"), true
			}
			o.base = args[1]
			args = args[1:]
		case "-h", "--help":
			Usage()
			return o, 0, true
		default:
			return o, fail("unknown option: %s", args[0]), true
		}
		args = args[1:]
	}
	return o, 0, false
}

// applyBase exports FOUNDRY_BASE when --base was given (the wrapper's
// `[ -n "$base" ] && export FOUNDRY_BASE="$base"`).
func (o options) applyBase() {
	if o.base != "" {
		_ = os.Setenv("FOUNDRY_BASE", o.base)
	}
}

// validateRepo applies the wrapper's target guards in order: strip one
// trailing slash, require a directory (message shows the raw stripped
// path), absolutize, then require a git checkout (message shows the
// absolutized path). On failure it prints the oracle message and returns
// ("", 1).
func validateRepo(repo string) (string, int) {
	repo = strings.TrimSuffix(repo, "/")
	st, err := os.Stat(repo)
	if err != nil || !st.IsDir() {
		return "", fail("not a directory: %s", repo)
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return "", fail("not a directory: %s", repo)
	}
	if _, err := execx.Capture(abs, "git", "rev-parse", "--git-dir"); err != nil {
		return "", fail("not a git repository: %s", abs)
	}
	return abs, 0
}

// resolveGates ports the wrapper's lookup order: explicit --gates wins,
// then the per-repo user conf named after the repo directory basename,
// then the shared user conf, then the checkout's bundled gates.conf. All
// default paths live in config-dir/foundry or the checkout — never inside
// the target repo.
func resolveGates(root, repo, explicit string) string {
	if explicit != "" {
		return explicit
	}
	cfg := filepath.Join(configDir(), "foundry")
	for _, cand := range []string{
		filepath.Join(cfg, filepath.Base(repo)+".conf"),
		filepath.Join(cfg, "gates.conf"),
	} {
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() {
			return cand
		}
	}
	return filepath.Join(root, "gates.conf")
}

func init() {
	register("triage", cmdTriage)
	register("implement", cmdImplement)
	register("review", cmdReview)
	register("report", cmdReport)
}

func cmdTriage(args []string) int {
	root := RootDir()
	bootstrapPATH()
	return runWorkflow(root, "triage", args)
}

func cmdImplement(args []string) int {
	root := RootDir()
	bootstrapPATH()
	return runWorkflow(root, "implement", args)
}

func cmdReview(args []string) int {
	root := RootDir()
	bootstrapPATH()
	return runWorkflow(root, "review", args)
}

func cmdReport(args []string) int {
	root := RootDir()
	bootstrapPATH()
	return runWorkflow(root, "report", args)
}

// runWorkflow ports the wrapper's shared path for triage, implement,
// review, and report: positional guards, option loop, target validation,
// dagu presence check, implement-only gates resolution, then the dagu
// invocation through execx.
func runWorkflow(root, cmd string, args []string) int {
	var usage string
	nPos := 2
	switch cmd {
	case "triage", "implement":
		usage = fmt.Sprintf("usage: allentv-foundry %s <repo> <issue> [options]", cmd)
	case "review":
		usage = "usage: allentv-foundry review <repo> <pr> [options]"
	case "report":
		usage = "usage: allentv-foundry report <repo> [options]"
		nPos = 1
	}
	if len(args) < nPos {
		return fail("%s", usage)
	}
	repo, num := args[0], ""
	if nPos == 2 {
		num = args[1]
	}
	opts, code, done := parseOptions(args[nPos:])
	if done {
		return code
	}
	opts.applyBase()

	repoAbs, code := validateRepo(repo)
	if code != 0 {
		return code
	}
	if _, err := exec.LookPath("dagu"); err != nil {
		return fail("%s", daguMissingMsg)
	}

	mode := "start"
	if opts.dry {
		mode = "dry"
	}
	params := []string{"foundry=" + root, "repo=" + repoAbs}
	switch cmd {
	case "triage", "implement":
		params = append(params, "issue="+num)
	case "review":
		params = append(params, "pr="+num)
	}
	if cmd == "implement" {
		gates := resolveGates(root, repoAbs, opts.gates)
		if st, err := os.Stat(gates); err != nil || !st.Mode().IsRegular() {
			return fail("gates conf not found: %s (create it outside the target repo)", gates)
		}
		params = append(params, "gates="+gates)
		if opts.stopIf != "" {
			params = append(params, "stop_if="+opts.stopIf)
		}
	}
	yaml := filepath.Join(root, "dagu", cmd+".yaml")
	argv := append([]string{mode, yaml, "--"}, params...)
	return execx.ExecInherit("", "dagu", argv...)
}

// Package cli implements the user-facing allentv-foundry commands.
//
// Command files in this package register themselves in init() via
// register(); they must stay disjoint from internal/dispatch.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
)

// Commands maps a subcommand name to its handler. Populated by init() in
// this package's files.
var Commands = map[string]func(args []string) int{}

func register(name string, fn func(args []string) int) {
	if _, dup := Commands[name]; dup {
		panic("duplicate cli command: " + name)
	}
	Commands[name] = fn
}

// Usage prints the top-level help (also used by the main dispatcher for
// no-args and unknown-command cases).
func Usage() {
	fmt.Print(`allentv-foundry — local-first software factory (dagu + omp)

Usage:
  allentv-foundry                              no args: serve the board UI from the recorded targets
  allentv-foundry doctor                       check prerequisites and foundry files
  allentv-foundry issue     <repo> <title>     file an issue from foundry's template
  allentv-foundry triage    <repo> <issue>     grade + label one issue
  allentv-foundry implement <repo> <issue>     claim -> build -> gates -> verify -> draft PR
  allentv-foundry review    <repo> <pr>        cold review of one pull request
  allentv-foundry report    <repo>             in-flight queue, review backlog, worktrees
  allentv-foundry target add    <path>          record a local checkout in the target registry
  allentv-foundry target remove <target>        drop a recorded checkout (owner/repo or path)
  allentv-foundry dashboard <repo>...          read-only task board at http://127.0.0.1:7417
  allentv-foundry upgrade                      update the foundry checkout
  allentv-foundry help | version

Options:
  --dry              simulate with ` + "`dagu dry`" + ` instead of running
  --body-file FILE   issue: use FILE as the issue body (default: bundled template)
  --gates FILE       gate checks conf for implement (default lookup, outside the
                     target repo: ~/.config/foundry/<repo-basename>.conf, then
                     ~/.config/foundry/gates.conf, then the bundled default)
  --stop-if N        implement: refuse to start while N PRs await review (default 3)
  --base NAME        base branch for claims (default main; sets FOUNDRY_BASE)

The target repository is never modified by setup: state lives in a sibling
<repo>-foundry/ directory; the factory only pushes branches and draft PRs.
`)
}

// RootDir resolves the foundry checkout: FOUNDRY_ROOT overrides, else the
// directory two levels above the resolved executable (<root>/bin/foundry),
// validated by the dagu/ marker. Symlinks are resolved first, so the
// installed link lands on the same root as the real binary.
func RootDir() string {
	if r := os.Getenv("FOUNDRY_ROOT"); r != "" {
		return r
	}
	exe, err := os.Executable()
	if err != nil {
		Die("cannot locate the foundry binary: %v", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	root := filepath.Dir(filepath.Dir(exe))
	if _, err := os.Stat(filepath.Join(root, "dagu")); err != nil {
		Die("%s does not look like a foundry checkout (no dagu/ dir) — set FOUNDRY_ROOT or reinstall", root)
	}
	return root
}

// Die prints a fatal message to stderr and exits 1.
func Die(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "allentv-foundry: "+format+"\n", a...)
	os.Exit(1)
}

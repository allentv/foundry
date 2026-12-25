package board

import (
	"fmt"
	"strings"
)

// checkReadOnly is the collector's fail-closed verb allowlist (spec:
// "Read-only guarantee"). It admits only read-only gh and git invocations —
// gh issue/pr/label list|view, gh api with a GET (or HEAD) method, and the
// read-only git verbs — and rejects everything else, including gh issue
// edit, gh pr create/merge, gh api graphql (always a POST), git push, git
// commit, and any unrecognized binary.
func checkReadOnly(name string, args []string) error {
	switch name {
	case "gh":
		return checkGhReadOnly(name, args)
	case "git":
		return checkGitReadOnly(name, args)
	default:
		return denyReadOnly(name, args)
	}
}

// denyReadOnly reports the rejected invocation.
func denyReadOnly(name string, args []string) error {
	return fmt.Errorf("board: not a read-only command: %s %s", name, strings.Join(args, " "))
}

// checkGhReadOnly allows gh issue/pr/label list|view and gh api with a GET.
func checkGhReadOnly(name string, args []string) error {
	toks := positional(args)
	if len(toks) == 0 {
		return denyReadOnly(name, args)
	}
	switch toks[0] {
	case "issue", "pr", "label":
		if len(toks) >= 2 && (toks[1] == "list" || toks[1] == "view") {
			return nil
		}
		return denyReadOnly(name, args)
	case "api":
		// gh api defaults to GET; gh api graphql is always a POST.
		if len(toks) >= 2 && toks[1] == "graphql" {
			return denyReadOnly(name, args)
		}
		for i, a := range args {
			switch a {
			case "-X", "--method":
				if i+1 >= len(args) {
					return denyReadOnly(name, args)
				}
				switch strings.ToUpper(args[i+1]) {
				case "GET", "HEAD":
				default:
					return denyReadOnly(name, args)
				}
			case "--input":
				// A request body makes gh default the method to POST.
				return denyReadOnly(name, args)
			}
		}
		return nil
	}
	return denyReadOnly(name, args)
}

// checkGitReadOnly allows the read-only git verbs: for-each-ref, rev-parse,
// show, ls-remote, branch --list, status --porcelain, and log -1.
func checkGitReadOnly(name string, args []string) error {
	switch gitSubcommand(args) {
	case "for-each-ref", "rev-parse", "show", "ls-remote":
		return nil
	case "branch":
		if hasArg(args, "--list") || hasArg(args, "-l") {
			return nil
		}
	case "status":
		if hasArg(args, "--porcelain") {
			return nil
		}
	case "log":
		if hasArg(args, "-1") {
			return nil
		}
	}
	return denyReadOnly(name, args)
}

// gitSubcommand returns git's subcommand, skipping global options and
// their values (-C, --git-dir, --work-tree).
func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-C" || a == "--git-dir" || a == "--work-tree":
			i++ // option takes a value
		case strings.HasPrefix(a, "-"):
			// flag; self-contained (--format=…) or consumed above
		default:
			return a
		}
	}
	return ""
}

// positional returns the non-flag argv tokens (flag values that do not
// start with "-" are included; callers only read the leading command and
// subcommand, which they place before any flag).
func positional(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

// hasArg reports whether argv contains an exact argument.
func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

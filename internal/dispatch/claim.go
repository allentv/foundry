package dispatch

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/allentv/foundry/internal/execx"
)

func init() { register("claim", runClaim) }

// runClaim turns an issued task into an isolated git worktree with a
// lease-pinned branch. All state lives in a sibling <repo>-foundry/
// directory; the target's working tree, .gitignore, and local git config
// are never written to (spec: work-claims).
func runClaim(_ []string) int {
	target := trimRepo(execx.RequireEnv("TARGET_REPO"))
	issue := execx.RequireEnv("ISSUE")
	baseRef := execx.EnvOr("FOUNDRY_BASE", "main")

	state := target + "-foundry"
	branch := "foundry/issue-" + issue
	wt := filepath.Join(state, "worktrees", "job-"+issue)

	if _, err := execx.Capture("", "git", "-C", target, "rev-parse", "--git-dir"); err != nil {
		fmt.Printf("FOUNDRY: %s is not a git repository\n", target)
		return 1
	}
	if err := os.MkdirAll(filepath.Join(state, "jobs"), 0o755); err != nil {
		return 1
	}

	// Existing claim: resume when the worktree is intact, refuse (for human
	// inspection) when the branch exists without its worktree.
	if _, err := execx.Capture("", "git", "-C", target, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		if !isDir(wt) {
			fmt.Printf("FOUNDRY: branch %s exists but %s is missing — inspect #%s before re-claiming.\n", branch, wt, issue)
			return 1
		}
		fmt.Printf("FOUNDRY: resumed claim %s (worktree %s)\n", branch, wt)
		return 0
	}

	if code := execx.ExecInherit("", "git", "-C", target, "fetch", "origin", baseRef); code != 0 {
		return 1
	}
	sha, err := execx.Capture("", "git", "-C", target, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return 1
	}
	if code := execx.ExecInherit("", "git", "-C", target, "worktree", "add",
		"-b", branch, wt, sha); code != 0 {
		return 1
	}
	if err := os.WriteFile(filepath.Join(state, "jobs", issue+".base"), []byte(sha+"\n"), 0o644); err != nil {
		return 1
	}
	fmt.Printf("FOUNDRY: claimed #%s at %s -> %s\n", issue, sha, wt)
	return 0
}

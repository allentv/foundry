package cli

import (
	"os/exec"
	"path/filepath"

	"github.com/allentv/foundry/internal/execx"
)

func init() {
	register("issue", cmdIssue)
}

// cmdIssue ports the wrapper's issue branch: file a GitHub issue in the
// target repository using foundry's bundled template. The target is only
// ever used as the gh working directory — nothing is written into it.
func cmdIssue(args []string) int {
	root := RootDir()
	bootstrapPATH()
	if len(args) < 2 {
		return fail("usage: allentv-foundry issue <repo> <title>")
	}
	repo, title := args[0], args[1]
	opts, code, done := parseOptions(args[2:])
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
	if _, err := exec.LookPath("gh"); err != nil {
		return fail("%s", ghMissingMsg)
	}
	body := filepath.Join(root, "templates", "issue-task.md")
	return execx.ExecInherit(repoAbs, "gh", "issue", "create",
		"--title", title, "--body-file", body)
}

package cli

import (
	"os"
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
	rest, bodyFile, code, done := extractBodyFile(args[2:])
	if done {
		return code
	}
	opts, code, done := parseOptions(rest)
	if done {
		return code
	}
	opts.applyBase()
	if bodyFile != "" {
		if st, err := os.Stat(bodyFile); err != nil || !st.Mode().IsRegular() {
			return fail("body file not found: %s", bodyFile)
		}
	}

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
	if bodyFile != "" {
		body = bodyFile
	}
	return execx.ExecInherit(repoAbs, "gh", "issue", "create",
		"--title", title, "--body-file", body)
}

// extractBodyFile pulls issue's own --body-file FILE out of the trailing
// arguments before the shared option loop runs: the shared loop rejects
// unknown options, and --body-file is issue-only (the UI's composed form
// body overrides the bundled template; spec: "Issue filing uses foundry's
// template without touching the target"). remaining holds everything
// else, in order, for parseOptions.
func extractBodyFile(args []string) (remaining []string, bodyFile string, code int, done bool) {
	remaining = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] != "--body-file" {
			remaining = append(remaining, args[i])
			continue
		}
		if i+1 >= len(args) {
			return nil, "", fail("--body-file needs a path"), true
		}
		bodyFile = args[i+1]
		i++
	}
	return remaining, bodyFile, 0, false
}

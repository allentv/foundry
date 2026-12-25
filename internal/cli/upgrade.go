package cli

import (
	"fmt"

	"github.com/allentv/foundry/internal/execx"
)

func init() {
	register("version", cmdVersion)
	register("upgrade", cmdUpgrade)
}

// cmdVersion prints the foundry label followed by the checkout's git
// describe (or dev when the checkout carries no tags/history).
func cmdVersion(args []string) int {
	root := RootDir()
	bootstrapPATH()
	ver := "dev"
	if out, err := execx.Capture(root, "git", "describe", "--tags", "--always"); err == nil {
		ver = out
	}
	fmt.Printf("foundry %s\n", ver)
	return 0
}

// cmdUpgrade ports the wrapper's upgrade: ff-only pull on the checkout,
// refusing to operate on a non-checkout root.
func cmdUpgrade(args []string) int {
	root := RootDir()
	bootstrapPATH()
	if len(args) != 0 {
		return fail("upgrade takes no arguments")
	}
	if _, err := execx.Capture(root, "git", "rev-parse", "--git-dir"); err != nil {
		return fail("%s is not a git checkout", root)
	}
	if code := execx.ExecInherit(root, "git", "pull", "--ff-only"); code != 0 {
		return fail("update failed — if pinned to a tag, re-run install.sh with FOUNDRY_REF=main")
	}
	ver := "?"
	if out, err := execx.Capture(root, "git", "describe", "--tags", "--always"); err == nil {
		ver = out
	}
	fmt.Printf("foundry: updated to %s\n", ver)
	return 0
}

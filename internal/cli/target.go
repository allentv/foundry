package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/allentv/foundry/internal/registry"
)

func init() {
	register("target", cmdTarget)
}

// cmdTarget implements the target registry's entry points:
// `allentv-foundry target add <path>` records a guarded local checkout
// and prints its derived owner/repo slug (the board's add-target
// action spawns exactly this), `allentv-foundry target remove <target>`
// drops the line matching an owner/repo slug or a path. Both mutate
// only the registry — configuration outside every target, never a
// target's working tree — and refuse in the allentv-foundry: guard
// style (spec: "Target registry entry points").
func cmdTarget(args []string) int {
	if len(args) == 0 {
		return fail("usage: allentv-foundry target add <path> | target remove <target>")
	}
	switch args[0] {
	case "add":
		if len(args) != 2 {
			return fail("usage: allentv-foundry target add <path>")
		}
		return targetAdd(args[1])
	case "remove":
		if len(args) != 2 {
			return fail("usage: allentv-foundry target remove <target>")
		}
		return targetRemove(args[1])
	default:
		return fail("unknown target command: %s", args[0])
	}
}

// targetAdd applies the guards, derives the slug, and records the
// absolutized path — refusing when a line already names it, so the
// registry stays a set.
func targetAdd(path string) int {
	abs, err := registry.CheckoutDir(path)
	if err != nil {
		return fail("%s", err.Error())
	}
	slug, err := registry.Slug(abs)
	if err != nil {
		return fail("%s: %v", abs, err)
	}
	if err := registry.Add(abs); err != nil {
		if errors.Is(err, registry.ErrRecorded) {
			return fail("already recorded: %s", abs)
		}
		return fail("cannot record %s: %v", abs, err)
	}
	fmt.Println(slug)
	return 0
}

// targetRemove resolves the given slug or path against the recorded
// lines and deletes exactly the match. The slug form derives each
// line's slug read-only; a stale or remote-less line simply cannot
// match. Removal works on dead lines too — cleaning up after a deleted
// checkout needs no git present.
func targetRemove(target string) int {
	lines := registry.Read()
	abs := ""
	if filepath.IsAbs(target) {
		for _, line := range lines {
			if samePath(line, target) {
				abs = line
				break
			}
		}
	} else {
		for _, line := range lines {
			dir, err := registry.CheckoutDir(line)
			if err != nil {
				continue
			}
			slug, err := registry.Slug(dir)
			if err != nil {
				continue
			}
			if slug == target {
				abs = line
				break
			}
		}
	}
	if abs == "" {
		return fail("not recorded: %s", target)
	}
	if err := registry.Remove(abs); err != nil {
		return fail("cannot update the target registry: %v", err)
	}
	fmt.Println(abs)
	return 0
}

// samePath compares two recorded/queried paths ignoring one trailing
// slash — the guards' own normalization.
func samePath(a, b string) bool {
	return filepath.Clean(strings.TrimSuffix(a, "/")) ==
		filepath.Clean(strings.TrimSuffix(b, "/"))
}

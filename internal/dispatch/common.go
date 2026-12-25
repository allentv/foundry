package dispatch

import (
	"os"
	"strings"
)

// neutralizeAt rewrites every @ as &#64; so agent-authored text in a GitHub
// comment can never notify anyone (shell oracle: sed 's/@/\&\#64;/g').
func neutralizeAt(s string) string {
	return strings.ReplaceAll(s, "@", "&#64;")
}

// trimRepo strips trailing slashes from a target path so the sibling
// <repo>-foundry state directory is derived identically for any spelling
// (shell oracle: TARGET_REPO="${TARGET_REPO%/}").
func trimRepo(p string) string {
	return strings.TrimRight(p, "/")
}

// isDir reports whether path exists and is a directory — the shell's
// `cd "$dir" || exit 1` guard before gh/git work.
func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// Package registry owns the target registry —
// ${XDG_CONFIG_HOME:-$HOME/.config}/foundry/targets, one absolutized
// checkout path per line in the character of gates.conf — plus the
// target guards and origin-slug derivation that both the CLI's target
// commands and the board's onboarding paths need. It is shared surface:
// internal/cli and internal/board both import it, neither imports the
// other (the command packages stay disjoint).
//
// The registry is configuration and lives outside every target; every
// write here is atomic (temp file + rename in the same directory) so a
// concurrent reader — the board's per-request refresh — never observes
// a half-written file.
package registry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

// Path is the registry file's location.
func Path() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, "foundry", "targets")
}

// Sentinel refusals for the registry mutations, mirrored by the CLI's
// guard messages.
var (
	// ErrRecorded is Add's refusal for a path already in the registry.
	ErrRecorded = errors.New("already recorded")
	// ErrNotRecorded is Remove's refusal when no line matches.
	ErrNotRecorded = errors.New("not recorded")
)

// Read returns the recorded paths (trimmed, blank lines skipped); a
// missing or empty registry yields nil.
func Read() []string {
	data, err := os.ReadFile(Path())
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Write atomically replaces the registry with lines, one path per line
// and a trailing newline; an empty slice leaves an empty file (which
// Read reports as no targets).
func Write(lines []string) error {
	path := Path()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}
	f, err := os.CreateTemp(dir, ".targets-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Record rewrites the registry with dirs, absolutized — the dashboard's
// write after a successful bind.
func Record(dirs []string) error {
	lines := make([]string, 0, len(dirs))
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return err
		}
		lines = append(lines, abs)
	}
	return Write(lines)
}

// Add appends dir (absolutized) to the registry, refusing with
// ErrRecorded when a line already names it.
func Add(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	lines := Read()
	for _, line := range lines {
		if clean(line) == clean(abs) {
			return fmt.Errorf("%w: %s", ErrRecorded, abs)
		}
	}
	return Write(append(lines, abs))
}

// Remove deletes the registry line naming dir (absolutized), refusing
// with ErrNotRecorded when no line matches.
func Remove(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	lines := Read()
	kept := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		if clean(line) == clean(abs) {
			removed = true
			continue
		}
		kept = append(kept, line)
	}
	if !removed {
		return fmt.Errorf("%w: %s", ErrNotRecorded, abs)
	}
	return Write(kept)
}

// clean normalizes a recorded or candidate path for comparison: one
// trailing slash stripped, separators collapsed.
func clean(p string) string {
	return filepath.Clean(strings.TrimSuffix(p, "/"))
}

// CheckoutDir applies the target guards: strip one trailing slash,
// require a directory, absolutize, then require a git checkout. The
// error texts are the pinned allentv-foundry: guard messages.
func CheckoutDir(repo string) (string, error) {
	repo = strings.TrimSuffix(repo, "/")
	st, err := os.Stat(repo)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("not a directory: %s", repo)
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return "", fmt.Errorf("not a directory: %s", repo)
	}
	if _, err := execx.Capture(abs, "git", "rev-parse", "--git-dir"); err != nil {
		return "", fmt.Errorf("not a git repository: %s", abs)
	}
	return abs, nil
}

// Slug resolves a checkout's origin remote URL to its owner/repo name
// through the execx capture seam — the identity vocabulary the bindings
// (owner/repo#N) are matched against. ls-remote --get-url only echoes
// the configured URL: no network is touched.
func Slug(dir string) (string, error) {
	out, err := execx.Capture(dir, "git", "ls-remote", "--get-url", "origin")
	if err != nil {
		return "", errors.New("cannot read origin remote: " + err.Error())
	}
	// ls-remote --get-url echoes the remote's name when it does not exist.
	if strings.TrimSpace(out) == "origin" {
		return "", errors.New("no origin remote — the target needs a GitHub origin remote")
	}
	return SlugFromRemoteURL(out)
}

// SlugFromRemoteURL derives "owner/repo" from a remote URL: https,
// ssh://, and scp-style (git@host:owner/repo) forms, with or without a
// .git suffix.
func SlugFromRemoteURL(raw string) (string, error) {
	badURL := fmt.Errorf("cannot derive owner/repo from remote URL %q", strings.TrimSpace(raw))
	u := strings.TrimSuffix(strings.TrimSpace(raw), ".git")
	if i := strings.Index(u, "://"); i >= 0 {
		rest := u[i+3:]
		j := strings.Index(rest, "/")
		if j < 0 {
			return "", badURL
		}
		u = strings.Trim(rest[j+1:], "/")
	} else if c := strings.Index(u, ":"); c >= 0 && (!strings.Contains(u, "/") || c < strings.Index(u, "/")) {
		// scp-style: git@host:owner/repo — a colon before any slash.
		u = strings.Trim(u[c+1:], "/")
	}
	segs := strings.Split(u, "/")
	if len(segs) < 2 || segs[len(segs)-2] == "" {
		return "", badURL
	}
	return segs[len(segs)-2] + "/" + segs[len(segs)-1], nil
}

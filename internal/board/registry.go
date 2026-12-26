package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// registryPath is the target registry: ${XDG_CONFIG_HOME:-$HOME/.config}/
// foundry/targets — one absolutized checkout path per line, plain text in
// the character of gates.conf. The registry is configuration and lives
// outside every target (spec: "Localhost dashboard command with
// explicit targets").
func registryPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, "foundry", "targets")
}

// recordTargets truncates-and-writes the registry with dirs,
// absolutized, one path per line. It runs only after a successful
// dashboard bind — the guard paths never write.
func recordTargets(dirs []string) error {
	lines := make([]string, 0, len(dirs))
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return err
		}
		lines = append(lines, abs)
	}
	path := registryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// readRegistry returns the recorded paths (trimmed, blank lines
// skipped); a missing or empty registry yields nil.
func readRegistry() []string {
	data, err := os.ReadFile(registryPath())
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

// usableTargets filters registry lines down to live git checkouts,
// skipping each stale line (deleted checkout, not a directory) with a
// warning — a half-removed machine must not brick the default command
// (design decision #2). Zero survivors means the caller fails fast.
func usableTargets(lines []string) []string {
	valid := make([]string, 0, len(lines))
	for _, line := range lines {
		if abs, err := checkoutDir(line); err == nil {
			valid = append(valid, abs)
			continue
		}
		fmt.Fprintf(os.Stderr, "allentv-foundry: skipping stale target: %s\n", line)
	}
	return valid
}

// StartFromRegistry boots UI mode from the target registry — the bare
// invocation of cmd/foundry (spec: "Bare invocation starts UI mode").
// It reads the registry, skips stale lines with a warning, and serves
// the dashboard at the default port over the survivors. ok=false means
// the registry holds no usable target: the caller prints usage and
// exits non-zero, no port ever bound.
func StartFromRegistry() (ok bool, code int) {
	lines := readRegistry()
	if len(lines) == 0 {
		return false, 0
	}
	valid := usableTargets(lines)
	if len(valid) == 0 {
		return false, 0
	}
	targets, code := resolveTargets(valid)
	if code != 0 {
		return true, code
	}
	return true, serveDashboard(targets, defaultPort)
}

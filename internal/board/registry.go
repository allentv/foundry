package board

import (
	"fmt"
	"os"

	"github.com/allentv/foundry/internal/registry"
)

// usableTargets filters registry lines down to live git checkouts,
// skipping each stale line (deleted checkout, not a directory) with a
// warning — a half-removed machine must not brick the default command
// (design decision #2). Zero survivors means the caller fails fast.
func usableTargets(lines []string) []string {
	valid := make([]string, 0, len(lines))
	for _, line := range lines {
		if abs, err := registry.CheckoutDir(line); err == nil {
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
	lines := registry.Read()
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

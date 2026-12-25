package dispatch

import (
	"fmt"
	"os"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

func init() { register("gate", runGate) }

// runGate executes every check in FOUNDRY_GATES_CONF and prints exactly one
// verdict line. Exit codes: 0 = pass, 1 = fail, 2 = misconfigured (fail
// closed: an unusable conf can never produce a green run).
//
// The whole conf is validated before any check runs, so a malformed line
// exits 2 without running anything (spec: gate-checks).
func runGate(_ []string) int {
	conf := os.Getenv("FOUNDRY_GATES_CONF")
	if conf == "" {
		fmt.Println("FOUNDRY_GATE: MISCONFIGURED FOUNDRY_GATES_CONF not set (path to the checks conf — kept outside the target repo, e.g. foundry/gates.conf)")
		return 2
	}

	data, err := os.ReadFile(conf)
	if err != nil {
		fmt.Printf("FOUNDRY_GATE: MISCONFIGURED missing=%s\n", conf)
		return 2
	}

	type check struct{ name, cmd string }
	var checks []check
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 || line[:eq] == "" || line[eq+1:] == "" {
			fmt.Printf("FOUNDRY_GATE: MISCONFIGURED malformed line in %s: %s\n", conf, line)
			return 2
		}
		checks = append(checks, check{name: line[:eq], cmd: line[eq+1:]})
	}
	if len(checks) == 0 {
		fmt.Printf("FOUNDRY_GATE: MISCONFIGURED no checks in %s\n", conf)
		return 2
	}

	// Checks run through the shell in the caller's working directory (the
	// worktree the gate was invoked from).
	wd, _ := os.Getwd()
	failed := 0
	for _, c := range checks {
		if execx.ExecInherit(wd, "sh", "-c", c.cmd) == 0 {
			fmt.Printf("gate: %s OK\n", c.name)
		} else {
			fmt.Printf("gate: %s FAIL\n", c.name)
			failed++
		}
	}

	if failed > 0 {
		fmt.Printf("FOUNDRY_GATE: FAIL failed=%d checks=%d\n", failed, len(checks))
		return 1
	}
	fmt.Printf("FOUNDRY_GATE: PASS checks=%d\n", len(checks))
	return 0
}

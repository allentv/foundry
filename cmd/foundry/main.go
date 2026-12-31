// Command foundry is the foundry software-factory CLI and dispatcher.
//
// One binary, three audiences:
//
//   - users:      allentv-foundry — no arguments is UI mode (BREAKING:
//     the dashboard served from the target registry;
//     fail-fast usage error when the registry holds no
//     checkout). With arguments:
//     allentv-foundry <issue|triage|implement|review|report|dashboard|doctor|upgrade|version|help>
//   - workflows:  foundry dispatch
//     <claim|gate|triage-decide|open-pr|review-decide|report|evaluate|watch|recover|prune|context>
//   - board:      allentv-foundry dashboard <repo> — internal/board registers
//     `dashboard`; its board actions spawn only allowlisted cli entry points
//
// Command packages own their inventories (init() self-registration inside
// internal/cli, internal/dispatch, and internal/board) so the namespaces
// stay disjoint.
package main

import (
	"fmt"
	"os"

	"github.com/allentv/foundry/internal/board"
	"github.com/allentv/foundry/internal/cli"
	"github.com/allentv/foundry/internal/dispatch"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		// BREAKING (add-ui-mode): bare invocation is UI mode — serve
		// the dashboard from the target registry. With no usable
		// recorded target it fails fast as dashboard does: full usage,
		// the usage error, non-zero, no port bound.
		ok, code := board.StartFromRegistry()
		if !ok {
			cli.Usage()
			fmt.Fprintln(os.Stderr, "allentv-foundry: usage: allentv-foundry dashboard <repo>... [--port N]")
			return 1
		}
		return code
	}

	if args[0] == "dispatch" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "foundry: dispatch needs a subcommand (claim|gate|triage-decide|open-pr|review-decide|report|watch|recover|evaluate)")
			return 1
		}
		fn, ok := dispatch.Commands[args[1]]
		if !ok {
			fmt.Fprintf(os.Stderr, "foundry: unknown dispatch command: %s\n", args[1])
			return 1
		}
		return fn(args[2:])
	}

	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		cli.Usage()
		return 0
	}

	fn, ok := cli.Commands[args[0]]
	if !ok {
		// The third disjoint registry: the read-only task board.
		if boardFn, ok := board.Commands[args[0]]; ok {
			return boardFn(args[1:])
		}
		cli.Usage()
		fmt.Fprintf(os.Stderr, "allentv-foundry: unknown command: %s\n", args[0])
		return 1
	}
	return fn(args[1:])
}

// Package dispatch implements workflow-invoked commands:
//
//	foundry dispatch <claim|gate|triage-decide|open-pr|review-decide|report>
//
// They read their inputs from environment variables (the same names the
// dagu workflows already set for the shell era), print FOUNDRY-prefixed
// lines, and return process exit codes. Command files register themselves in
// init() via register(); they must stay disjoint from internal/cli.
package dispatch

// Commands maps a dispatch subcommand name to its handler. Populated by
// init() in this package's files.
var Commands = map[string]func(args []string) int{}

func register(name string, fn func(args []string) int) {
	if _, dup := Commands[name]; dup {
		panic("duplicate dispatch command: " + name)
	}
	Commands[name] = fn
}

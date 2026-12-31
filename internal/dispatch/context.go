package dispatch

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/allentv/foundry/internal/contextpack"
	"github.com/allentv/foundry/internal/execx"
)

func init() { register("context", runContext) }

// runContext is `dispatch context`: assemble one issue's context pack
// (depth pack) or today's issue JSON (depth shallow). The pack goes to
// stdout alone — warnings and the single FOUNDRY: context footprint
// line go to stderr, so a workflow can pipe stdout straight into an
// agent session uncorrupted.
//
// Exit codes follow the house fail directions: 2 = refusal before any
// output (unknown depth value at the flag, missing GitHub credential,
// unresolvable repository identity — no pack, no gh content calls, no
// external fetches); 1 = a fetch failed (gh/journal read errors); 0 =
// pack emitted (external sources that failed are warnings, not
// failures — they are advisory by contract).
func runContext(args []string) int {
	fs := flag.NewFlagSet("context", flag.ContinueOnError)
	depth := fs.String("depth", contextpack.DepthShallow,
		"context depth: shallow (issue JSON) | pack (full context pack)")
	limit := fs.Int("limit", contextpack.DefaultLimit,
		"related-work cap per kind (pack depth)")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "FOUNDRY: context refused: %v\n", err)
		return 2
	}
	if *depth != contextpack.DepthShallow && *depth != contextpack.DepthPack {
		fmt.Fprintf(os.Stderr,
			"FOUNDRY: context refused: -depth must be %s or %s (got %q)\n",
			contextpack.DepthShallow, contextpack.DepthPack, *depth)
		return 2
	}
	if *limit < 1 {
		fmt.Fprintf(os.Stderr, "FOUNDRY: context refused: -limit must be positive (got %d)\n", *limit)
		return 2
	}

	target := trimRepo(execx.RequireEnv("TARGET_REPO"))
	issue := execx.RequireEnv("ISSUE")

	// One gh rate budget for every GitHub query this run makes — the
	// same bucket pattern watch uses (403 pushes the shared horizon).
	lim := newTokenBucket(defaultWatchRate, defaultWatchBurst)
	deps := contextpack.Deps{
		Capture: func(dir, name string, args ...string) (string, error) {
			if name == "gh" {
				return ghCapture(lim, dir, args...)
			}
			return execx.Capture(dir, name, args...)
		},
		Do:     externalClient.Do,
		Getenv: os.Getenv,
	}

	out, err := contextpack.Build(deps, contextpack.Options{
		Target: target,
		Issue:  issue,
		Depth:  *depth,
		Limit:  *limit,
	})
	if err != nil {
		if errors.Is(err, contextpack.ErrCredential) || errors.Is(err, contextpack.ErrRepo) {
			fmt.Fprintf(os.Stderr, "FOUNDRY: context refused: %v\n", err)
			return 2
		}
		fmt.Fprintf(os.Stderr, "FOUNDRY: context: %v\n", err)
		return 1
	}

	// The pack is the only stdout content; everything else is stderr.
	fmt.Print(out.Pack)
	for _, w := range out.Warnings {
		fmt.Fprintln(os.Stderr, w)
	}
	fmt.Fprintln(os.Stderr, out.Footprint)
	return 0
}

// externalClient bounds external source fetches: a total deadline so a
// dripping endpoint cannot stall the step, and no https→http downgrade
// redirects (the Authorization header follows same-host redirects —
// never let a downgrade carry it in cleartext).
var externalClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme == "http" {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

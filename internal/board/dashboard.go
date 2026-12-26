package board

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/allentv/foundry/internal/registry"
)

// Commands maps a board subcommand name to its handler. Populated by
// init() in this package's files: the third disjoint command registry
// (alongside internal/cli and internal/dispatch) that cmd/foundry consults
// after its cli lookup fails.
var Commands = map[string]func(args []string) int{}

func register(name string, fn func(args []string) int) {
	if _, dup := Commands[name]; dup {
		panic("duplicate board command: " + name)
	}
	Commands[name] = fn
}

// The dashboard's bind defaults (design decision #8): localhost only,
// fixed port unless --port says otherwise.
const (
	bindHost    = "127.0.0.1"
	defaultPort = 7417
)

func init() {
	register("dashboard", cmdDashboard)
}

// fail prints an allentv-foundry-prefixed message to stderr (the CLI's
// guard style) and returns exit 1 instead of exiting, so handlers stay
// testable.
func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "allentv-foundry: "+format+"\n", a...)
	return 1
}

// ServeHTTP binds addr, calls onBound once the listener is up (that is
// when the URL is printed), then serves the board until the process is
// interrupted. It is the package's serving seam — a package-level
// variable in the style of execx's seams, swapped by this package's
// guard-path tests and by cmd/foundry's bare-invocation tests so they
// can assert that no listener is ever attempted.
var ServeHTTP = func(addr string, handler http.Handler, onBound func()) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	onBound()
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

// cmdDashboard implements `allentv-foundry dashboard [<repo>…] [--port N]`:
// argument validation, the target guards, and origin-remote resolution all
// run before any port is bound (spec: "Localhost dashboard command with
// explicit targets").
func cmdDashboard(args []string) int {
	var repos []string
	port := defaultPort
	for rest := args; len(rest) > 0; rest = rest[1:] {
		a := rest[0]
		if a == "--port" {
			if len(rest) < 2 {
				return fail("--port needs a number")
			}
			n, err := strconv.Atoi(rest[1])
			if err != nil || n < 1 || n > 65535 {
				return fail("--port needs a number")
			}
			port = n
			rest = rest[1:]
			continue
		}
		if strings.HasPrefix(a, "-") {
			return fail("unknown option: %s", a)
		}
		repos = append(repos, a)
	}
	if len(repos) == 0 {
		return fail("usage: allentv-foundry dashboard <repo>... [--port N]")
	}
	targets, code := resolveTargets(repos)
	if code != 0 {
		return code
	}
	return serveDashboard(targets, port)
}

// serveDashboard binds the localhost port, prints the URL, and serves one
// shared board over every configured target until interrupted. A
// successful bind also records the targets in the registry for the next
// bare invocation (spec: "Localhost dashboard command with explicit
// targets"); a registry write failure warns on stderr but keeps the
// board serving — the board itself needs no registry.
func serveDashboard(targets []Target, port int) int {
	addr := net.JoinHostPort(bindHost, strconv.Itoa(port))
	onBound := func() {
		fmt.Printf("http://%s\n", addr)
		maybeOpenBrowser("http://" + addr)
		dirs := make([]string, len(targets))
		for i, t := range targets {
			dirs[i] = t.Dir
		}
		if err := registry.Record(dirs); err != nil {
			fmt.Fprintf(os.Stderr,
				"allentv-foundry: cannot record the target registry: %v\n", err)
		}
	}
	if err := ServeHTTP(addr, newServer(targets, CollectAll, spawnCLI).handler(), onBound); err != nil {
		return fail("cannot serve on %s: %v", addr, err)
	}
	return 0
}

// resolveTargets applies the CLI's target guards in order — directory,
// then git checkout — and resolves each checkout's origin remote to its
// owner/repo name. Every guard fails fast in the allentv-foundry: style
// before a port is bound.
func resolveTargets(repos []string) ([]Target, int) {
	targets := make([]Target, 0, len(repos))
	for _, repo := range repos {
		abs, code := validateCheckout(repo)
		if code != 0 {
			return nil, code
		}
		name, err := registry.Slug(abs)
		if err != nil {
			return nil, fail("%s: %v", abs, err)
		}
		targets = append(targets, Target{Dir: abs, Repo: name})
	}
	return targets, 0
}

// validateCheckout applies the target guards in the allentv-foundry:
// guard style, returning the exit code. The guards themselves live in
// the shared registry package — internal/cli applies the same ones.
func validateCheckout(repo string) (string, int) {
	abs, err := registry.CheckoutDir(repo)
	if err != nil {
		return "", fail("%s", err.Error())
	}
	return abs, 0
}

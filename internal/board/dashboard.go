package board

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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

// serveHTTP binds addr, calls onBound once the listener is up (that is
// when the URL is printed), then serves the board until the process is
// interrupted. It is a package variable so guard-path tests can swap it
// and assert that no listener is ever attempted.
var serveHTTP = func(addr string, handler http.Handler, onBound func()) error {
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
// shared board over every configured target until interrupted.
func serveDashboard(targets []Target, port int) int {
	addr := net.JoinHostPort(bindHost, strconv.Itoa(port))
	onBound := func() { fmt.Printf("http://%s\n", addr) }
	if err := serveHTTP(addr, newServer(targets, CollectAll, spawnCLI).handler(), onBound); err != nil {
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
		name, err := remoteRepoName(abs)
		if err != nil {
			return nil, fail("%s: %v", abs, err)
		}
		targets = append(targets, Target{Dir: abs, Repo: name})
	}
	return targets, 0
}

// validateCheckout mirrors internal/cli's target guards and their pinned
// messages: strip one trailing slash, require a directory, absolutize,
// then require a git checkout.
func validateCheckout(repo string) (string, int) {
	repo = strings.TrimSuffix(repo, "/")
	st, err := os.Stat(repo)
	if err != nil || !st.IsDir() {
		return "", fail("not a directory: %s", repo)
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return "", fail("not a directory: %s", repo)
	}
	if _, err := captureRO(abs, "git", "rev-parse", "--git-dir"); err != nil {
		return "", fail("not a git repository: %s", abs)
	}
	return abs, 0
}

// remoteRepoName resolves a checkout's origin remote URL to its
// owner/repo name through the read-only allowlist — the identity
// vocabulary the bindings (owner/repo#N) are matched against.
func remoteRepoName(dir string) (string, error) {
	out, err := captureRO(dir, "git", "ls-remote", "--get-url", "origin")
	if err != nil {
		return "", errors.New("cannot read origin remote: " + err.Error())
	}
	// ls-remote --get-url echoes the remote's name when it does not exist.
	if strings.TrimSpace(out) == "origin" {
		return "", errors.New("no origin remote — the target needs a GitHub origin remote")
	}
	return repoFromRemoteURL(out)
}

// repoFromRemoteURL derives "owner/repo" from a remote URL: https, ssh://,
// and scp-style (git@host:owner/repo) forms, with or without a .git suffix.
func repoFromRemoteURL(raw string) (string, error) {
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

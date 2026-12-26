package board

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/registry"
)

// targetSeam answers the capture seam for onboarding tests: git reads
// pass (rev-parse) or derive per-dir slugs (ls-remote), and the sync
// `target` CLI run returns "sync output" — optionally running a side
// effect that simulates what the real CLI does to the registry.
func targetSeam(t *testing.T, slugByDir map[string]string, onCLI func(args []string)) *[]call {
	t.Helper()
	return swapCapture(t, func(c call) (string, error) {
		switch {
		case c.name == "git" && strings.Join(c.args, " ") == "ls-remote --get-url origin":
			if slug, ok := slugByDir[c.dir]; ok {
				return "https://github.com/" + slug + ".git", nil
			}
			return "origin", nil // no origin remote configured
		case c.name == "git": // rev-parse --git-dir
			return "", nil
		default:
			if onCLI != nil {
				onCLI(c.args)
			}
			return "sync output", nil
		}
	})
}

// newTargetServer builds a server over the given targets with the
// fixture collector and no detached spawn.
func newTargetServer(targets ...Target) *server {
	return newServer(targets,
		func([]Target) ([]TargetState, error) { return fixtureStates(), nil },
		func(dir, logPath string, argv ...string) error { return nil })
}

// boardTargets fetches /api/board and returns the wire targets key.
func boardTargets(t *testing.T, s *server) []string {
	t.Helper()
	rr := postAction(s, http.MethodGet, "/api/board", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("board status = %d, body %s", rr.Code, rr.Body.String())
	}
	payload := decodeBody(t, rr)
	raw, ok := payload["targets"].([]any)
	if !ok {
		t.Fatalf("targets = %v, want an array", payload["targets"])
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		out = append(out, v.(string))
	}
	return out
}

// Task 3.1 — accepted add-target: 200 with the pinned command line and
// the exact sync argv (target add <path>), no detached spawn.
func TestAddTargetAcceptedSync(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	var cliArgs [][]string
	targetSeam(t, map[string]string{dir: "acme/web"}, func(args []string) {
		cliArgs = append(cliArgs, args)
	})
	s := newTargetServer(Target{Dir: "/src/api", Repo: "acme/api"})

	rr := postAction(s, http.MethodPost, actionRoute+"add-target",
		`{"path":"`+dir+`"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rr.Code, rr.Body.String())
	}
	payload := decodeBody(t, rr)
	if payload["command"] != "allentv-foundry target add "+dir {
		t.Errorf("command = %v, want target add command", payload["command"])
	}
	if payload["output"] != "sync output" {
		t.Errorf("output = %v, want the captured CLI output", payload["output"])
	}
	if len(cliArgs) != 1 ||
		!equalStringSlices(cliArgs[0], []string{"target", "add", dir}) {
		t.Errorf("sync argv = %q, want [target add <path>]", cliArgs)
	}
}

// Task 3.1 — accepted remove-target: 200, argv carries the mapped
// checkout dir (the wire carried only the slug).
func TestRemoveTargetAcceptedSync(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var cliArgs [][]string
	targetSeam(t, nil, func(args []string) {
		cliArgs = append(cliArgs, args)
	})
	s := newTargetServer(
		Target{Dir: "/src/api", Repo: "acme/api"},
		Target{Dir: "/src/web", Repo: "acme/web"})

	rr := postAction(s, http.MethodPost, actionRoute+"remove-target",
		`{"target":"acme/web"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rr.Code, rr.Body.String())
	}
	payload := decodeBody(t, rr)
	if payload["command"] != "allentv-foundry target remove /src/web" {
		t.Errorf("command = %v, want target remove command", payload["command"])
	}
	if len(cliArgs) != 1 ||
		!equalStringSlices(cliArgs[0], []string{"target", "remove", "/src/web"}) {
		t.Errorf("sync argv = %q, want [target remove /src/web]", cliArgs[0])
	}
}

// Task 3.2 — add-target's refusal ladder: every rung answers with its
// pinned status and message, spawns nothing, and leaves the registry
// byte-identical.
func TestAddTargetRefusalLadder(t *testing.T) {
	abs := t.TempDir() // an existing directory for the later rungs
	for _, tc := range []struct {
		name     string
		body     string
		rego     string // registry content before the request ("" = empty)
		failGit  bool   // rev-parse fails
		noOrigin bool   // ls-remote echoes "origin"
		status   int
		reason   string
	}{
		{"missing path", `{}`, "", false, false, 400, "path is missing"},
		{"relative path", `{"path":"src/api"}`, "", false, false, 400, "path must be absolute"},
		{"not a directory", `{"path":"/nonexistent-onboard-check"}`, "", false, false, 409, "not a directory"},
		{"not a git checkout", `{"path":"` + abs + `"}`, "", true, false, 409, "not a git repository"},
		{"no origin remote", `{"path":"` + abs + `"}`, "", false, true, 409, "no origin remote"},
		{"already configured path", `{"path":"` + abs + `"}`, abs + "\n", false, false, 409, "already configured: " + abs},
		{"already configured slug", `{"path":"` + abs + `"}`, "", false, false, 409, "already configured: acme/api"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			writeRegistry(t, tc.rego)
			if tc.failGit {
				swapCapture(t, func(c call) (string, error) {
					return "", errors.New("git rev-parse: exit 128")
				})
			} else if tc.noOrigin {
				targetSeam(t, nil, nil) // slug map miss → "origin" echo
			} else {
				// Derive acme/api for any dir so the slug-dup rung can
				// hit the configured target.
				targetSeam(t, map[string]string{abs: "acme/api"}, nil)
			}
			s := newTargetServer(Target{Dir: "/src/api", Repo: "acme/api"})
			before := registry.Read()

			rr := postAction(s, http.MethodPost, actionRoute+"add-target", tc.body)
			if rr.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", rr.Code, tc.status, rr.Body.String())
			}
			payload := decodeBody(t, rr)
			msg, _ := payload["error"].(string)
			if !strings.Contains(msg, tc.reason) {
				t.Errorf("error = %q, want it to contain %q", msg, tc.reason)
			}
			if got := registry.Read(); len(got) != len(before) {
				t.Errorf("registry changed: %v -> %v", before, got)
			}
		})
	}
}

// Task 3.2 — remove-target's refusal ladders: malformed body, unknown
// slug, and the last-target rung all refuse before any spawn.
func TestRemoveTargetRefusalLadder(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, tc := range []struct {
		name    string
		targets []Target
		body    string
		status  int
		reason  string
	}{
		{"target missing", []Target{{Dir: "/src/api", Repo: "acme/api"}}, `{}`,
			400, "target is missing"},
		{"malformed slug", []Target{{Dir: "/src/api", Repo: "acme/api"}},
			`{"target":"nope"}`, 409, "malformed target"},
		{"unconfigured slug", []Target{{Dir: "/src/api", Repo: "acme/api"}},
			`{"target":"acme/other"}`, 409, "not configured"},
		{"last target", []Target{{Dir: "/src/api", Repo: "acme/api"}},
			`{"target":"acme/api"}`, 409, "cannot remove the last configured target"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			swapCapture(t, nil)
			s := newTargetServer(tc.targets...)
			rr := postAction(s, http.MethodPost, actionRoute+"remove-target", tc.body)
			if rr.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", rr.Code, tc.status, rr.Body.String())
			}
			payload := decodeBody(t, rr)
			msg, _ := payload["error"].(string)
			if !strings.Contains(msg, tc.reason) {
				t.Errorf("error = %q, want it to contain %q", msg, tc.reason)
			}
		})
	}
}

// Task 3.3 — an accepted add is served immediately: the fake CLI
// rewrites the registry exactly as `target add` does, and the next
// board payload carries the new slug without a restart.
func TestAcceptedAddServesOnNextPoll(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	if err := registry.Record([]string{a}); err != nil {
		t.Fatal(err)
	}
	targetSeam(t, map[string]string{a: "acme/api", b: "acme/web"},
		func(args []string) {
			if len(args) == 3 && args[0] == "target" && args[1] == "add" {
				if err := registry.Add(args[2]); err != nil {
					t.Errorf("simulated CLI Add: %v", err)
				}
			}
		})
	s := newTargetServer(Target{Dir: a, Repo: "acme/api"})

	rr := postAction(s, http.MethodPost, actionRoute+"add-target",
		`{"path":"`+b+`"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("add status = %d, want 200; body %s", rr.Code, rr.Body.String())
	}
	got := boardTargets(t, s)
	if len(got) != 2 || got[0] != "acme/api" || got[1] != "acme/web" {
		t.Errorf("board targets = %v, want [acme/api acme/web]", got)
	}
}

// Task 3.3 — a terminal `target add|remove` (external registry edit)
// is picked up by the next board request via the stamp backstop.
func TestExternalRegistryEditRefreshes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, c := t.TempDir(), t.TempDir()
	if err := registry.Record([]string{a}); err != nil {
		t.Fatal(err)
	}
	targetSeam(t, map[string]string{a: "acme/api", c: "acme/other"}, nil)
	s := newTargetServer(Target{Dir: a, Repo: "acme/api"})

	if err := registry.Record([]string{c}); err != nil { // external swap
		t.Fatal(err)
	}
	got := boardTargets(t, s)
	if len(got) != 1 || got[0] != "acme/other" {
		t.Errorf("board targets = %v, want [acme/other]", got)
	}
}

// Task 3.3 — a torn read (registry emptied between writes) keeps the
// last good set instead of dropping every target.
func TestTornRegistryKeepsTargets(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := t.TempDir()
	if err := registry.Record([]string{a}); err != nil {
		t.Fatal(err)
	}
	targetSeam(t, map[string]string{a: "acme/api"}, nil)
	s := newTargetServer(Target{Dir: a, Repo: "acme/api"})

	writeRegistry(t, "")
	got := boardTargets(t, s)
	if len(got) != 1 || got[0] != "acme/api" {
		t.Errorf("board targets = %v, want the last good set [acme/api]", got)
	}
}

package contextpack

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// call is one recorded seam invocation: dir, binary, then args.
type call struct {
	dir, name string
	args      []string
}

// recorder captures every Capture invocation and answers through respond.
type recorder struct {
	calls   []call
	respond func(c call) (string, error)
}

func (r *recorder) capture(dir, name string, args ...string) (string, error) {
	c := call{dir: dir, name: name, args: args}
	r.calls = append(r.calls, c)
	if r.respond == nil {
		return "", nil
	}
	return r.respond(c)
}

func (r *recorder) ghCalls() []call {
	var out []call
	for _, c := range r.calls {
		if c.name == "gh" {
			out = append(out, c)
		}
	}
	return out
}

func hasArgs(c call, want ...string) bool {
	if len(c.args) != len(want) {
		// allow prefix-style checks by caller instead
		return false
	}
	for i := range want {
		if c.args[i] != want[i] {
			return false
		}
	}
	return true
}

func argsJoin(c call) string { return strings.Join(c.args, " ") }

// fixture: the issue JSON gh returns at pack depth.
const fixtureIssueJSON = `{"title":"Fix the gate","body":"Prior work: https://jira.example.com/browse/OPS-12 and https://wiki.example.com/wiki/spaces/OPS/pages/999/Runbook","labels":[{"name":"factory:ready"},{"name":"bug"}],"state":"OPEN"}`

const fixtureGraphQL = `{"data":{"repository":{"issue":{"timelineItems":{"nodes":[{"__typename":"ConnectedEvent","subject":{"__typename":"Issue","number":9,"title":"Prior fix","state":"CLOSED","url":"https://github.com/acme/repo/issues/9","labels":{"nodes":[{"name":"bug"}]}}},{"__typename":"CrossReferencedEvent","source":{"__typename":"PullRequest","number":7,"title":"Refactor gates","state":"MERGED","url":"https://github.com/acme/repo/pull/7","labels":{"nodes":[{"name":"factory:review"}]}}},{"source":null}]}}}}}`

// searchFixture returns a `gh api search/issues` payload: n newest
// items out of a larger total, newest first — total_count is what the
// omitted count is computed from.
func searchFixture(kind string, total, n int) string {
	items := make([]string, 0, n)
	for i := range n {
		num := 100 + i
		items = append(items, fmt.Sprintf(
			`{"number":%d,"title":"%s item %d","state":"closed","html_url":"https://github.com/acme/repo/%s/%d","updated_at":"2026-12-%02dT00:00:00Z","labels":[{"name":"bug"}]}`,
			num, kind, num, kind, num, 20-i))
	}
	return fmt.Sprintf(`{"total_count":%d,"items":[%s]}`, total, strings.Join(items, ","))
}

// newFixture wires a recorder answering every query the pack makes,
// plus a temp config root and sibling state dir with journal/ckpt/evals.
func newFixture(t *testing.T) (*recorder, Deps, Options) {
	t.Helper()
	target := t.TempDir()
	state := journalStateDir(target)

	// Sibling state: journal with two entries, a checkpoint, evaluations
	// for the current issue and a related one.
	mustMkdir(t, filepath.Join(state, "journal"))
	mustWrite(t, filepath.Join(state, "journal", "12.log"),
		`{"seq":1,"ts":"2026-12-01T00:00:00Z","kind":"claim"}
{"seq":2,"ts":"2026-12-01T00:01:00Z","kind":"checkpoint"}
`)
	mustWrite(t, filepath.Join(state, "journal", "12.ckpt"),
		`{"seq":1,"summary":"triaged and claimed"}`)
	mustMkdir(t, filepath.Join(state, "evaluations", "12"))
	mustWrite(t, filepath.Join(state, "evaluations", "12", "2026-12-01.md"),
		"run 1 assumed gates.conf is the only gate source\n")
	mustMkdir(t, filepath.Join(state, "evaluations", "9"))
	mustWrite(t, filepath.Join(state, "evaluations", "9", "2026-11-20.md"),
		"related issue evaluation\n")

	cfgRoot := t.TempDir()
	mustMkdir(t, filepath.Join(cfgRoot, "acme"))
	mustWrite(t, filepath.Join(cfgRoot, "acme", "repo"),
		`# per-target context sources
jira.base=https://jira.example.com
jira.user=ops@example.com
jira.token_env=JIRA_API_TOKEN
`)

	env := map[string]string{"JIRA_API_TOKEN": "sekrit-jira-token-9"}

	rec := &recorder{}
	rec.respond = func(c call) (string, error) {
		switch {
		case c.name == "git" && hasArgs(c, "ls-remote", "--get-url", "origin"):
			return "https://github.com/acme/repo.git", nil
		case hasArgs(c, "api", "user", "--jq", ".login"):
			return "allen", nil
		case c.args[0] == "issue" && c.args[1] == "view":
			return fixtureIssueJSON, nil
		case c.args[0] == "api" && c.args[1] == "graphql":
			return fixtureGraphQL, nil
		case c.args[0] == "api" && len(c.args) > 3 && c.args[3] == "search/issues":
			q := ""
			for _, a := range c.args {
				if strings.HasPrefix(a, "q=") {
					q = a[2:]
				}
			}
			switch {
			case strings.Contains(q, "is:issue"):
				return searchFixture("issue", 12, 10), nil
			case strings.Contains(q, "is:pr"):
				return searchFixture("pr", 2, 2), nil
			}
			return "", fmt.Errorf("unexpected search query %q", q)
		}
		return "", fmt.Errorf("unexpected call: %s %s", c.name, strings.Join(c.args, " "))
	}

	// External server: always refuses — exercises the fail-soft path.
	do := func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusForbidden,
			Body:       http.NoBody,
			Request:    req,
		}, nil
	}

	deps := Deps{
		Capture:    rec.capture,
		Do:         do,
		Getenv:     func(k string) string { return env[k] },
		ConfigRoot: cfgRoot,
	}
	opts := Options{Target: target, Issue: "12", Depth: DepthPack}
	return rec, deps, opts
}

func journalStateDir(target string) string { return strings.TrimRight(target, "/") + "-foundry" }

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestBuildShallowIsByteCompatible(t *testing.T) {
	fixture := fixtureIssueJSON + "\n"
	rec := &recorder{respond: func(c call) (string, error) {
		if !hasArgs(c, "issue", "view", "12", "--json", "title,body,labels") {
			t.Errorf("shallow must issue exactly today's query, got %q", argsJoin(c))
		}
		return fixtureIssueJSON, nil // execx.Capture trims the trailing newline
	}}
	out, err := Build(Deps{Capture: rec.capture}, Options{Target: t.TempDir(), Issue: "12"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if out.Pack != fixture {
		t.Errorf("shallow stdout not byte-compatible:\n got %q\nwant %q", out.Pack, fixture)
	}
	if n := len(rec.ghCalls()); n != 1 {
		t.Errorf("shallow must make exactly one gh call, made %d", n)
	}
	if want := "depth=shallow sections=1 related=0"; !strings.Contains(out.Footprint, want) {
		t.Errorf("footprint %q missing %q", out.Footprint, want)
	}
}

func TestBuildUnknownDepthRefused(t *testing.T) {
	_, err := Build(Deps{}, Options{Target: t.TempDir(), Issue: "12", Depth: "deep"})
	if err == nil || !strings.Contains(err.Error(), "unknown depth") {
		t.Fatalf("want unknown-depth error, got %v", err)
	}
}

func TestBuildMissingCredentialStopsEverything(t *testing.T) {
	rec := &recorder{respond: func(c call) (string, error) {
		return "", errors.New("gh: authentication required")
	}}
	_, err := Build(Deps{Capture: rec.capture}, Options{Target: t.TempDir(), Issue: "12", Depth: DepthPack})
	if !errors.Is(err, ErrCredential) {
		t.Fatalf("want ErrCredential, got %v", err)
	}
	gh := rec.ghCalls()
	if len(gh) != 1 || !hasArgs(gh[0], "api", "user", "--jq", ".login") {
		t.Errorf("preflight must run alone before anything else, got %v", gh)
	}
	for _, c := range rec.calls {
		if c.name == "git" || (c.name == "gh" && len(c.args) > 0 && c.args[0] != "api") {
			t.Errorf("no fetch may run before preflight: %s %s", c.name, argsJoin(c))
		}
	}
}

func TestBuildUnresolvableRepoRefused(t *testing.T) {
	rec := &recorder{respond: func(c call) (string, error) {
		if c.name == "git" {
			return "origin", nil // ls-remote echo: no remote configured
		}
		return "allen", nil
	}}
	_, err := Build(Deps{Capture: rec.capture}, Options{Target: t.TempDir(), Issue: "12", Depth: DepthPack})
	if !errors.Is(err, ErrRepo) {
		t.Fatalf("want ErrRepo, got %v", err)
	}
}

func TestBuildPackSectionsHistoryAndFootprint(t *testing.T) {
	_, deps, opts := newFixture(t)
	out, err := Build(deps, opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Section order is fixed.
	order := []string{"## Current issue", "## Related work", "## Run history", "## External references"}
	last := -1
	for _, h := range order {
		i := strings.Index(out.Pack, h)
		if i < 0 {
			t.Fatalf("missing section %q in pack:\n%s", h, out.Pack)
		}
		if i <= last {
			t.Errorf("section %q out of order", h)
		}
		last = i
	}

	// Related: linked + cross-referenced + capped label-matched.
	for _, want := range []string{
		"- linked issue #9 (closed, labels: bug): Prior fix",
		"- cross-referenced pr #7 (merged, labels: factory:review): Refactor gates",
		"- label-matched issue #100 (closed, labels: bug):",
		"- label-matched pr #100 (merged, labels: bug):",
		"omitted: 2 label-matched items beyond the cap of 10",
	} {
		if !strings.Contains(out.Pack, want) {
			t.Errorf("pack missing %q", want)
		}
	}

	// History: checkpoint summary, tail counts, own + related evals.
	for _, want := range []string{
		`seq=1 summary="triaged and claimed"`,
		"entries after checkpoint: 1",
		"journal entries total: 2",
		"assumed gates.conf is the only gate source",
		"related issue evaluation",
	} {
		if !strings.Contains(out.Pack, want) {
			t.Errorf("history missing %q", want)
		}
	}

	// External: 403 fails soft — the refused source is omitted from the
	// pack (spec) while the section survives with its empty state, and
	// the refusal is announced once on the warning channel.
	if strings.Contains(out.Pack, "### JIRA OPS-12") {
		t.Errorf("refused JIRA source must be omitted from the pack:\n%s",
			out.Pack[strings.Index(out.Pack, "## External"):])
	}
	if !strings.Contains(out.Pack, "Nothing to surface: every configured reference failed to fetch") {
		t.Errorf("external section missing its empty state")
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "FOUNDRY: context: jira OPS-12: HTTP 403") {
		t.Errorf("want one 403 warning, got %v", out.Warnings)
	}

	// Footprint: exact contract line with real counts.
	if want := "FOUNDRY: context issue=12 depth=pack sections=4 related=14 bytes="; !strings.HasPrefix(out.Footprint, want) {
		t.Errorf("footprint %q does not start %q", out.Footprint, want)
	}
	if !strings.HasSuffix(out.Footprint, fmt.Sprintf("bytes=%d", len(out.Pack))) {
		t.Errorf("footprint byte count must equal pack length: %q (pack %d)", out.Footprint, len(out.Pack))
	}

	// Credential hygiene: the sentinel token never reaches any output.
	if strings.Contains(out.Pack+out.Footprint+strings.Join(out.Warnings, "\n"), "sekrit-jira-token-9") {
		t.Error("credential value leaked into pack output")
	}

	// Stable output: two runs over unchanged state render identically.
	again, err := Build(deps, opts)
	if err != nil {
		t.Fatalf("second Build: %v", err)
	}
	if again.Pack != out.Pack {
		t.Errorf("pack not stable across runs:\n--- first ---\n%s\n--- second ---\n%s", out.Pack, again.Pack)
	}
}

func TestBuildNothingToSurface(t *testing.T) {
	target := t.TempDir()
	rec := &recorder{respond: func(c call) (string, error) {
		switch {
		case c.name == "git":
			return "git@github.com:acme/repo.git", nil
		case c.args[0] == "api" && c.args[1] == "graphql":
			return `{"data":{"repository":{"issue":{"timelineItems":{"nodes":[]}}}}}`, nil
		case c.args[0] == "issue" && c.args[1] == "view":
			return `{"title":"Lonely","body":"nothing linked","labels":[],"state":"OPEN"}`, nil
		case c.args[0] == "api" && len(c.args) > 3 && c.args[3] == "search/issues":
			return `{"total_count":0,"items":[]}`, nil
		}
		return "allen", nil
	}}
	deps := Deps{Capture: rec.capture, Getenv: func(string) string { return "" }, ConfigRoot: t.TempDir()}
	out, err := Build(deps, Options{Target: target, Issue: "5", Depth: DepthPack})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if strings.Contains(out.Pack, "## External references") {
		t.Error("unconfigured external sources must not add a section")
	}
	for _, want := range []string{
		"Nothing to surface: no linked, cross-referenced, or label-matched work.",
		"Nothing to surface: no journal or evaluation history.",
	} {
		if !strings.Contains(out.Pack, want) {
			t.Errorf("pack missing empty state %q", want)
		}
	}
	if strings.Contains(out.Pack, "## External references") {
		t.Error("no-config pack must omit External references")
	}
	if len(out.Warnings) != 0 {
		t.Errorf("no-config run must be warning-free, got %v", out.Warnings)
	}
}

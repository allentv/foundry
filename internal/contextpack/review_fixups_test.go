package contextpack

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Tests for the adversarial-review fixes: slug traversal, related-work
// fail-soft, exact single-label omitted counts, credential-shaped base
// URLs, and section-level external failure coverage.

func TestBuildRejectsTraversalSlug(t *testing.T) {
	rec := &recorder{respond: func(c call) (string, error) {
		if c.name == "git" {
			// SlugFromRemoteURL keeps the last two segments → "../etc".
			return "https://github.com/acme/../../etc.git", nil
		}
		return "allen", nil
	}}
	_, err := Build(Deps{Capture: rec.capture},
		Options{Target: t.TempDir(), Issue: "1", Depth: DepthPack})
	if !errors.Is(err, ErrRepo) {
		t.Fatalf("traversal slug must refuse with ErrRepo, got %v", err)
	}
	// Preflight and the local git read are the only calls made.
	for _, c := range rec.calls {
		if c.name == "gh" && c.args[0] != "api" {
			t.Errorf("no content query may run before the refusal: %s", argsJoin(c))
		}
	}
}

func TestBuildValidSlugAccepted(t *testing.T) {
	for _, slug := range []string{"acme/repo", "a1/b_2.c", "Acme/repo"} {
		if !validSlug(slug) {
			t.Errorf("validSlug(%q) = false, want true", slug)
		}
	}
	for _, slug := range []string{"../etc", "a/../b", "a/b/c", "", "a/", "/b", "a b/c", `a\b`} {
		if validSlug(slug) {
			t.Errorf("validSlug(%q) = true, want false", slug)
		}
	}
}

func TestRelatedWorkFailureIsSoft(t *testing.T) {
	rec := &recorder{respond: func(c call) (string, error) {
		switch {
		case c.name == "git":
			return "https://github.com/acme/repo.git", nil
		case c.args[0] == "api" && c.args[1] == "user":
			return "allen", nil
		case c.args[0] == "issue" && c.args[1] == "view":
			return `{"title":"T","body":"B","labels":[{"name":"bug"}],"state":"OPEN"}`, nil
		case c.args[0] == "api" && c.args[1] == "graphql":
			return "", fmt.Errorf("gh api graphql: HTTP 403 rate limit exceeded")
		case c.args[0] == "api" && len(c.args) > 3 && c.args[3] == "search/issues":
			return "", fmt.Errorf("gh api search/issues: HTTP 403 rate limit exceeded")
		}
		return "", fmt.Errorf("unexpected: %s", argsJoin(c))
	}}
	out, err := Build(Deps{Capture: rec.capture, Getenv: func(string) string { return "" },
		ConfigRoot: t.TempDir()}, Options{Target: t.TempDir(), Issue: "3", Depth: DepthPack})
	if err != nil {
		t.Fatalf("a failed related-work query must not fail the pack, got %v", err)
	}
	if len(out.Warnings) == 0 || !strings.Contains(out.Warnings[0], "FOUNDRY: context: related work:") {
		t.Errorf("want a related-work warning, got %v", out.Warnings)
	}
	if !strings.Contains(out.Pack, "Nothing to surface: no linked, cross-referenced, or label-matched work.") {
		t.Errorf("related section must fall back to its empty state:\n%s", out.Pack)
	}
	if !strings.Contains(out.Footprint, "depth=pack") || !strings.Contains(out.Footprint, "related=0") {
		t.Errorf("footprint must still ship with related=0: %q", out.Footprint)
	}
}

func TestSearchOmittedExactSingleLabel(t *testing.T) {
	// The canonical spec scenario: ONE label, far more matches than the
	// cap. total_count is exact, so omitted must be total-limit = 15.
	rec := &recorder{respond: func(c call) (string, error) {
		switch {
		case c.name == "git":
			return "https://github.com/acme/repo.git", nil
		case c.args[0] == "api" && c.args[1] == "user":
			return "allen", nil
		case c.args[0] == "issue" && c.args[1] == "view":
			return `{"title":"T","body":"B","labels":[{"name":"bug"}],"state":"OPEN"}`, nil
		case c.args[0] == "api" && c.args[1] == "graphql":
			return `{"data":{"repository":{"issue":{"timelineItems":{"nodes":[]}}}}}`, nil
		case c.args[0] == "api" && len(c.args) > 3 && c.args[3] == "search/issues":
			q := ""
			for _, a := range c.args {
				if strings.HasPrefix(a, "q=") {
					q = a[2:]
				}
			}
			if strings.Contains(q, `label:"bug"`) && !strings.Contains(q, ",") {
				// single matched label — no comma-OR involved
			} else {
				t.Errorf("label qualifier should carry the issue's labels, got %q", q)
			}
			if strings.Contains(q, "is:issue") {
				return searchFixture("issue", 25, 10), nil
			}
			return `{"total_count":0,"items":[]}`, nil
		}
		return "", fmt.Errorf("unexpected: %s", argsJoin(c))
	}}
	out, err := Build(Deps{Capture: rec.capture, Getenv: func(string) string { return "" },
		ConfigRoot: t.TempDir()}, Options{Target: t.TempDir(), Issue: "5", Depth: DepthPack})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := "- omitted: 15 label-matched items beyond the cap of 10"
	if !strings.Contains(out.Pack, want) {
		t.Errorf("pack missing exact single-label omission %q:\n%s", want, out.Pack)
	}
	if !strings.Contains(out.Footprint, "related=10") {
		t.Errorf("footprint should count the 10 kept items: %q", out.Footprint)
	}
}

func TestLoadSourcesRejectsEmbeddedCredentials(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, root+"/acme")
	mustWrite(t, root+"/acme/repo",
		"jira.base=https://alice:s3cret@acme.atlassian.net\n")
	_, warns, err := loadSources(Deps{ConfigRoot: root, Getenv: func(string) string { return "" }},
		"acme/repo")
	if err == nil || !strings.Contains(err.Error(), "must not embed credentials") {
		t.Fatalf("base URL with userinfo must be rejected, got err=%v warns=%v", err, warns)
	}
}

func TestExternalReferencesUnreachableIsSectionLevelSoft(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, root+"/acme")
	mustWrite(t, root+"/acme/repo",
		"jira.base=https://jira.example.com\njira.token_env=TOK\n")
	deps := Deps{
		ConfigRoot: root,
		Getenv:     func(k string) string { return "tok-value" },
		Do: func(req *http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("Get \"https://jira.example.com/…\": connection refused")
		},
	}
	body := "work: https://jira.example.com/browse/OPS-9"
	sec, warns := externalReferences(deps, "1", body, "acme/repo")
	if sec == nil {
		t.Fatal("configured source that fails must keep the section (empty state)")
	}
	if !strings.Contains(sec.body, "Nothing to surface: every configured reference failed") {
		t.Errorf("section missing empty state: %q", sec.body)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "FOUNDRY: context: jira OPS-9: unreachable") {
		t.Errorf("want one unreachable warning naming source, got %v", warns)
	}
	if strings.Contains(strings.Join(warns, "\n"), "tok-value") {
		t.Error("token leaked into a warning")
	}
}

func TestExternalNotFoundNamesStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	l := extLink{kind: "jira", base: srv.URL, id: "OPS-404", tok: "t"}
	_, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("404 must surface as HTTP 404, got %v", err)
	}
}

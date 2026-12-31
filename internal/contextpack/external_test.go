package contextpack

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// extConfigRoot writes a per-target config file for slug acme/repo and
// returns the config root holding it.
func extConfigRoot(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "acme"))
	mustWrite(t, filepath.Join(root, "acme", "repo"), content)
	return root
}

func TestDiscoverLinks(t *testing.T) {
	jira := source{kind: "jira", base: "https://jira.example.com"}
	conf := source{kind: "confluence", base: "https://wiki.example.com"}

	t.Run("jira browse link matched", func(t *testing.T) {
		body := "See https://jira.example.com/browse/OPS-12 for details."
		got := discoverLinks(body, []source{jira})
		if len(got) != 1 {
			t.Fatalf("discoverLinks: got %d links (%v), want 1", len(got), got)
		}
		if got[0].kind != "jira" || got[0].id != "OPS-12" {
			t.Errorf("link = {kind:%s id:%s}, want {kind:jira id:OPS-12}", got[0].kind, got[0].id)
		}
	})

	t.Run("confluence page link matched", func(t *testing.T) {
		body := "Runbook: https://wiki.example.com/wiki/spaces/X/pages/999/Runbook"
		got := discoverLinks(body, []source{conf})
		if len(got) != 1 {
			t.Fatalf("discoverLinks: got %d links (%v), want 1", len(got), got)
		}
		if got[0].kind != "confluence" || got[0].id != "999" {
			t.Errorf("link = {kind:%s id:%s}, want {kind:confluence id:999}", got[0].kind, got[0].id)
		}
	})

	t.Run("unconfigured host ignored", func(t *testing.T) {
		body := "https://evil.example.com/browse/EVIL-1 and https://jira.example.com/browse/OPS-12"
		got := discoverLinks(body, []source{jira})
		if len(got) != 1 {
			t.Fatalf("discoverLinks: got %d links (%v), want only the configured-host one", len(got), got)
		}
		if got[0].id != "OPS-12" {
			t.Errorf("link id = %q, want OPS-12", got[0].id)
		}
	})

	t.Run("duplicate links deduped", func(t *testing.T) {
		body := "https://jira.example.com/browse/OPS-12 and again " +
			"https://jira.example.com/browse/OPS-12 plus https://jira.example.com/browse/OPS-12?src=mail"
		got := discoverLinks(body, []source{jira})
		if len(got) != 1 {
			t.Fatalf("discoverLinks: got %d links (%v), want 1 after dedupe", len(got), got)
		}
	})

	t.Run("capped at maxExternalLinks", func(t *testing.T) {
		var parts []string
		for i := range 6 {
			parts = append(parts, fmt.Sprintf("https://jira.example.com/browse/OPS-%d", i+1))
		}
		got := discoverLinks(strings.Join(parts, " "), []source{jira})
		if len(got) != maxExternalLinks {
			t.Fatalf("discoverLinks: got %d links, want cap of %d", len(got), maxExternalLinks)
		}
		for i, l := range got {
			want := fmt.Sprintf("OPS-%d", i+1)
			if l.id != want {
				t.Errorf("link[%d] id = %q, want %q (order of appearance)", i, l.id, want)
			}
		}
	})
}

func TestFetchLinkTextJIRAPlainDescription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/3/issue/OPS-1" {
			t.Errorf("request path = %q, want /rest/api/3/issue/OPS-1", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"summary":"Fix","status":{"name":"Done"},"description":"the long description"}`)
	}))
	defer srv.Close()

	l := extLink{kind: "jira", base: srv.URL, id: "OPS-1"}
	text, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
	if err != nil {
		t.Fatalf("fetchLinkText: %v", err)
	}
	for _, want := range []string{"Fix [Done]", "the long description"} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q missing %q", text, want)
		}
	}
}

func TestFetchLinkTextJIRAADFDescription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"summary":"Deploy","status":{"name":"In Progress"},`+
			`"description":{"type":"doc","content":[`+
			`{"type":"paragraph","content":[`+
			`{"type":"text","text":"Roll the canary."},`+
			`{"type":"text","text":"Watch the dash."}]},`+
			`{"type":"paragraph","content":[{"type":"text","text":"Then announce."}]}]}}`)
	}))
	defer srv.Close()

	l := extLink{kind: "jira", base: srv.URL, id: "OPS-2"}
	text, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
	if err != nil {
		t.Fatalf("fetchLinkText: %v", err)
	}
	for _, want := range []string{"Deploy [In Progress]", "Roll the canary.", "Watch the dash.", "Then announce."} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q missing flattened ADF node %q", text, want)
		}
	}
}

func TestFetchLinkTextConfluenceHTMLBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/content/999" {
			t.Errorf("request path = %q, want /rest/api/content/999", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		const entity = "&" + "amp;" // built at runtime; the fixture carries an HTML entity
		_, _ = fmt.Fprint(w, `{"title":"Runbook","body":{"storage":{"value":`+
			`"<p>Hello <b>world</b></p><p>A `+entity+` B</p>"}}}`)
	}))
	defer srv.Close()

	l := extLink{kind: "confluence", base: srv.URL, id: "999"}
	text, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
	if err != nil {
		t.Fatalf("fetchLinkText: %v", err)
	}
	for _, want := range []string{"Runbook", "Hello world", "A & B"} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q missing %q (tags stripped, entities unescaped)", text, want)
		}
	}
	for _, bad := range []string{"<p>", "<b>", "</b>", "amp;"} {
		if strings.Contains(text, bad) {
			t.Errorf("text %q must not contain markup or raw entity %q", text, bad)
		}
	}
}

func TestFetchLinkTextForbiddenSingleAttempt(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer srv.Close()

	l := extLink{kind: "jira", base: srv.URL, id: "OPS-3"}
	_, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("error = %v, want one containing HTTP 403", err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("server saw %d requests, want exactly 1 (no retry)", n)
	}
}

func TestFetchLinkTextUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	base := srv.URL
	srv.Close() // nothing listens on base now

	l := extLink{kind: "jira", base: base, id: "OPS-4"}
	_, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
	if err == nil || !strings.Contains(err.Error(), "unreachable") {
		t.Fatalf("error = %v, want one containing unreachable", err)
	}
}

func TestFetchLinkTextMalformedBody(t *testing.T) {
	tests := []struct {
		kind string
		body string
	}{
		{"jira", "{not json"},
		{"confluence", "[1,2]"},
	}
	for _, tc := range tests {
		t.Run(tc.kind+" "+tc.body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			l := extLink{kind: tc.kind, base: srv.URL, id: "OPS-5"}
			_, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
			if err == nil || !strings.Contains(err.Error(), "malformed response") {
				t.Fatalf("error = %v, want one containing malformed response", err)
			}
		})
	}
}

func TestFetchLinkTextAuthorizationHeaders(t *testing.T) {
	gotAuth := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth <- r.Header.Get("Authorization")
		_, _ = fmt.Fprint(w, `{"summary":"Fix","status":{"name":"Done"},"description":"d"}`)
	}))
	defer srv.Close()

	tests := []struct {
		name string
		user string
		tok  string
		want string
	}{
		{"user and token use Basic", "alice@example.com", "tok-1",
			"Basic " + base64.StdEncoding.EncodeToString([]byte("alice@example.com:tok-1"))},
		{"token only uses Bearer", "", "tok-2", "Bearer tok-2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := extLink{kind: "jira", base: srv.URL, id: "OPS-6", user: tc.user, tok: tc.tok}
			if _, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l); err != nil {
				t.Fatalf("fetchLinkText: %v", err)
			}
			if got := <-gotAuth; got != tc.want {
				t.Errorf("Authorization = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFetchLinkTextCredentialHygiene(t *testing.T) {
	const sentinel = "SENTINEL-TOKEN-XYZ-987"

	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"summary":"Fix","status":{"name":"Done"},"description":"body text"}`)
	}))
	defer okSrv.Close()
	denySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer denySrv.Close()
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadBase := deadSrv.URL
	deadSrv.Close()

	t.Run("success text", func(t *testing.T) {
		l := extLink{kind: "jira", base: okSrv.URL, id: "OPS-7", user: "alice", tok: sentinel}
		text, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
		if err != nil {
			t.Fatalf("fetchLinkText: %v", err)
		}
		if strings.Contains(text, sentinel) {
			t.Errorf("returned text leaks the token: %q", text)
		}
	})
	t.Run("http error", func(t *testing.T) {
		l := extLink{kind: "jira", base: denySrv.URL, id: "OPS-7", user: "alice", tok: sentinel}
		_, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
		if err == nil {
			t.Fatal("want error from 403 response")
		}
		if strings.Contains(err.Error(), sentinel) {
			t.Errorf("error leaks the token: %q", err)
		}
	})
	t.Run("transport error", func(t *testing.T) {
		l := extLink{kind: "jira", base: deadBase, id: "OPS-7", user: "alice", tok: sentinel}
		_, err := fetchLinkText(Deps{Do: http.DefaultClient.Do}, l)
		if err == nil {
			t.Fatal("want error from unreachable server")
		}
		if strings.Contains(err.Error(), sentinel) {
			t.Errorf("error leaks the token: %q", err)
		}
	})
}

func TestCapText(t *testing.T) {
	short := "short text stays intact"
	if got := capText(short); got != short {
		t.Errorf("capText(%q) = %q, want unchanged", short, got)
	}

	marker := "\n…[truncated]"
	long := strings.Repeat("x", externalTextCap+500)
	got := capText(long)
	if !strings.HasSuffix(got, marker) {
		t.Fatalf("capText(long) must end with %q, got tail %q", marker, got[len(got)-20:])
	}
	kept := strings.TrimSuffix(got, marker)
	if n := len([]rune(kept)); n != externalTextCap {
		t.Errorf("capText kept %d runes, want %d", n, externalTextCap)
	}
}

func TestExternalReferencesUnconfigured(t *testing.T) {
	deps := Deps{
		ConfigRoot: t.TempDir(), // no acme/repo file
		Getenv:     func(string) string { return "" },
		Do: func(req *http.Request) (*http.Response, error) {
			t.Errorf("unconfigured pack must not fetch, called %s", req.URL)
			return nil, fmt.Errorf("unexpected fetch")
		},
	}
	body := "see https://jira.example.com/browse/OPS-12"
	sec, warns := externalReferences(deps, "12", body, "acme/repo")
	if sec != nil {
		t.Errorf("section = %+v, want nil when unconfigured", sec)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v, want none (unconfigured is silent)", warns)
	}
}

func TestExternalReferencesNoMatchingLinks(t *testing.T) {
	deps := Deps{
		ConfigRoot: extConfigRoot(t, "jira.base=https://jira.example.com\n"),
		Getenv:     func(string) string { return "" },
		Do: func(req *http.Request) (*http.Response, error) {
			t.Errorf("body without links must not fetch, called %s", req.URL)
			return nil, fmt.Errorf("unexpected fetch")
		},
	}
	sec, warns := externalReferences(deps, "12", "nothing external in this body", "acme/repo")
	if sec == nil {
		t.Fatal("section = nil, want the empty-state section when configured")
	}
	if sec.title != "External references" {
		t.Errorf("title = %q, want %q", sec.title, "External references")
	}
	if !strings.Contains(sec.body, "Nothing to surface") {
		t.Errorf("body %q missing the empty state", sec.body)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v, want none", warns)
	}
}

func TestExternalReferencesFetchFailureWarns(t *testing.T) {
	const sentinel = "SENTINEL-TOK-42"
	deps := Deps{
		ConfigRoot: extConfigRoot(t,
			"jira.base=https://jira.example.com\n"+
				"jira.user=alice@example.com\n"+
				"jira.token_env=JIRA_API_TOKEN\n"),
		Getenv: func(k string) string {
			if k == "JIRA_API_TOKEN" {
				return sentinel
			}
			return ""
		},
		Do: func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Body:       http.NoBody,
				Request:    req,
			}, nil
		},
	}
	body := "blocked on https://jira.example.com/browse/OPS-12"
	sec, warns := externalReferences(deps, "12", body, "acme/repo")
	if sec == nil {
		t.Fatal("section = nil, want the section kept on fetch failure")
	}
	if sec.title != "External references" {
		t.Errorf("title = %q, want %q", sec.title, "External references")
	}
	if !strings.Contains(sec.body, "Nothing to surface") {
		t.Errorf("body %q missing the empty state for the refused source", sec.body)
	}
	if len(warns) != 1 {
		t.Fatalf("warnings = %v, want exactly one", warns)
	}
	w := warns[0]
	if !strings.HasPrefix(w, "FOUNDRY: context:") {
		t.Errorf("warning %q must start with %q", w, "FOUNDRY: context:")
	}
	for _, want := range []string{"jira", "OPS-12", "HTTP 403"} {
		if !strings.Contains(w, want) {
			t.Errorf("warning %q missing %q", w, want)
		}
	}
	if strings.Contains(sec.body+w, sentinel) {
		t.Errorf("token sentinel leaked into output: body %q warning %q", sec.body, w)
	}
}

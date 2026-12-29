package board

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/journal"
)

// eventTarget builds a configured target whose sibling state dir is
// writable by tests, plus the no-op spawn recorder the read-only
// guarantee tests assert against.
func eventTarget(t *testing.T) Target {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "checkout")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return Target{Dir: dir, Repo: "acme/api"}
}

// noRecordSpawn fails the test if any spawn happens.
func noRecordSpawn(t *testing.T) SpawnFunc {
	return func(dir, logPath string, argv ...string) error {
		t.Errorf("events endpoint spawned %v (dir %s, log %s)", argv, dir, logPath)
		return nil
	}
}

// hashTree fingerprints every file under root for write detection.
func hashTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		if d.IsDir() {
			out[rel+"/"] = "dir"
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		out[rel] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

// getEvents issues the endpoint request against the fixture server.
func getEvents(s *server, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, eventsRoute+"?"+query, nil)
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, req)
	return rr
}

// TestEventsMethodGuarded: POST answers 405 with Allow: GET (the
// read-only shape fs already uses).
func TestEventsMethodGuarded(t *testing.T) {
	tgt := eventTarget(t)
	s := newServer([]Target{tgt}, nil, noRecordSpawn(t))
	req := httptest.NewRequest(http.MethodPost, eventsRoute, nil)
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", rr.Code)
	}
	if rr.Header().Get("Allow") != http.MethodGet {
		t.Errorf("want Allow: GET, got %q", rr.Header().Get("Allow"))
	}
}

// TestEventsMalformedParams: 400 ladder for bad repo/issue/child shapes.
func TestEventsMalformedParams(t *testing.T) {
	tgt := eventTarget(t)
	s := newServer([]Target{tgt}, nil, noRecordSpawn(t))
	cases := []string{
		"repo=&issue=42",
		"repo=noslash&issue=42",
		"repo=acme/api&issue=",
		"repo=acme/api&issue=abc",
		"repo=acme/api&issue=0",
		"repo=acme/api&issue=-3",
		"repo=acme/api&issue=42&children=broken",
		"repo=acme/api&issue=42&children=acme/api#x",
		"repo=acme/api&issue=42&children=noslash#1",
	}
	for _, q := range cases {
		if rr := getEvents(s, q); rr.Code != http.StatusBadRequest {
			t.Errorf("query %q: want 400, got %d (%s)", q, rr.Code, rr.Body.String())
		}
	}
}

// TestEventsUnknownTarget404: a repo outside the configured targets is
// 404 before any state is read — nothing is created anywhere.
func TestEventsUnknownTarget404(t *testing.T) {
	tgt := eventTarget(t)
	s := newServer([]Target{tgt}, nil, noRecordSpawn(t))

	for _, q := range []string{
		"repo=nope/other&issue=42",
		"repo=acme/api&issue=42&children=acme/other#1",
	} {
		rr := getEvents(s, q)
		if rr.Code != http.StatusNotFound {
			t.Errorf("query %q: want 404, got %d (%s)", q, rr.Code, rr.Body.String())
		}
	}
	if _, err := os.Stat(journal.StateDir(tgt.Dir)); !os.IsNotExist(err) {
		t.Error("404 path created state")
	}
}

// TestEventsProjectsJournal is the core contract: journal entries
// project to {ts, kind} only — payload text (argv, excerpts, log
// paths) never serializes; unknown kinds become "event"; and neither
// state nor spawn is touched.
func TestEventsProjectsJournal(t *testing.T) {
	tgt := eventTarget(t)
	state := journal.StateDir(tgt.Dir)
	l, err := journal.Open(state, "42")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("comment", "comment:https://x/1",
		map[string]any{"excerpt": "SECRET-EXCERPT"}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("label", "label:factory:ready::issue42",
		map[string]any{"argv": []string{"SECRET-ARGV", "/var/log/foundry/run.log"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("verdict", "verdict:5:APPROVED:t1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("something-new", "custom:1", map[string]any{"argv": []string{"SECRET2"}}); err != nil {
		t.Fatal(err)
	}

	before := hashTree(t, filepath.Dir(state))
	s := newServer([]Target{tgt}, nil, noRecordSpawn(t))
	rr := getEvents(s, "repo=acme/api&issue=42")
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, leak := range []string{"SECRET-EXCERPT", "SECRET-ARGV", "SECRET2", "/var/log/", "argv"} {
		if strings.Contains(body, leak) {
			t.Errorf("body leaked %q: %s", leak, body)
		}
	}
	var got wireEvents
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 4 {
		t.Fatalf("want 4 events, got %d", len(got.Events))
	}
	wantKinds := []string{"comment", "label", "verdict", "event"}
	for i, k := range wantKinds {
		if got.Events[i].Kind != k {
			t.Errorf("event %d kind = %q, want %q", i, got.Events[i].Kind, k)
		}
		if got.Events[i].TS == "" {
			t.Errorf("event %d has no ts", i)
		}
	}
	// Keys are exactly ts and kind — nothing else exists on the wire.
	var raw struct {
		Events []map[string]any `json:"events"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for i, ev := range raw.Events {
		if len(ev) != 2 || ev["ts"] == nil || ev["kind"] == nil {
			t.Errorf("event %d carries extra fields: %v", i, ev)
		}
	}

	if after := hashTree(t, filepath.Dir(state)); len(after) != len(before) {
		t.Errorf("handler created state files: %d -> %d", len(before), len(after))
	} else {
		for k, v := range before {
			if after[k] != v {
				t.Errorf("handler mutated %s", k)
			}
		}
	}
}

// TestEventsMergeChildrenAndCap: root plus child journals merge by
// timestamp, and the newest eventsCap entries survive the cap.
func TestEventsMergeChildrenAndCap(t *testing.T) {
	tgtA := eventTarget(t) // acme/api
	tgtB := Target{Dir: filepath.Join(t.TempDir(), "web"), Repo: "acme/web"}
	if err := os.MkdirAll(tgtB.Dir, 0o755); err != nil {
		t.Fatal(err)
	}

	rootLog, err := journal.Open(journal.StateDir(tgtA.Dir), "42")
	if err != nil {
		t.Fatal(err)
	}
	childLog, err := journal.Open(journal.StateDir(tgtB.Dir), "7")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= eventsCap-5; i++ {
		if _, err := rootLog.Append("comment", fmt.Sprintf("comment:r%d", i),
			map[string]any{"n": strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 10; i++ {
		if _, err := childLog.Append("label", fmt.Sprintf("label:l%d", i), nil); err != nil {
			t.Fatal(err)
		}
	}

	s := newServer([]Target{tgtA, tgtB}, nil, noRecordSpawn(t))
	rr := getEvents(s, "repo=acme/api&issue=42&children=acme/web#7")
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", rr.Code, rr.Body.String())
	}
	var got wireEvents
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != eventsCap {
		t.Fatalf("want %d events (capped), got %d", eventsCap, len(got.Events))
	}
	// The child's label events are newer, so they survive the cap and
	// the merged tail is child-side.
	labels := 0
	for _, e := range got.Events {
		if e.Kind == "label" {
			labels++
		}
	}
	if labels != 10 {
		t.Errorf("want all 10 child label events kept, got %d", labels)
	}
}

// TestEventsEmptyHistory: an issue with no journal answers 200 with []
// so the client can render "no recorded history" from absence.
func TestEventsEmptyHistory(t *testing.T) {
	tgt := eventTarget(t)
	s := newServer([]Target{tgt}, nil, noRecordSpawn(t))
	rr := getEvents(s, "repo=acme/api&issue=99")
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if body := rr.Body.String(); body != `{"events":[]}` {
		t.Errorf("want empty array payload, got %s", body)
	}
	if _, err := os.Stat(journal.StateDir(tgt.Dir)); !os.IsNotExist(err) {
		t.Error("empty-history read created state")
	}
}

package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/allentv/foundry/webui"
)

// fixtureStates builds literal TargetState values (zero I/O) covering all
// three spec shapes: a parked task of one, a multi-repo binding, and a
// fully merged task.
func fixtureStates() []TargetState {
	return []TargetState{
		{
			Repo: "acme/api",
			Issues: []Issue{
				{
					Number:    10,
					Title:     `Ship <script>alert(1)</script> checkout`,
					Body:      "Binds acme/web#22.",
					Labels:    []string{LabelFactory},
					State:     StateOpen,
					CreatedAt: "2026-12-20T00:00:00Z",
				},
				{
					Number:    7,
					Title:     "Waiting on a human",
					Labels:    []string{LabelFactory, LabelNeedsHuman},
					State:     StateOpen,
					Comments:  []string{"needs a human decision"},
					CreatedAt: "2026-12-22T00:00:00Z",
					ParkedAt:  "2026-12-24T00:00:00Z",
				},
				{
					Number:    3,
					Title:     "Merged feature",
					Labels:    []string{LabelFactory},
					State:     StateClosed,
					CreatedAt: "2026-12-19T00:00:00Z",
					ClosedAt:  "2026-12-01T00:00:00Z",
				},
			},
			PRs: []PullRequest{
				{
					Number:     5,
					Title:      "foundry: #3",
					Body:       "merged receipt",
					State:      StateMerged,
					CreatedAt:  "2026-11-30T00:00:00Z",
					MergedAt:   "2026-12-01T00:05:00Z",
					HeadBranch: IssueBranch(3),
					URL:        "https://github.com/acme/api/pull/5",
				},
			},
			Branches: []string{"main"},
		},
		{
			Repo: "acme/web",
			Issues: []Issue{
				{
					Number: 22,
					Title:  "Checkout step",
					Labels: []string{LabelFactory, LabelReady},
					State:  StateOpen,
				},
			},
			Branches: []string{"main"},
		},
	}
}

// keysOf returns a map's sorted key set for exact-shape assertions.
func keysOf(t *testing.T, v any) []string {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("value is %T, want object", v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func wantKeys(t *testing.T, where string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s keys = %v, want %v", where, got, want)
	}
}

// TestAPIBoardJSONShapeOrderAndEscaping is the task 3.1 httptest: exact
// wire keys, spec column order, deterministic task order, factory-only
// vocabulary, and HTML-escaped titles.
func TestAPIBoardJSONShapeOrderAndEscaping(t *testing.T) {
	targets := []Target{{Dir: "/src/api", Repo: "acme/api"}, {Dir: "/src/web", Repo: "acme/web"}}
	var gotTargets []Target
	s := newServer(targets, func(ts []Target) ([]TargetState, error) {
		gotTargets = ts
		return fixtureStates(), nil
	}, noSpawn)

	req := httptest.NewRequest(http.MethodGet, "/api/board", nil)
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rr.Code, rr.Body)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if !reflect.DeepEqual(gotTargets, targets) {
		t.Errorf("collector targets = %+v, want %+v", gotTargets, targets)
	}

	body := rr.Body.String()
	// Default encoding/json HTML escaping is required: titles are untrusted.
	if !strings.Contains(body, `\u003cscript\u003e`) {
		t.Errorf("escaped <script> missing from body: %s", body)
	}
	if strings.Contains(body, "<script>") {
		t.Errorf("raw <script> leaked into body: %s", body)
	}

	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantKeys(t, "board", keysOf(t, payload),
		[]string{"columns", "targets", "tasks"})

	// Additive targets key: the configured slugs, sorted (factory-ui:
	// "Screens know the configured targets").
	if targets, ok := payload["targets"].([]any); !ok {
		t.Errorf("targets = %T, want an array", payload["targets"])
	} else if want := []any{"acme/api", "acme/web"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("targets = %v, want %v", targets, want)
	}

	wantColumns := []string{"Parked", "Inbox", "Ready", "In progress", "In review", "Done"}
	rawColumns := anySlice(payload["columns"])
	columns := make([]string, 0, len(rawColumns))
	for _, c := range rawColumns {
		columns = append(columns, c.(string))
	}
	if !slices.Equal(columns, wantColumns) {
		t.Errorf("columns = %v, want %v", columns, wantColumns)
	}

	tasks := anySlice(payload["tasks"])
	if len(tasks) != 3 {
		t.Fatalf("tasks = %d, want 3 (%v)", len(tasks), tasks)
	}

	// Task order: column display order, then id.
	var ids []string
	for i, raw := range tasks {
		task, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("task %d is %T", i, raw)
		}
		wantKeys(t, "task", keysOf(t, task),
			[]string{"children", "column", "createdAt", "id", "progress", "title"})
		ids = append(ids, task["id"].(string))
	}
	wantIDs := []string{"acme/api#7", "acme/api#10", "acme/api#3"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Errorf("task order = %v, want %v", ids, wantIDs)
	}

	byID := map[string]map[string]any{}
	for _, raw := range tasks {
		task := raw.(map[string]any)
		byID[task["id"].(string)] = task
	}

	// Card age (F2): the root issue's createdAt rides every task.
	for id, want := range map[string]string{
		"acme/api#10": "2026-12-20T00:00:00Z",
		"acme/api#7":  "2026-12-22T00:00:00Z",
		"acme/api#3":  "2026-12-19T00:00:00Z",
	} {
		if got := byID[id]["createdAt"]; got != want {
			t.Errorf("task %s createdAt = %v, want %s", id, got, want)
		}
	}

	// Progress chips: k/m from the children's Done count.
	checkProgress(t, byID["acme/api#10"], 0, 2)
	checkProgress(t, byID["acme/api#7"], 0, 1)
	checkProgress(t, byID["acme/api#3"], 1, 1)
	if col := byID["acme/api#10"]["column"]; col != "Inbox" {
		t.Errorf("multi-repo task column = %v, want Inbox (weakest child)", col)
	}

	// Drawer rows: every key present, park reasons and receipt shaped.
	children := anySlice(byID["acme/api#10"]["children"])
	if len(children) != 2 {
		t.Fatalf("children = %d, want 2 (%v)", len(children), children)
	}
	childByID := map[string]map[string]any{}
	for _, raw := range children {
		child := raw.(map[string]any)
		wantKeys(t, "child", keysOf(t, child),
			[]string{"column", "id", "labels", "parkReasons", "prUrl", "receipt", "repo", "title"})
		childByID[child["id"].(string)] = child
	}
	if c := childByID["#22"]; c == nil {
		t.Fatal("child #22 missing")
	} else if c["repo"] != "acme/web" || c["column"] != "Ready" {
		t.Errorf("child #22 = repo %v column %v", c["repo"], c["column"])
	}
	// Wire additions (design #8): queue/verdict labels, linked-PR URL.
	if labels := childByID["#22"]["labels"]; !reflect.DeepEqual(labels, []any{"factory:ready"}) {
		t.Errorf("child #22 labels = %v, want [factory:ready]", labels)
	}
	if childByID["#22"]["prUrl"] != "" {
		t.Errorf("child #22 prUrl = %v, want empty (no linked PR)", childByID["#22"]["prUrl"])
	}
	if c := childByID["#10"]; c == nil {
		t.Fatal("child #10 missing")
	} else if reasons, ok := c["parkReasons"].([]any); !ok || len(reasons) != 0 {
		t.Errorf("unparked child parkReasons = %v, want empty array", c["parkReasons"])
	}

	parked := childByIDOf(t, byID["acme/api#7"], "#7")
	// Additive age stamps (F34/F86) are omitempty; every other key stays
	// always-present.
	wantKeys(t, "parked child", keysOf(t, parked),
		[]string{"column", "id", "labels", "parkReasons", "parkedAt", "prUrl", "receipt", "repo", "title"})
	reasons, ok := parked["parkReasons"].([]any)
	if !ok || !reflect.DeepEqual(reasons, []any{"needs a human decision"}) {
		t.Errorf("parked child parkReasons = %v", parked["parkReasons"])
	}
	if labels := parked["labels"]; !reflect.DeepEqual(labels, []any{"factory:needs-human"}) {
		t.Errorf("parked child labels = %v, want [factory:needs-human]", labels)
	}
	if parked["parkedAt"] != "2026-12-24T00:00:00Z" {
		t.Errorf("parked child parkedAt = %v, want the newest park-reason time", parked["parkedAt"])
	}
	merged := childByIDOf(t, byID["acme/api#3"], "#3")
	wantKeys(t, "merged child", keysOf(t, merged),
		[]string{"column", "id", "labels", "mergedAt", "parkReasons", "prOpenedAt", "prUrl", "receipt", "repo", "title"})
	if receipt := merged["receipt"]; receipt != "merged receipt" {
		t.Errorf("done child receipt = %v, want merged receipt", receipt)
	}
	if prURL := merged["prUrl"]; prURL != "https://github.com/acme/api/pull/5" {
		t.Errorf("done child prUrl = %v, want the linked PR URL", prURL)
	}
	if merged["prOpenedAt"] != "2026-11-30T00:00:00Z" {
		t.Errorf("done child prOpenedAt = %v, want the PR's createdAt", merged["prOpenedAt"])
	}
	if merged["mergedAt"] != "2026-12-01T00:05:00Z" {
		t.Errorf("done child mergedAt = %v, want the PR's mergedAt", merged["mergedAt"])
	}
}

// TestAPIBoardCollectorError surfaces a collection failure as a server
// error rather than a partial board.
func TestAPIBoardCollectorError(t *testing.T) {
	s := newServer(nil, func([]Target) ([]TargetState, error) {
		return nil, errCollect
	}, noSpawn)
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/board", nil))
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), errCollect.Error()) {
		t.Errorf("body = %q, want the collector error", rr.Body)
	}
}

// TestIndexServesEmbeddedUI: / and /index.html serve the embedded
// dist/index.html with an HTML content type.
func TestIndexServesEmbeddedUI(t *testing.T) {
	want, err := fs.ReadFile(webui.Dist, "dist/index.html")
	if err != nil {
		t.Fatalf("embedded dist/index.html: %v", err)
	}
	s := newServer(nil, nil, noSpawn)
	for _, path := range []string{"/", "/index.html"} {
		rr := httptest.NewRecorder()
		s.handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", path, rr.Code)
		}
		if ct := rr.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", path, ct)
		}
		if !bytes.Equal(rr.Body.Bytes(), want) {
			t.Errorf("GET %s body != embedded dist/index.html", path)
		}
	}
}

// TestEmittedAssetServesNonHTMLType: an emitted hashed asset from the
// committed dist tree resolves 200 with its own content type, not HTML.
func TestEmittedAssetServesNonHTMLType(t *testing.T) {
	entries, err := fs.ReadDir(webui.Dist, "dist/assets")
	if err != nil {
		t.Fatalf("embedded dist/assets: %v", err)
	}
	var name string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".js") {
			name = e.Name()
			break
		}
	}
	if name == "" {
		t.Fatal("no emitted .js asset in dist/assets; run pnpm build and commit webui/dist")
	}
	if !strings.Contains(name, "-") {
		t.Errorf("asset %q is not hash-named", name)
	}

	s := newServer(nil, nil, noSpawn)
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/assets/"+name, nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /assets/%s status = %d, want 200", name, rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if strings.HasPrefix(ct, "text/html") {
		t.Errorf("asset Content-Type = %q, want a non-HTML type", ct)
	}
	if !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("asset Content-Type = %q, want text/javascript", ct)
	}
	if !bytes.Equal(rr.Body.Bytes(), mustReadAsset(t, name)) {
		t.Errorf("asset body != embedded file")
	}
}

// mustReadAsset reads an embedded dist/assets file for body comparison.
func mustReadAsset(t *testing.T, name string) []byte {
	t.Helper()
	body, err := fs.ReadFile(webui.Dist, "dist/assets/"+name)
	if err != nil {
		t.Fatalf("embedded asset %s: %v", name, err)
	}
	return body
}

// TestUnknownRouteIs404: no route beyond the two pinned ones.
func TestUnknownRouteIs404(t *testing.T) {
	s := newServer(nil, nil, noSpawn)
	for _, path := range []string{"/nope", "/api/board/extra", "/api/other", "/index.html/extra"} {
		rr := httptest.NewRecorder()
		s.handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, rr.Code)
		}
	}
}

// errCollect is the fixture collector failure.
var errCollect = errors.New("gh unavailable")

// noSpawn is the SpawnFunc for tests that never exercise the action
// routes: reaching it is a bug, not a fixture.
func noSpawn(dir, logPath string, argv ...string) error {
	return errors.New("board: unexpected spawn")
}

func checkProgress(t *testing.T, task map[string]any, wantDone, wantTotal int) {
	t.Helper()
	progress, ok := task["progress"].(map[string]any)
	if !ok {
		t.Fatalf("task %v progress = %T", task["id"], task["progress"])
	}
	wantKeys(t, "progress", keysOf(t, progress), []string{"done", "total"})
	if progress["done"] != float64(wantDone) || progress["total"] != float64(wantTotal) {
		t.Errorf("task %v progress = %v, want {%d %d}",
			task["id"], progress, wantDone, wantTotal)
	}
}

func childByIDOf(t *testing.T, task map[string]any, id string) map[string]any {
	t.Helper()
	for _, raw := range anySlice(task["children"]) {
		child := raw.(map[string]any)
		if child["id"] == id {
			return child
		}
	}
	t.Fatalf("child %s missing from task %v", id, task["id"])
	return nil
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

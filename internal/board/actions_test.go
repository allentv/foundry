package board

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

// spawnRec records one call through the injected SpawnFunc.
type spawnRec struct {
	dir     string
	logPath string
	argv    []string
}

// newActionServer builds the handler around one configured target
// (acme/api at /src/api), a fixture collector, and a recording spawn
// seam — no real process is ever started. gh reads go through
// swapCapture's fake.
func newActionServer(t *testing.T, spawn SpawnFunc) (*server, *[]spawnRec) {
	t.Helper()
	recs := &[]spawnRec{}
	s := newServer(
		[]Target{{Dir: "/src/api", Repo: "acme/api"}},
		func([]Target) ([]TargetState, error) { return fixtureStates(), nil },
		func(dir, logPath string, argv ...string) error {
			*recs = append(*recs, spawnRec{dir, logPath, argv})
			if spawn != nil {
				return spawn(dir, logPath, argv...)
			}
			return nil
		},
	)
	return s, recs
}

// postAction sends one request to the actions route and returns the
// recorder.
func postAction(s *server, method, path, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, r)
	return rr
}

// decodeBody unmarshals a refusal/acceptance payload for key assertions.
func decodeBody(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal %q: %v", rr.Body.String(), err)
	}
	return payload
}

// wantNoSpawn asserts the seam was never reached.
func wantNoSpawn(t *testing.T, recs *[]spawnRec) {
	t.Helper()
	if len(*recs) != 0 {
		t.Errorf("spawn called %d times, want 0: %+v", len(*recs), *recs)
	}
}

// Spec: unknown verb → 404, nothing spawned.
func TestActionUnknownVerbIs404AndSpawnsNothing(t *testing.T) {
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, "/api/board/actions/park",
		`{"target":"acme/api#7"}`)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", rr.Code, rr.Body)
	}
	payload := decodeBody(t, rr)
	wantKeys(t, "404", keysOf(t, payload), []string{"error"})
	if reason, _ := payload["error"].(string); reason == "" {
		t.Error("404 error reason is empty")
	}
	wantNoSpawn(t, recs)
}

// Spec: malformed body → 400, nothing spawned (one case per shape).
func TestActionMalformedBodyIs400AndSpawnsNothing(t *testing.T) {
	s, recs := newActionServer(t, nil)
	for _, body := range []string{`not json`, `{}`, `{"target":""}`, `{"target":42}`} {
		rr := postAction(s, http.MethodPost, "/api/board/actions/requeue", body)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400; body %s", body, rr.Code, rr.Body)
			continue
		}
		payload := decodeBody(t, rr)
		wantKeys(t, "400", keysOf(t, payload), []string{"error"})
	}
	wantNoSpawn(t, recs)
}

// Spec: malformed or unconfigured target → 409, nothing spawned, and no
// gh read runs before the target is resolved.
func TestActionTargetRefusalsAre409AndSpawnNothing(t *testing.T) {
	for _, target := range []string{"garbage", "acme/api#0", "acme/api#99x", "acme/db#7"} {
		ghCalls := swapCapture(t, func(c call) (string, error) {
			t.Errorf("unexpected gh call before target refusal: %s %v", c.name, c.args)
			return "", nil
		})
		s, recs := newActionServer(t, nil)
		rr := postAction(s, http.MethodPost, "/api/board/actions/requeue",
			`{"target":"`+target+`"}`)
		if rr.Code != http.StatusConflict {
			t.Errorf("target %s: status = %d, want 409; body %s", target, rr.Code, rr.Body)
		}
		payload := decodeBody(t, rr)
		wantKeys(t, "409", keysOf(t, payload), []string{"error"})
		if len(*ghCalls) != 0 {
			t.Errorf("target %s: %d gh calls, want 0", target, len(*ghCalls))
		}
		wantNoSpawn(t, recs)
	}
}

// Spec: back-pressure refuses synchronously — at or above stop-if (3) a
// requeue is a 409 naming back-pressure, carrying backlog and the
// review link, and nothing is spawned.
func TestActionBackPressureRefusesWithReviewLink(t *testing.T) {
	backlog := swapCapture(t, func(c call) (string, error) {
		want := "pr list --label factory:review --state open --json number"
		if got := strings.Join(c.args, " "); c.name != "gh" || c.dir != "/src/api" || got != want {
			t.Errorf("backlog read = %s %s %q, want gh %s %q",
				c.dir, c.name, got, "/src/api", want)
		}
		return `[{"number":1},{"number":2},{"number":3}]`, nil
	})
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, "/api/board/actions/requeue",
		`{"target":"acme/api#7"}`)
	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body %s", rr.Code, rr.Body)
	}
	if len(*backlog) != 1 {
		t.Errorf("gh calls = %d, want exactly 1", len(*backlog))
	}
	payload := decodeBody(t, rr)
	wantKeys(t, "back-pressure 409", keysOf(t, payload),
		[]string{"backlog", "error", "reviewUrl"})
	if payload["backlog"] != float64(stopIfDefault) {
		t.Errorf("backlog = %v, want %d", payload["backlog"], stopIfDefault)
	}
	if !strings.Contains(payload["error"].(string), "back-pressure") {
		t.Errorf("error = %q, want it to name back-pressure", payload["error"])
	}
	if want := "https://github.com/acme/api/pulls?q=is%3Aopen+label%3Afactory%3Areview"; payload["reviewUrl"] != want {
		t.Errorf("reviewUrl = %v, want %q", payload["reviewUrl"], want)
	}
	wantNoSpawn(t, recs)
}

// Boundary: one below stop-if is accepted (and the read still happens
// exactly once for requeue).
func TestActionBacklogBelowStopIfIsAccepted(t *testing.T) {
	swapCapture(t, func(c call) (string, error) {
		return `[{"number":1},{"number":2}]`, nil
	})
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, "/api/board/actions/requeue",
		`{"target":"acme/api#7"}`)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body %s", rr.Code, rr.Body)
	}
	if len(*recs) != 1 {
		t.Errorf("spawn calls = %d, want 1", len(*recs))
	}
}

// Spec: a gh failure during the pre-flight is a refusal, never a spawn.
func TestActionBacklogReadFailureSpawnsNothing(t *testing.T) {
	swapCapture(t, func(c call) (string, error) {
		return "", errCollect
	})
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, "/api/board/actions/requeue",
		`{"target":"acme/api#7"}`)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500; body %s", rr.Code, rr.Body)
	}
	wantNoSpawn(t, recs)
}

// Spec + task 1.1: an accepted action responds 202 with exactly
// {started, command, log} and spawns the CLI detached with the exact
// argv implement <dir> <n>.
func TestActionAcceptedRequeueSpawnsExactArgv(t *testing.T) {
	swapCapture(t, func(c call) (string, error) { return `[]`, nil })
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, "/api/board/actions/requeue",
		`{"target":"acme/api#7"}`)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body %s", rr.Code, rr.Body)
	}
	payload := decodeBody(t, rr)
	wantKeys(t, "202", keysOf(t, payload), []string{"command", "log", "started"})
	if payload["started"] != true {
		t.Errorf("started = %v, want true", payload["started"])
	}
	if want := "allentv-foundry implement /src/api 7"; payload["command"] != want {
		t.Errorf("command = %v, want %q", payload["command"], want)
	}
	logPath, _ := payload["log"].(string)
	if !strings.HasPrefix(logPath, os.TempDir()+string(os.PathSeparator)) ||
		!strings.HasSuffix(logPath, ".log") || logPath == "" {
		t.Errorf("log = %q, want a file under %s", logPath, os.TempDir())
	}
	if len(*recs) != 1 {
		t.Fatalf("spawn calls = %d, want 1", len(*recs))
	}
	got := (*recs)[0]
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	wantArgv := []string{exe, "implement", "/src/api", "7"}
	if !reflect.DeepEqual(got.argv, wantArgv) {
		t.Errorf("argv = %q, want %q", got.argv, wantArgv)
	}
	if got.dir != "/src/api" {
		t.Errorf("spawn dir = %q, want /src/api", got.dir)
	}
	if got.logPath != logPath {
		t.Errorf("spawn log = %q, want the 202 log %q", got.logPath, logPath)
	}
}

// Retriage maps to the triage entry point, takes the same shape, and
// skips the back-pressure read (triage has no stop-if gate in the CLI).
func TestActionAcceptedRetriageSkipsBackPressure(t *testing.T) {
	ghCalls := swapCapture(t, func(c call) (string, error) {
		t.Errorf("retriage must not read the review backlog: %s %v", c.name, c.args)
		return "[]", nil
	})
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, "/api/board/actions/retriage",
		`{"target":"acme/api#3"}`)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body %s", rr.Code, rr.Body)
	}
	payload := decodeBody(t, rr)
	if want := "allentv-foundry triage /src/api 3"; payload["command"] != want {
		t.Errorf("command = %v, want %q", payload["command"], want)
	}
	if len(*ghCalls) != 0 {
		t.Errorf("gh calls = %d, want 0", len(*ghCalls))
	}
	if len(*recs) != 1 {
		t.Fatalf("spawn calls = %d, want 1", len(*recs))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	wantArgv := []string{exe, "triage", "/src/api", "3"}
	if !reflect.DeepEqual((*recs)[0].argv, wantArgv) {
		t.Errorf("argv = %q, want %q", (*recs)[0].argv, wantArgv)
	}
}

// The action routes are POST-only; any other method is a 405 that
// spawns nothing.
func TestActionNonPostIs405(t *testing.T) {
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodGet, "/api/board/actions/requeue", "")
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rr.Code)
	}
	if allow := rr.Header().Get("Allow"); allow != http.MethodPost {
		t.Errorf("Allow = %q, want POST", allow)
	}
	wantNoSpawn(t, recs)
}

// A spawn that cannot start the process is surfaced as 500, never a
// phantom 202.
func TestActionSpawnFailureIs500(t *testing.T) {
	swapCapture(t, func(c call) (string, error) { return `[]`, nil })
	s, _ := newActionServer(t, func(dir, logPath string, argv ...string) error {
		return errCollect
	})
	rr := postAction(s, http.MethodPost, "/api/board/actions/requeue",
		`{"target":"acme/api#7"}`)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500; body %s", rr.Code, rr.Body)
	}
	payload := decodeBody(t, rr)
	wantKeys(t, "500", keysOf(t, payload), []string{"error"})
}

// The read routes stay exactly as they were beside the new subtree.
func TestBoardRouteUnaffectedByActions(t *testing.T) {
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodGet, "/api/board", "")
	if rr.Code != http.StatusOK {
		t.Errorf("GET /api/board status = %d, want 200", rr.Code)
	}
	wantNoSpawn(t, recs)
}

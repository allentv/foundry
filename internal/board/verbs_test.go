package board

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
)

// verbAccept is one accepted-path row of the verb table tests: the
// request body, the mode it must take, the pinned command line, and the
// argv (after the executable) the server must hand to the seam.
type verbAccept struct {
	name      string
	verb      string
	body      string
	sync      bool
	backPrep  bool // this row's ladder reads the review backlog once
	wantCmd   string
	wantArgv  []string
	issueForm bool // issue: the body file path is composed at request time
}

// issueFormBody is a complete issue request (all four sections present).
const issueFormBody = `{"target":"acme/api","title":"Add health endpoint",` +
	`"scope":"One outcome per sentence.","touches":"src/health.go",` +
	`"exitGate":"go test ./...","outOfScope":"No new dependencies"}`

// acceptCases is the table of every allowlist row's accepted request
// (task 1.2): detached rows answer 202 with their exact argv, sync rows
// answer 200 with the captured output.
func acceptCases() []verbAccept {
	return []verbAccept{
		{
			name: "requeue", verb: "requeue",
			body: `{"target":"acme/api#7"}`, backPrep: true,
			wantCmd:  "allentv-foundry implement /src/api 7",
			wantArgv: []string{"implement", "/src/api", "7"},
		},
		{
			name: "retriage", verb: "retriage",
			body:     `{"target":"acme/api#3"}`,
			wantCmd:  "allentv-foundry triage /src/api 3",
			wantArgv: []string{"triage", "/src/api", "3"},
		},
		{
			name: "triage", verb: "triage",
			body:     `{"target":"acme/api#5"}`,
			wantCmd:  "allentv-foundry triage /src/api 5",
			wantArgv: []string{"triage", "/src/api", "5"},
		},
		{
			name: "implement", verb: "implement",
			body: `{"target":"acme/api#7"}`, backPrep: true,
			wantCmd:  "allentv-foundry implement /src/api 7",
			wantArgv: []string{"implement", "/src/api", "7"},
		},
		{
			name: "implement dry", verb: "implement",
			body: `{"target":"acme/api#7","dry":true}`, sync: true, backPrep: true,
			wantCmd:  "allentv-foundry implement /src/api 7 --dry",
			wantArgv: []string{"implement", "/src/api", "7", "--dry"},
		},
		{
			name: "review", verb: "review",
			body:     `{"target":"acme/api#9"}`,
			wantCmd:  "allentv-foundry review /src/api 9",
			wantArgv: []string{"review", "/src/api", "9"},
		},
		{
			name: "issue", verb: "issue",
			body: issueFormBody, issueForm: true,
			wantCmd: `allentv-foundry issue /src/api "Add health endpoint" --body-file `,
		},
		{
			name: "report", verb: "report",
			body: `{"target":"acme/api"}`, sync: true,
			wantCmd:  "allentv-foundry report /src/api",
			wantArgv: []string{"report", "/src/api"},
		},
		{
			name: "doctor", verb: "doctor",
			body: `{}`, sync: true,
			wantCmd:  "allentv-foundry doctor",
			wantArgv: []string{"doctor"},
		},
		{
			name: "upgrade", verb: "upgrade",
			body:     `{}`,
			wantCmd:  "allentv-foundry upgrade",
			wantArgv: []string{"upgrade"},
		},
		{
			name: "version", verb: "version",
			body:     `{}`,
			sync:     true,
			wantCmd:  "allentv-foundry version",
			wantArgv: []string{"version"},
		},
	}
}

// TestVerbTableAcceptedPaths is the task 1.2 table-driven acceptance
// test: every row answers with its pinned wire shape, spawns (detached)
// or captures (sync) exactly its own CLI entry point, and enforces its
// back-pressure rung exactly once — and only where declared.
func TestVerbTableAcceptedPaths(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	var ghCalls int
	swapCapture(t, func(c call) (string, error) {
		switch c.name {
		case "gh":
			ghCalls++
			return `[]`, nil
		case exe:
			return "sync output", nil
		default:
			t.Errorf("unexpected capture: %s %v", c.name, c.args)
			return "", nil
		}
	})

	for _, tc := range acceptCases() {
		t.Run(tc.name, func(t *testing.T) {
			ghCalls = 0
			s, recs := newActionServer(t, nil)
			rr := postAction(s, http.MethodPost, actionRoute+tc.verb, tc.body)

			if tc.sync {
				if rr.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200; body %s", rr.Code, rr.Body)
				}
				payload := decodeBody(t, rr)
				wantKeys(t, "200", keysOf(t, payload), []string{"command", "output", "started"})
				if payload["started"] != true {
					t.Errorf("started = %v, want true", payload["started"])
				}
				if payload["output"] != "sync output" {
					t.Errorf("output = %v, want the captured CLI output", payload["output"])
				}
				if payload["command"] != tc.wantCmd {
					t.Errorf("command = %v, want %q", payload["command"], tc.wantCmd)
				}
				if len(*recs) != 0 {
					t.Errorf("sync verb spawned %d processes, want 0: %+v", len(*recs), *recs)
				}
			} else {
				if rr.Code != http.StatusAccepted {
					t.Fatalf("status = %d, want 202; body %s", rr.Code, rr.Body)
				}
				payload := decodeBody(t, rr)
				wantKeys(t, "202", keysOf(t, payload), []string{"command", "log", "started"})
				if payload["started"] != true {
					t.Errorf("started = %v, want true", payload["started"])
				}
				if len(*recs) != 1 {
					t.Fatalf("spawn calls = %d, want 1", len(*recs))
				}
				got := (*recs)[0]
				if tc.issueForm {
					// The composed body path is generated per request:
					// pin the command prefix and the temp-dir location.
					cmd, _ := payload["command"].(string)
					if !strings.HasPrefix(cmd, tc.wantCmd) {
						t.Errorf("command = %q, want prefix %q", cmd, tc.wantCmd)
					} else if body := strings.TrimPrefix(cmd, tc.wantCmd); !strings.HasPrefix(body, os.TempDir()+string(os.PathSeparator)) {
						t.Errorf("body file = %q, want a path under %s", body, os.TempDir())
					}
					wantFormArgv := []string{"issue", "/src/api", "Add health endpoint", "--body-file"}
					if len(got.argv) != 6 || !equalStringSlices(got.argv[1:5], wantFormArgv) {
						t.Errorf("argv = %q, want %q + a body path", got.argv[1:], wantFormArgv)
					}
				} else {
					if payload["command"] != tc.wantCmd {
						t.Errorf("command = %v, want %q", payload["command"], tc.wantCmd)
					}
					if !equalStringSlices(got.argv[1:], tc.wantArgv) {
						t.Errorf("argv = %q, want %q", got.argv[1:], tc.wantArgv)
					}
				}
				if got.dir != "/src/api" && tc.verb != "upgrade" {
					t.Errorf("spawn dir = %q, want /src/api", got.dir)
				}
				if got.argv[0] != exe {
					t.Errorf("argv[0] = %q, want the foundry executable", got.argv[0])
				}
				logPath, _ := payload["log"].(string)
				if !strings.HasPrefix(logPath, os.TempDir()+string(os.PathSeparator)) ||
					!strings.HasSuffix(logPath, ".log") {
					t.Errorf("log = %q, want a file under %s", logPath, os.TempDir())
				}
				if got.logPath != logPath {
					t.Errorf("spawn log = %q, want the 202 log %q", got.logPath, logPath)
				}
			}

			// The back-pressure rung reads the backlog exactly once for
			// the rows that declare it, and never for the others.
			wantGH := 0
			if tc.backPrep {
				wantGH = 1
			}
			if ghCalls != wantGH {
				t.Errorf("backlog reads = %d, want %d", ghCalls, wantGH)
			}
		})
	}
}

// TestSyncFailureCarriesDiagnosis is the P0 contract (F112, spec:
// "A failed sync run answers with its diagnosis"): a sync verb that
// exits non-zero with its diagnosis on stdout answers 200 carrying that
// output — the screen renders FAIL rows instead of a generic 500.
func TestSyncFailureCarriesDiagnosis(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	const diagnosis = "FAIL : omp on PATH\n       fix: curl -fsSL https://omp.sh/install | sh"
	swapCapture(t, func(c call) (string, error) {
		switch c.name {
		case "gh":
			return `[]`, nil
		case exe:
			return diagnosis, errors.New(c.name + " doctor: exit 1")
		default:
			t.Errorf("unexpected capture: %s %v", c.name, c.args)
			return "", nil
		}
	})

	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, actionRoute+"doctor", `{}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 carrying the diagnosis; body %s", rr.Code, rr.Body)
	}
	payload := decodeBody(t, rr)
	if payload["output"] != diagnosis {
		t.Errorf("output = %q, want the captured diagnosis", payload["output"])
	}
	if len(*recs) != 0 {
		t.Errorf("sync verb spawned %d processes, want 0", len(*recs))
	}
}

// TestSyncRunFailureIs500 pins the other half: a sync run that produced
// nothing (exec failure) is still a 500, never a fake diagnosis.
func TestSyncRunFailureIs500(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	swapCapture(t, func(c call) (string, error) {
		switch c.name {
		case "gh":
			return `[]`, nil
		case exe:
			return "", errors.New(c.name + ": exec: no such file or directory")
		default:
			t.Errorf("unexpected capture: %s %v", c.name, c.args)
			return "", nil
		}
	})

	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, actionRoute+"doctor", `{}`)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 when nothing ran; body %s", rr.Code, rr.Body)
	}
	if len(*recs) != 0 {
		t.Errorf("sync verb spawned %d processes, want 0", len(*recs))
	}
}

// TestVerbTableIssueBodyComposesOutsideTarget pins issue's composed
// body file: under the OS temp dir (never inside a target), carrying
// the four form sections in order.
func TestVerbTableIssueBodyComposesOutsideTarget(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, actionRoute+"issue", issueFormBody)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body %s", rr.Code, rr.Body)
	}
	if len(*recs) != 1 {
		t.Fatalf("spawn calls = %d, want 1", len(*recs))
	}
	argv := (*recs)[0].argv
	if len(argv) != 6 || argv[1] != "issue" || argv[2] != "/src/api" ||
		argv[3] != "Add health endpoint" || argv[4] != "--body-file" {
		t.Fatalf("argv = %q, want issue <dir> <title> --body-file <tmp>", argv[1:])
	}
	if argv[0] != exe {
		t.Errorf("argv[0] = %q, want the foundry executable", argv[0])
	}
	bodyPath := argv[5]
	if !strings.HasPrefix(bodyPath, os.TempDir()+string(os.PathSeparator)) {
		t.Errorf("body file = %q, want it under the OS temp dir, outside every target", bodyPath)
	}
	raw, err := os.ReadFile(bodyPath)
	if err != nil {
		t.Fatalf("read composed body: %v", err)
	}
	want := "## Scope\n\nOne outcome per sentence.\n\n" +
		"## Touches\n\nsrc/health.go\n\n" +
		"## Exit gate\n\ngo test ./...\n\n" +
		"## Out of scope\n\nNo new dependencies\n"
	if string(raw) != want {
		t.Errorf("composed body = %q, want %q", string(raw), want)
	}
	payload := decodeBody(t, rr)
	wantCmd := `allentv-foundry issue /src/api "Add health endpoint" --body-file ` + bodyPath
	if payload["command"] != wantCmd {
		t.Errorf("command = %v, want %q", payload["command"], wantCmd)
	}
}

// TestVerbTableRefusalLadders is the task 1.2 refusal matrix: each row's
// 400 (malformed body / missing form field), 404 (unknown verb), and
// 409 (malformed or unconfigured target, back-pressure) paths answer
// with the pinned key set and spawn nothing.
func TestVerbTableRefusalLadders(t *testing.T) {
	// One backlog fixture serves every case: three open reviews trips
	// the rows with the stop-if rung and is never read by the others.
	swapCapture(t, func(c call) (string, error) {
		if c.name == "gh" {
			return `[{"number":1},{"number":2},{"number":3}]`, nil
		}
		return "sync output", nil
	})

	issueNoTitle := `{"target":"acme/api","scope":"S","touches":"T","exitGate":"E","outOfScope":"O"}`
	issueNoScope := `{"target":"acme/api","title":"T","scope":"","touches":"T","exitGate":"E","outOfScope":"O"}`

	cases := []struct {
		name     string
		verb     string
		body     string
		want     int
		wantKeys []string
	}{
		// 400 — malformed bodies.
		{"requeue not json", "requeue", `not json`, 400, []string{"error"}},
		{"implement wrong type", "implement", `{"target":42}`, 400, []string{"error"}},
		{"retriage empty target", "retriage", `{"target":""}`, 400, []string{"error"}},
		{"triage no target", "triage", `{}`, 400, []string{"error"}},
		{"review not json", "review", `not json`, 400, []string{"error"}},
		{"issue not json", "issue", `not json`, 400, []string{"error"}},
		{"issue no target", "issue", `{}`, 400, []string{"error"}},
		{"issue missing title", "issue", issueNoTitle, 400, []string{"error"}},
		{"issue empty section", "issue", issueNoScope, 400, []string{"error"}},
		{"report not json", "report", `not json`, 400, []string{"error"}},
		{"report no target", "report", `{}`, 400, []string{"error"}},
		{"doctor not json", "doctor", `not json`, 400, []string{"error"}},
		{"upgrade not an object", "upgrade", `[1]`, 400, []string{"error"}},

		// 404 — outside the allowlist table.
		{"unknown verb", "exec", `{"target":"acme/api#7"}`, 404, []string{"error"}},

		// 409 — malformed or unconfigured targets, back-pressure.
		{"requeue malformed target", "requeue", `{"target":"badtarget"}`, 409, []string{"error"}},
		{"implement unconfigured", "implement", `{"target":"nobody/nothing#7"}`, 409, []string{"error"}},
		{"triage malformed target", "triage", `{"target":"acme/api#0"}`, 409, []string{"error"}},
		{"retriage unconfigured", "retriage", `{"target":"nobody/nothing#3"}`, 409, []string{"error"}},
		{"review missing number", "review", `{"target":"acme/api"}`, 409, []string{"error"}},
		{"issue with issue-ref", "issue",
			`{"target":"acme/api#7","title":"T","scope":"S","touches":"T","exitGate":"E","outOfScope":"O"}`,
			409, []string{"error"}},
		{"issue unconfigured", "issue",
			`{"target":"nobody/nothing","title":"T","scope":"S","touches":"T","exitGate":"E","outOfScope":"O"}`,
			409, []string{"error"}},
		{"report with issue-ref", "report", `{"target":"acme/api#7"}`, 409, []string{"error"}},
		{"report unconfigured", "report", `{"target":"nobody/nothing"}`, 409, []string{"error"}},
		{"implement back-pressure", "implement", `{"target":"acme/api#7"}`, 409,
			[]string{"backlog", "error", "reviewUrl"}},
		{"dry back-pressure", "implement", `{"target":"acme/api#7","dry":true}`, 409,
			[]string{"backlog", "error", "reviewUrl"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, recs := newActionServer(t, nil)
			rr := postAction(s, http.MethodPost, actionRoute+tc.verb, tc.body)
			if rr.Code != tc.want {
				t.Errorf("status = %d, want %d; body %s", rr.Code, tc.want, rr.Body)
			}
			payload := decodeBody(t, rr)
			wantKeys(t, tc.name, keysOf(t, payload), tc.wantKeys)
			if reason, _ := payload["error"].(string); tc.want != 202 && reason == "" {
				t.Errorf("error = %q, want a non-empty refusal reason", reason)
			}
			wantNoSpawn(t, recs)
		})
	}
}

// TestActionSyncRunFailureIs500: a sync verb whose entry point fails is
// a server error carrying the reason — never a phantom 200 and never a
// detached spawn.
func TestActionSyncRunFailureIs500(t *testing.T) {
	swapCapture(t, func(c call) (string, error) {
		if c.name == "gh" {
			return `[]`, nil
		}
		return "", errors.New("dagu not on PATH")
	})
	s, recs := newActionServer(t, nil)
	rr := postAction(s, http.MethodPost, actionRoute+"doctor", `{}`)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500; body %s", rr.Code, rr.Body)
	}
	payload := decodeBody(t, rr)
	wantKeys(t, "500", keysOf(t, payload), []string{"error"})
	wantNoSpawn(t, recs)
}

// TestActionUnknownVerbsStayOutsideTheTable pins task 1.3: any path
// under the action route the table does not name is 404, on any
// method, and no process is spawned — no row, no spawn.
func TestActionUnknownVerbsStayOutsideTheTable(t *testing.T) {
	s, recs := newActionServer(t, nil)
	for _, tc := range []struct {
		method string
		verb   string
	}{
		{http.MethodPost, ""},
		{http.MethodPost, "exec"},
		{http.MethodPost, "delete"},
		{http.MethodPost, "REQUEUE"},
		{http.MethodPost, "requeue-all"},
		{http.MethodGet, "park"},
	} {
		rr := postAction(s, tc.method, actionRoute+tc.verb, `{"target":"acme/api#7"}`)
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s %q: status = %d, want 404; body %s", tc.method, tc.verb, rr.Code, rr.Body)
		}
		payload := decodeBody(t, rr)
		wantKeys(t, "404", keysOf(t, payload), []string{"error"})
	}
	wantNoSpawn(t, recs)
}

// Spec: "Actions flow only through the CLI boundary" (task 1.2) — drive
// every accepted row and prove the server's own code path invokes no
// mutating gh/git: every gh/git capture passes the read-only allowlist,
// and every other process is the foundry executable running the row's
// declared entry point.
func TestActionSpawnsOnlyTableCLIEntryPoints(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	all := swapCapture(t, func(c call) (string, error) {
		if c.name == "gh" || c.name == "git" {
			return `[]`, nil
		}
		if c.name != exe {
			t.Errorf("server spawned a non-CLI process: %s %v", c.name, c.args)
			return "", errors.New("unexpected process")
		}
		return "sync output", nil
	})

	for _, tc := range acceptCases() {
		t.Run(tc.name, func(t *testing.T) {
			before := len(*all)
			s, recs := newActionServer(t, nil)
			rr := postAction(s, http.MethodPost, actionRoute+tc.verb, tc.body)
			want := http.StatusOK
			if !tc.sync {
				want = http.StatusAccepted
			}
			if rr.Code != want {
				t.Fatalf("status = %d, want %d; body %s", rr.Code, want, rr.Body)
			}

			for _, c := range (*all)[before:] {
				switch c.name {
				case "gh", "git":
					if err := checkReadOnly(c.name, c.args); err != nil {
						t.Errorf("server-side %s not read-only: %v", c.name, err)
					}
				case exe:
					// sync mode: the CLI entry point itself, nothing else.
					if c.args[0] != actionVerbs[tc.verb].entry {
						t.Errorf("sync argv = %q, want entry %q", c.args, actionVerbs[tc.verb].entry)
					}
				}
			}

			if tc.sync {
				if len(*recs) != 0 {
					t.Errorf("sync row spawned detached %v", *recs)
				}
				return
			}
			if len(*recs) != 1 {
				t.Fatalf("spawn calls = %d, want 1", len(*recs))
			}
			argv := (*recs)[0].argv
			if argv[0] != exe || argv[1] != actionVerbs[tc.verb].entry {
				t.Errorf("spawn argv = %q, want the executable running %q",
					argv, actionVerbs[tc.verb].entry)
			}
		})
	}
}

// equalStringSlices compares argv slices element-wise.
func equalStringSlices(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

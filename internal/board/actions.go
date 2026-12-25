package board

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

// SpawnFunc launches the foundry CLI for an accepted action: argv is
// [own executable, CLI verb, target dir, issue number], the child runs
// detached with its output captured to logPath, and the call returns as
// soon as the process is started. It sits injectable beside CollectFunc
// (design decision #1); production wires spawnCLI.
type SpawnFunc func(dir, logPath string, argv ...string) error

// spawnCLI is the production SpawnFunc: a thin wrapper over execx.Start,
// the shared exec seam's detached start (the recorded shared-surface
// change of this openspec).
func spawnCLI(dir, logPath string, argv ...string) error {
	return execx.Start(dir, argv[0], logPath, argv[1:]...)
}

// actionVerbs maps each HTTP action verb to its CLI entry point: requeue
// restarts implement, retriage re-runs triage (spec: "Action endpoints
// spawn only the CLI entry points").
var actionVerbs = map[string]string{
	"requeue":  "implement",
	"retriage": "triage",
}

// stopIfDefault mirrors the stop-if default the CLI's implement pipeline
// uses (dagu/implement.yaml param stop_if): the requeue pre-flight
// refuses while this many PRs await review, the same threshold the
// spawned run would re-check for itself.
const stopIfDefault = 3

// actionRoute is the actions route prefix; every path under it that is
// not one of the two verbs is a 404.
const actionRoute = "/api/board/actions/"

// maxActionBody bounds an action request body read (the port is
// loopback-only but any local process may post).
const maxActionBody = 1 << 20

// actionTargetPattern is the pinned target shape owner/repo#N as a whole
// string — unlike the body-ref scanner, action targets never embed in
// prose, so a partial match is malformed.
var actionTargetPattern = regexp.MustCompile(`^([A-Za-z0-9-]+/[A-Za-z0-9._-]+)#([1-9]\d*)$`)

// actionRequest is the pinned POST body of both action verbs.
type actionRequest struct {
	Target string `json:"target"`
}

// wireStarted is the pinned 202 payload: start confirmation, the
// factory-vocabulary command line, and the run-log location. Engine
// vocabulary never appears here — no run ids, no step names (design
// decision #5).
type wireStarted struct {
	Started bool   `json:"started"`
	Command string `json:"command"`
	Log     string `json:"log"`
}

// wireRefusal is the body every refusal carries: always `error`, plus
// the backlog count and review link when — and only when — the refusal
// is back-pressure (pinned wire contract).
type wireRefusal struct {
	Error     string `json:"error"`
	Backlog   int    `json:"backlog,omitempty"`
	ReviewURL string `json:"reviewUrl,omitempty"`
}

// handleAction serves POST /api/board/actions/<verb>. The ladder is
// deterministic and every rung before the spawn refuses synchronously,
// spawning nothing (spec: "Deterministic refusals spawn nothing"):
// unknown verb 404, malformed body 400, malformed or unconfigured target
// 409, requeue at-or-above stop-if 409 — then 202 with the started
// command and log location.
func (s *server) handleAction(w http.ResponseWriter, r *http.Request) {
	verb := strings.TrimPrefix(r.URL.Path, actionRoute)
	cliVerb, known := actionVerbs[verb]
	if !known {
		writeRefusal(w, http.StatusNotFound, "unknown action: "+verb)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeRefusal(w, http.StatusMethodNotAllowed, "actions accept POST only")
		return
	}

	var req actionRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxActionBody)).Decode(&req); err != nil {
		writeRefusal(w, http.StatusBadRequest,
			`malformed body: want {"target": "owner/repo#N"}`)
		return
	}
	if req.Target == "" {
		writeRefusal(w, http.StatusBadRequest, "malformed body: target is missing")
		return
	}
	m := actionTargetPattern.FindStringSubmatch(req.Target)
	if m == nil {
		writeRefusal(w, http.StatusConflict,
			fmt.Sprintf("malformed target %q: want owner/repo#N", req.Target))
		return
	}
	slug, num := m[1], m[2]
	var dir string
	for _, t := range s.targets {
		if t.Repo == slug {
			dir = t.Dir
			break
		}
	}
	if dir == "" {
		writeRefusal(w, http.StatusConflict,
			fmt.Sprintf("target %s is not configured for this dashboard", slug))
		return
	}

	// Requeue mirrors implement's stop-if gate with one read-only count;
	// triage has no back-pressure gate in the CLI, so it is not checked.
	if verb == "requeue" {
		backlog, err := reviewBacklog(dir)
		if err != nil {
			writeRefusal(w, http.StatusInternalServerError,
				"cannot count the open review backlog: "+err.Error())
			return
		}
		if backlog >= stopIfDefault {
			writeJSON(w, http.StatusConflict, wireRefusal{
				Error: fmt.Sprintf(
					"back-pressure: %d PRs await review (stop-if %d); merge or close reviews first",
					backlog, stopIfDefault),
				Backlog:   backlog,
				ReviewURL: reviewURL(slug),
			})
			return
		}
	}

	exe, err := os.Executable()
	if err != nil {
		writeRefusal(w, http.StatusInternalServerError,
			"cannot resolve the foundry executable: "+err.Error())
		return
	}
	logPath := actionLogPath(verb, slug, num)
	if err := s.spawn(dir, logPath, exe, cliVerb, dir, num); err != nil {
		writeRefusal(w, http.StatusInternalServerError,
			"cannot start "+cliVerb+": "+err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, wireStarted{
		Started: true,
		Command: "allentv-foundry " + cliVerb + " " + dir + " " + num,
		Log:     logPath,
	})
}

// reviewBacklog counts the target's open PRs labeled factory:review
// through the read-only allowlist — the same read dagu's stop-if step
// performs before starting implement.
func reviewBacklog(dir string) (int, error) {
	out, err := captureRO(dir, "gh", "pr", "list",
		"--label", LabelReview, "--state", "open", "--json", "number")
	if err != nil {
		return 0, err
	}
	var prs []json.RawMessage
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return 0, fmt.Errorf("cannot read the review list: %w", err)
	}
	return len(prs), nil
}

// reviewURL is the GitHub review list for the target, built server-side
// from the slug with no fetch (design decision #8).
func reviewURL(slug string) string {
	return "https://github.com/" + slug + "/pulls?q=is%3Aopen+label%3Afactory%3Areview"
}

// actionLogPath is where one action's CLI output is captured: a per-verb,
// per-target, per-issue file under the OS temp dir, appended across
// re-runs. The 202 payload carries it as an opaque string (design
// decision #5); the pipeline's own logs stay in dagu's store.
func actionLogPath(verb, slug, num string) string {
	return filepath.Join(os.TempDir(),
		fmt.Sprintf("foundry-%s-%s-%s.log", verb, strings.ReplaceAll(slug, "/", "-"), num))
}

// writeRefusal renders one refusal as the pinned JSON error body: always
// the error reason alone, nothing else.
func writeRefusal(w http.ResponseWriter, code int, reason string) {
	writeJSON(w, code, wireRefusal{Error: reason})
}

// writeJSON renders a response payload as JSON with the pinned content
// type (HTML escaping on, as the board wire requires — error text can
// echo untrusted input).
func writeJSON(w http.ResponseWriter, code int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "allentv-foundry: cannot encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

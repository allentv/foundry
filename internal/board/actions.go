package board

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/registry"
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

// execMode is a verb row's execution mode: detached verbs spawn the CLI
// entry point asynchronously and answer 202; sync verbs (read-only
// outputs: report, doctor, dry-run) run the entry point to completion
// through the capture seam and answer 200 with its output (spec:
// "Action endpoints spawn only the CLI entry points").
type execMode int

const (
	modeDetached execMode = iota
	modeSync
)

// targetShape is the target addressing one verb's body carries:
// owner/repo#N (issue/PR-scoped verbs), owner/repo (repo-scoped verbs),
// an absolute filesystem path (add-target's body — the wire's single
// path exception, localhost only; every other verb maps a slug to a
// configured target's Dir), or nothing (global verbs take an empty
// body).
type targetShape int

const (
	shapeIssueRef targetShape = iota
	shapeRepo
	shapePath
	shapeNone
)

// verbRow is one row of the action-verb allowlist table (design
// decision #1): the CLI entry point the verb spawns, its target shape,
// its execution mode (implement flips to sync for a dry preview), and
// the refusal rungs it enforces before any spawn. A verb without a row
// does not exist for the HTTP surface — no row, no spawn.
type verbRow struct {
	entry     string
	sub       string // CLI subcommand after entry (target add|remove)
	shape     targetShape
	mode      execMode
	dry       bool // honors {"dry":true} by flipping the mode to sync
	backPress bool // enforces requeue's stop-if rung
	issueBody bool // enforces issue's form-field rung and composes its body file
}

// modeFor resolves the effective execution mode for one request.
func (r verbRow) modeFor(req actionRequest) execMode {
	if r.dry && req.Dry {
		return modeSync
	}
	return r.mode
}

// actionVerbs is the allowlist table: verb → row (spec: "Action
// endpoints spawn only the CLI entry points"). requeue and retriage
// keep their original ladders byte-for-byte; each new row names a
// vetted CLI entry point, never an arbitrary argv — a generic exec
// endpoint would turn the allowlist into remote command execution.
var actionVerbs = map[string]verbRow{
	"requeue":   {entry: "implement", shape: shapeIssueRef, backPress: true},
	"retriage":  {entry: "triage", shape: shapeIssueRef},
	"triage":    {entry: "triage", shape: shapeIssueRef},
	"implement": {entry: "implement", shape: shapeIssueRef, backPress: true, dry: true},
	"review":    {entry: "review", shape: shapeIssueRef},
	"issue":     {entry: "issue", shape: shapeRepo, issueBody: true},
	"report":    {entry: "report", shape: shapeRepo, mode: modeSync},
	"doctor":    {entry: "doctor", shape: shapeNone, mode: modeSync},
	"upgrade":   {entry: "upgrade", shape: shapeNone},
	// version is the read-only display/poll row the System screen needs
	// for its header strip and post-upgrade state (fix-ui-critique-
	// findings): no ladder, no side effects, output only.
	"version": {entry: "version", shape: shapeNone, mode: modeSync},
	// The onboarding rows (add-target-onboarding): sync because the
	// screen needs the derived slug/refusal immediately; each still
	// spawns only its CLI entry point (spec: "Runtime target onboarding
	// actions").
	"add-target":    {entry: "target", sub: "add", shape: shapePath, mode: modeSync},
	"remove-target": {entry: "target", sub: "remove", shape: shapeRepo, mode: modeSync},
}

// stopIfDefault mirrors the stop-if default the CLI's implement pipeline
// uses (dagu/implement.yaml param stop_if): the requeue pre-flight
// refuses while this many PRs await review, the same threshold the
// spawned run would re-check for itself.
const stopIfDefault = 3

// actionRoute is the actions route prefix; every path under it that is
// not a verb in the allowlist table is a 404.
const actionRoute = "/api/board/actions/"

// maxActionBody bounds an action request body read (the port is
// loopback-only but any local process may post).
const maxActionBody = 1 << 20

// actionTargetPattern is the pinned target shape owner/repo#N as a whole
// string — unlike the body-ref scanner, action targets never embed in
// prose, so a partial match is malformed.
var actionTargetPattern = regexp.MustCompile(`^([A-Za-z0-9-]+/[A-Za-z0-9._-]+)#([1-9]\d*)$`)

// repoTargetPattern is the pinned repo-scoped target shape owner/repo
// (no #N), used by issue and report.
var repoTargetPattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// actionRequest is the pinned POST body of every allowlist verb: the
// target (except for the global verbs), implement's dry preview flag,
// and issue's four form sections.
type actionRequest struct {
	Target     string `json:"target"`
	Path       string `json:"path,omitempty"` // add-target's body only
	Dry        bool   `json:"dry,omitempty"`
	Title      string `json:"title,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Touches    string `json:"touches,omitempty"`
	ExitGate   string `json:"exitGate,omitempty"`
	OutOfScope string `json:"outOfScope,omitempty"`
}

// bodyShapeHint is the pinned "want" half of the 400 malformed-body
// message for one row's body shape.
func (r verbRow) bodyShapeHint() string {
	switch {
	case r.issueBody:
		return `{"target": "owner/repo", "title", "scope", "touches", "exitGate", "outOfScope"}`
	case r.shape == shapePath:
		return `{"path": "/absolute/path"}`
	case r.shape == shapeRepo:
		return `{"target": "owner/repo"}`
	case r.shape == shapeNone:
		return `{}`
	default:
		return `{"target": "owner/repo#N"}`
	}
}

// wireStarted is the pinned 202 payload for detached verbs: start
// confirmation, the factory-vocabulary command line, and the run-log
// location. Engine vocabulary never appears here — no run ids, no step
// names (design decision #5).
type wireStarted struct {
	Started bool   `json:"started"`
	Command string `json:"command"`
	Log     string `json:"log"`
}

// wireOutput is the pinned 200 payload for sync verbs: start
// confirmation, the factory-vocabulary command line, and the captured
// output of the entry point run to completion.
type wireOutput struct {
	Started bool   `json:"started"`
	Command string `json:"command"`
	Output  string `json:"output"`
}

// wireRefusal is the body every refusal carries: always `error`, plus
// the backlog count and review link when — and only when — the refusal
// is back-pressure (pinned wire contract).
type wireRefusal struct {
	Error     string `json:"error"`
	Backlog   int    `json:"backlog,omitempty"`
	ReviewURL string `json:"reviewUrl,omitempty"`
}

// handleAction serves POST /api/board/actions/<verb> from the allowlist
// table. Every row's refusal ladder runs synchronously and read-only
// before any spawn (spec: "Deterministic refusals spawn nothing"):
// unknown verb 404, malformed body 400, malformed or unconfigured
// target 409, back-pressure 409 (requeue/implement), issue's form
// fields 400. The row's mode then decides the answer: detached 202 with
// the started command and log location, sync 200 with the command and
// captured output.
func (s *server) handleAction(w http.ResponseWriter, r *http.Request) {
	verb := strings.TrimPrefix(r.URL.Path, actionRoute)
	row, known := actionVerbs[verb]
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
			"malformed body: want "+row.bodyShapeHint())
		return
	}
	if row.shape != shapeNone && row.shape != shapePath && req.Target == "" {
		writeRefusal(w, http.StatusBadRequest, "malformed body: target is missing")
		return
	}
	if row.issueBody {
		if missing := req.missingIssueField(); missing != "" {
			writeRefusal(w, http.StatusBadRequest,
				"malformed body: "+missing+" is required")
			return
		}
	}

	var slug, num, dir string
	switch row.shape {
	case shapeIssueRef:
		m := actionTargetPattern.FindStringSubmatch(req.Target)
		if m == nil {
			writeRefusal(w, http.StatusConflict,
				fmt.Sprintf("malformed target %q: want owner/repo#N", req.Target))
			return
		}
		slug, num = m[1], m[2]
		if dir = s.dirOf(slug); dir == "" {
			writeRefusal(w, http.StatusConflict,
				fmt.Sprintf("target %s is not configured for this dashboard", slug))
			return
		}
	case shapeRepo:
		if !repoTargetPattern.MatchString(req.Target) {
			writeRefusal(w, http.StatusConflict,
				fmt.Sprintf("malformed target %q: want owner/repo", req.Target))
			return
		}
		slug = req.Target
		if dir = s.dirOf(slug); dir == "" {
			writeRefusal(w, http.StatusConflict,
				fmt.Sprintf("target %s is not configured for this dashboard", slug))
			return
		}
		// remove-target's last-target rung: the running board must
		// always keep one renderable target (direct CLI use is not
		// bound by this — only the server refuses).
		if row.sub == "remove" && len(s.targetsSnapshot()) == 1 {
			writeRefusal(w, http.StatusConflict,
				"cannot remove the last configured target")
			return
		}
	case shapePath:
		// add-target's ladder, all read-only before any spawn.
		if req.Path == "" {
			writeRefusal(w, http.StatusBadRequest, "malformed body: path is missing")
			return
		}
		if !filepath.IsAbs(req.Path) {
			writeRefusal(w, http.StatusBadRequest,
				"malformed body: path must be absolute: "+req.Path)
			return
		}
		abs, err := registry.CheckoutDir(req.Path)
		if err != nil {
			writeRefusal(w, http.StatusConflict, err.Error())
			return
		}
		if slug, err = registry.Slug(abs); err != nil {
			writeRefusal(w, http.StatusConflict, err.Error())
			return
		}
		for _, line := range registry.Read() {
			if strings.TrimSuffix(line, "/") == abs {
				writeRefusal(w, http.StatusConflict, "already configured: "+abs)
				return
			}
		}
		if s.dirOf(slug) != "" {
			writeRefusal(w, http.StatusConflict, "already configured: "+slug)
			return
		}
		dir = filepath.Dir(abs) // sync run's cwd; the path itself is argv
	}

	// Requeue and implement mirror the CLI's stop-if gate with one
	// read-only count; triage has no back-pressure gate in the CLI, so
	// it is not checked.
	if row.backPress {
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
	argv, command, err := row.buildArgv(exe, req, dir, num)
	if err != nil {
		writeRefusal(w, http.StatusInternalServerError,
			"cannot compose the issue body: "+err.Error())
		return
	}

	if row.modeFor(req) == modeSync {
		out, err := execx.Capture(dir, argv[0], argv[1:]...)
		// A non-zero exit that produced output is the run's diagnosis
		// (FAIL rows, fix lines) and answers 200 so the screen can
		// render it — spec: "A failed sync run answers with its
		// diagnosis". 500 stays reserved for "could not run": nothing
		// was captured at all.
		if err != nil && out == "" {
			writeRefusal(w, http.StatusInternalServerError,
				"cannot run "+row.entry+": "+err.Error())
			return
		}
		if row.entry == "target" {
			// The sync CLI run just rewrote the registry; adopt it
			// now so the next poll serves the new set (spec:
			// "Accepted target changes apply without restart").
			s.refreshTargets(true)
		}
		writeJSON(w, http.StatusOK, wireOutput{
			Started: true,
			Command: command,
			Output:  out,
		})
		return
	}

	logPath := actionLogPath(verb, slug, num)
	if err := s.spawn(dir, logPath, argv...); err != nil {
		writeRefusal(w, http.StatusInternalServerError,
			"cannot start "+row.entry+": "+err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, wireStarted{
		Started: true,
		Command: command,
		Log:     logPath,
	})
}

// missingIssueField returns the first missing or empty form field of an
// issue request — the 400 rung of issue's ladder — or "" when the form
// is complete.
func (r actionRequest) missingIssueField() string {
	for _, f := range []struct{ name, value string }{
		{"title", r.Title},
		{"scope", r.Scope},
		{"touches", r.Touches},
		{"exitGate", r.ExitGate},
		{"outOfScope", r.OutOfScope},
	} {
		if strings.TrimSpace(f.value) == "" {
			return f.name
		}
	}
	return ""
}

// buildArgv turns one accepted request into the CLI argv and the
// factory-vocabulary command line the wire payload carries. The issue
// body file is composed here — after every refusal rung — under the OS
// temp dir, never inside a target (spec: "Issue filing ... without
// touching the target").
func (r verbRow) buildArgv(exe string, req actionRequest, dir, num string) ([]string, string, error) {
	switch r.shape {
	case shapeIssueRef:
		argv := []string{exe, r.entry, dir, num}
		command := "allentv-foundry " + r.entry + " " + dir + " " + num
		if r.modeFor(req) == modeSync { // implement's dry preview
			argv = append(argv, "--dry")
			command += " --dry"
		}
		return argv, command, nil
	case shapeRepo:
		if r.issueBody {
			bodyPath, err := issueBodyFile(req)
			if err != nil {
				return nil, "", err
			}
			argv := []string{exe, r.entry, dir, req.Title, "--body-file", bodyPath}
			command := "allentv-foundry " + r.entry + " " + dir + " " +
				strconv.Quote(req.Title) + " --body-file " + bodyPath
			return argv, command, nil
		}
		argv := []string{exe, r.entry}
		if r.sub != "" {
			argv = append(argv, r.sub)
		}
		command := "allentv-foundry " + r.entry
		if r.sub != "" {
			command += " " + r.sub
		}
		return append(argv, dir), command + " " + dir, nil
	case shapePath: // target add — the wire's one filesystem path
		argv := []string{exe, r.entry, r.sub, req.Path}
		return argv, "allentv-foundry " + r.entry + " " + r.sub + " " + req.Path, nil
	default: // shapeNone: doctor, upgrade
		return []string{exe, r.entry}, "allentv-foundry " + r.entry, nil
	}
}

// issueBodyFile composes the UI form's four sections into a fresh file
// under the OS temp dir and returns its path. The file stays for the
// detached gh process to read; the OS temp dir cleans it up.
func issueBodyFile(req actionRequest) (string, error) {
	f, err := os.CreateTemp("", "foundry-issue-body-*.md")
	if err != nil {
		return "", err
	}
	body := fmt.Sprintf(
		"## Scope\n\n%s\n\n## Touches\n\n%s\n\n## Exit gate\n\n%s\n\n## Out of scope\n\n%s\n",
		req.Scope, req.Touches, req.ExitGate, req.OutOfScope)
	if _, err := io.WriteString(f, body); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return f.Name(), nil
}

// dirOf maps a configured target's slug to its checkout dir, "" when
// unconfigured. Reads go through the snapshot lock — the live set can
// change under an in-flight action.
func (s *server) dirOf(slug string) string {
	for _, t := range s.targetsSnapshot() {
		if t.Repo == slug {
			return t.Dir
		}
	}
	return ""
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
// re-runs (global verbs carry no target or issue number). The 202
// payload carries it as an opaque string (design decision #5); the
// pipeline's own logs stay in dagu's store.
func actionLogPath(verb, slug, num string) string {
	parts := []string{"foundry", verb}
	if slug != "" {
		parts = append(parts, strings.ReplaceAll(slug, "/", "-"))
	}
	if num != "" {
		parts = append(parts, num)
	}
	return filepath.Join(os.TempDir(), strings.Join(parts, "-")+".log")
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

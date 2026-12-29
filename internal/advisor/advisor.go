// Package advisor is the shadow run evaluator: it scores one completed
// factory run against the deterministic rubric in dagu/rubrics/evaluate.md
// and writes a single markdown artifact under
// <state>/evaluations/<issue>/<run>.md.
//
// The advisor is strictly out of the control loop (spec: run-advisor). It
// is read-only with respect to every piece of factory state: its only
// write is its own evaluation artifact, it never mutates GitHub (labels
// are supplied by the caller, read read-only through the execx seam), and
// nothing in the triage/implement/review/gate/handoff paths imports this
// package — a low score can never change a verdict. Every finding is
// derived from evidence already on disk (journal entries, checkpoint,
// recorded gate results); the advisor never re-runs or contacts the
// evaluated run's model sessions, so evaluation works offline, and cost
// figures come only from recorded payload fields — "not recorded" when
// absent, never fabricated.
package advisor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/allentv/foundry/internal/journal"
)

// Labels carries the caller's read-only gh label reads. The dispatch
// command performs them (gh issue view / gh pr list) before scoring; any
// failure degrades the evaluation to journal evidence alone, with the
// reason recorded so the artifact can say the labels were unavailable.
type Labels struct {
	Issue    []string            // issue labels, in gh's order
	IssueErr string              // non-empty: issue labels unavailable
	PRs      map[string][]string // PR number -> labels
	PRErr    string              // non-empty: PR labels unavailable
}

// Config is one evaluation request. StateDir is the sibling
// <repo>-foundry directory (journal.StateDir), Rubric the resolved path
// to dagu/rubrics/evaluate.md (see ResolveRubric).
type Config struct {
	StateDir string
	Issue    string
	Rubric   string
	Labels   Labels
}

// Result is the outcome of one evaluation: where the artifact landed and
// the headline numbers the dispatch command prints.
type Result struct {
	Run          string // run ID embedded in the artifact name
	Artifact     string // path of the written artifact
	Score        int    // 0-100
	Band         string // excellent | good | needs attention | poor
	Rounds       int    // verdict rounds recorded
	Rework       int    // rework events observed
	GateFailures int
	Escalations  int
	Cost         string // recorded total, or "not recorded"
}

// rubricRel is the rubric's location inside the foundry checkout.
const rubricRel = "dagu/rubrics/evaluate.md"

// ResolveRubric locates the rubric file: FOUNDRY_ROOT when set (the same
// resolution the dagu workflows use), else the checkout two levels above
// the resolved executable (<root>/bin/foundry). It returns an error so
// the caller refuses instead of scoring against a rubric that is missing.
func ResolveRubric() (string, error) {
	var candidates []string
	if r := os.Getenv("FOUNDRY_ROOT"); r != "" {
		candidates = append(candidates, filepath.Join(r, "dagu", "rubrics", "evaluate.md"))
	} else if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		candidates = append(candidates,
			filepath.Join(filepath.Dir(filepath.Dir(exe)), "dagu", "rubrics", "evaluate.md"))
	}
	if len(candidates) == 0 {
		return "", errors.New("cannot locate the foundry checkout for " + rubricRel + " — set FOUNDRY_ROOT")
	}
	for _, p := range candidates {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not found (looked in %s) — set FOUNDRY_ROOT",
		rubricRel, strings.Join(candidates, ", "))
}

// Check validates that an evaluation is possible at all — issue name
// cannot escape the state dir and the issue's journal exists — so the
// caller can refuse before doing any label reads. It performs no writes.
func Check(stateDir, issue string) error {
	if stateDir == "" {
		return errors.New("empty state directory")
	}
	if err := validIssue(issue); err != nil {
		return err
	}
	p := filepath.Join(stateDir, "journal", issue+".log")
	if fi, err := os.Stat(p); err != nil || fi.IsDir() {
		return fmt.Errorf("no journal for issue %s at %s (nothing to evaluate)", issue, p)
	}
	return nil
}

// Evaluate scores the run recorded under cfg and writes the artifact
// <stateDir>/evaluations/<issue>/<run>.md — the advisor's only write.
// Any error is a refusal (bad state), never a partial artifact.
func Evaluate(cfg Config) (Result, error) {
	var zero Result
	if err := Check(cfg.StateDir, cfg.Issue); err != nil {
		return zero, err
	}
	if cfg.Rubric == "" {
		return zero, fmt.Errorf("no rubric file (%s)", rubricRel)
	}
	rubricData, err := os.ReadFile(cfg.Rubric)
	if err != nil {
		return zero, fmt.Errorf("rubric %s: %w", cfg.Rubric, err)
	}
	ev, err := readEvidence(cfg.StateDir, cfg.Issue)
	if err != nil {
		return zero, err
	}
	b := scoreRun(ev)
	rubricHash := sha256.Sum256(rubricData)
	return writeArtifact(cfg, ev, b, hex.EncodeToString(rubricHash[:]))
}

// validIssue mirrors journal.validIssue (unexported there): the issue
// becomes a path segment under the state dir, so names that could escape
// it are refused here too.
func validIssue(issue string) error {
	if issue == "" {
		return errors.New("empty issue")
	}
	if strings.ContainsAny(issue, `/\`) || issue == ".." || strings.HasPrefix(issue, ".") {
		return fmt.Errorf("unsafe issue name %q", issue)
	}
	return nil
}

// evidence is one run's on-disk record, read read-only: the artifact's
// only sources are journal entries, the checkpoint, and caller-supplied
// label reads.
type evidence struct {
	logPath     string
	entries     []journal.Entry
	quarantined int // malformed complete lines, excluded from scoring
	ckpt        *journal.Checkpoint
	verdicts    []verdictRec
	gateFails   []gateRec
	escalations []uint64 // seqs
	rework      []reworkRec
	costs       []costRec
	first, last point // first/last parseable journal timestamp
	points      int   // entries with a parseable timestamp
}

type point struct {
	seq uint64
	ts  time.Time
}

type verdictRec struct {
	seq     uint64
	pr      string
	sha     string
	verdict string
}

type gateRec struct {
	seq      uint64
	verdict  string // FAIL or MISCONFIGURED
	exitCode *int
	checks   string // rendered "lint=1, test=0" when recorded
}

type reworkRec struct {
	seq uint64
	why string // "recovery" or "intent after first verdict"
}

type costRec struct {
	seq   uint64
	field string
	value float64
}

// readEvidence parses the journal and checkpoint strictly read-only.
// Unlike journal.Open it never repairs a torn tail or writes a
// quarantine file: the advisor's only write is the evaluation artifact.
func readEvidence(stateDir, issue string) (*evidence, error) {
	logPath := filepath.Join(stateDir, "journal", issue+".log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		return nil, fmt.Errorf("journal %s: %w", logPath, err)
	}
	ev := &evidence{logPath: logPath}

	// Boundary validation (design D5): a torn trailing line is skipped
	// silently; a malformed *complete* line is excluded from scoring and
	// counted loudly in the artifact; seq must be monotonic.
	last := uint64(0)
	for _, ln := range splitCompleteLines(data) {
		var e journal.Entry
		if json.Unmarshal([]byte(ln), &e) != nil || e.Seq == 0 || e.Kind == "" || e.Seq <= last {
			ev.quarantined++
			continue
		}
		last = e.Seq
		ev.entries = append(ev.entries, e)
	}

	// Checkpoint: reported as context; absent = none, malformed = bad state.
	ck, err := readCheckpoint(filepath.Join(stateDir, "journal", issue+".ckpt"))
	if err != nil {
		return nil, err
	}
	ev.ckpt = ck

	ev.extract()
	return ev, nil
}

// extract derives every scored record from the replayed entries in one
// pass, then tags rework (which needs the first verdict round's seq).
func (ev *evidence) extract() {
	type pendingIntent struct{ seq uint64 }
	var intents []pendingIntent
	firstVerdict := uint64(0)
	var recovery []uint64

	for _, e := range ev.entries {
		if ts, err := time.Parse(time.RFC3339Nano, e.TS); err == nil {
			if ev.points == 0 {
				ev.first, ev.last = point{e.Seq, ts}, point{e.Seq, ts}
			} else {
				if ts.Before(ev.first.ts) {
					ev.first = point{e.Seq, ts}
				}
				if ts.After(ev.last.ts) {
					ev.last = point{e.Seq, ts}
				}
			}
			ev.points++
		}
		switch e.Kind {
		case "verdict":
			v := parseVerdict(e)
			ev.verdicts = append(ev.verdicts, v)
			if firstVerdict == 0 {
				firstVerdict = e.Seq
			}
		case "gate":
			if g, ok := parseGate(e); ok {
				ev.gateFails = append(ev.gateFails, g)
			}
		case "escalation":
			ev.escalations = append(ev.escalations, e.Seq)
		case "recovery":
			recovery = append(recovery, e.Seq)
		case "intent":
			intents = append(intents, pendingIntent{e.Seq})
		}
		if c, ok := parseCost(e); ok {
			ev.costs = append(ev.costs, c)
		}
	}

	for _, seq := range recovery {
		ev.rework = append(ev.rework, reworkRec{seq, "recovery"})
	}
	for _, it := range intents {
		if firstVerdict != 0 && it.seq > firstVerdict {
			ev.rework = append(ev.rework, reworkRec{seq: it.seq, why: "intent after first verdict"})
		}
	}
	sort.Slice(ev.rework, func(i, j int) bool { return ev.rework[i].seq < ev.rework[j].seq })
}

// parseVerdict reads a verdict entry's payload ({verdict, pr, sha}),
// falling back to the fixed event ID format verdict:<pr>:<sha>:<verdict>.
func parseVerdict(e journal.Entry) verdictRec {
	var v verdictRec
	v.seq = e.Seq
	var p struct {
		Verdict string `json:"verdict"`
		PR      string `json:"pr"`
		SHA     string `json:"sha"`
	}
	_ = json.Unmarshal(e.Payload, &p)
	v.verdict, v.pr, v.sha = p.Verdict, p.PR, p.SHA
	if v.verdict == "" || v.pr == "" {
		if parts := strings.SplitN(e.EventID, ":", 4); len(parts) == 4 && parts[0] == "verdict" {
			if v.pr == "" {
				v.pr = parts[1]
			}
			if v.sha == "" {
				v.sha = parts[2]
			}
			if v.verdict == "" {
				v.verdict = parts[3]
			}
		}
	}
	return v
}

// parseGate keeps only FAIL/MISCONFIGURED gate entries, carrying the
// recorded exit code and check results when the payload has them.
func parseGate(e journal.Entry) (gateRec, bool) {
	var p struct {
		Verdict  string          `json:"verdict"`
		ExitCode *int            `json:"exit_code"`
		Checks   json.RawMessage `json:"checks"`
	}
	if json.Unmarshal(e.Payload, &p) != nil {
		return gateRec{}, false
	}
	if p.Verdict != "FAIL" && p.Verdict != "MISCONFIGURED" {
		return gateRec{}, false
	}
	g := gateRec{seq: e.Seq, verdict: p.Verdict, exitCode: p.ExitCode, checks: renderChecks(p.Checks)}
	return g, true
}

// renderChecks renders a recorded checks array as "lint=1, test=0"
// (names without codes render as just the name); anything unparseable
// renders empty rather than being guessed at.
func renderChecks(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var checks []map[string]any
	if json.Unmarshal(raw, &checks) != nil {
		return ""
	}
	var parts []string
	for _, c := range checks {
		name, _ := c["name"].(string)
		if name == "" {
			continue
		}
		code := ""
		for _, k := range []string{"exit", "exit_code"} {
			if v, ok := c[k].(float64); ok {
				code = fmt.Sprintf("=%d", int(v))
				break
			}
		}
		parts = append(parts, name+code)
	}
	return strings.Join(parts, ", ")
}

// parseCost picks up cost fields already recorded in an entry payload
// (cost_usd / cost); nothing is ever inferred when absent.
func parseCost(e journal.Entry) (costRec, bool) {
	if len(e.Payload) == 0 {
		return costRec{}, false
	}
	var m map[string]any
	if json.Unmarshal(e.Payload, &m) != nil {
		return costRec{}, false
	}
	for _, field := range []string{"cost_usd", "cost"} {
		if v, ok := m[field].(float64); ok {
			return costRec{seq: e.Seq, field: field, value: v}, true
		}
	}
	return costRec{}, false
}

// readCheckpoint returns nil when no checkpoint exists and an error when
// the file exists but cannot be parsed (bad state, refuse loudly).
func readCheckpoint(path string) (*journal.Checkpoint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("checkpoint %s: %w", path, err)
	}
	var ck journal.Checkpoint
	if err := json.Unmarshal(data, &ck); err != nil {
		return nil, fmt.Errorf("checkpoint %s: %w", path, err)
	}
	return &ck, nil
}

// splitCompleteLines drops blank lines and a torn trailing line (no
// final newline) — the same read semantics as journal replay, without
// any write side effect.
func splitCompleteLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] != '\n' {
		cut := -1
		for i := len(data) - 1; i >= 0; i-- {
			if data[i] == '\n' {
				cut = i
				break
			}
		}
		if cut < 0 {
			return nil
		}
		data = data[:cut+1]
	}
	var out []string
	for _, ln := range strings.Split(string(data), "\n") {
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

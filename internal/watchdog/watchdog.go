// Package watchdog evaluates factory claim state for liveness failures
// and returns escalation decisions. It is read-only by contract
// (design D4, D8): one pass scans each target's sibling <repo>-foundry/
// state directory with local reads only — no GitHub API, no pushes, no
// writes to the worktree or lease (the only side effects are the
// journal package's own: directory creation, torn-tail recovery, and
// quarantine of malformed entries on replay) — and returns the
// escalations that should happen:
//
//   - KindStale: a claim (jobs/<issue>.base whose worktree exists) whose
//     newest progress signal — journal append, worktree commit, or lease
//     touch — is older than Config.TTL. Claim state that cannot be
//     evaluated also comes back as a KindStale decision whose Reason
//     starts with "evaluation error:" (spec run-watchdog: "Evaluation
//     error parks, not proceeds"): uncertainty escalates, it never reads
//     as healthy, which is why Evaluate has no error return at all — an
//     empty decision set is the only "nothing to do" signal.
//   - KindNackLoop: Config.RoundCap consecutive journal verdicts with
//     the same value and no intervening commit in the claimed worktree,
//     carrying the full round history as evidence.
//
// Idempotency is keyed by episode ID (Escalation.EpisodeID): before a
// decision is returned, Evaluate drops it when the issue's journal
// already holds the matching escalation entry (kind "escalation",
// event_id "escalation:<episodeID>", as built by EscalationEventID).
// The applier — foundry dispatch watch — turns a returned decision into
// the factory:needs-human label + one comment + that one journal entry,
// through the same label/comment code path the handoff uses (design
// D8), exactly once per episode: Evaluate is the gate that decides
// whether the applier acts at all, and it returns at most one decision
// per (stateDir, episode) within a pass.
//
// A decision with an empty Issue is a target-level evaluation failure
// (the jobs directory itself could not be listed); the applier must
// surface it rather than skip it.
package watchdog

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Decision kinds an Escalation carries.
const (
	// KindStale marks a claim past its progress TTL — and, with a
	// Reason prefixed "evaluation error:", claim state that could not
	// be evaluated (fail-closed parking).
	KindStale = "stale"
	// KindNackLoop marks a verdict loop that reached the configured
	// round cap without an intervening push, awaiting a human.
	KindNackLoop = "nack-loop"
)

// Config tunes one watchdog pass. The zero value uses the conservative
// defaults: a 2h progress TTL — false escalations cost one human look
// (parking never destroys state), so the default errs toward waiting —
// and a 3-round NACK cap. Now is the clock; tests inject one so a pass
// never sleeps. (No tail-bound knob here: checkpoint/replay bounds live
// in the journal package, which the watchdog reads through Replay.)
type Config struct {
	// TTL is the maximum age of the newest progress signal before a
	// claim is escalated as stale. Zero means DefaultTTL.
	TTL time.Duration
	// RoundCap is the number of identical consecutive verdicts with no
	// intervening push that parks the issue. Zero means DefaultRoundCap.
	RoundCap int
	// Now is the evaluation clock. Nil means time.Now.
	Now func() time.Time
}

// The default thresholds. The watch flags default to these same
// constants, so the two cannot drift (add-run-journal-followups D4).
const (
	DefaultTTL      = 2 * time.Hour
	DefaultRoundCap = 3
)

func (c Config) withDefaults() Config {
	if c.TTL <= 0 {
		c.TTL = DefaultTTL
	}
	if c.RoundCap <= 0 {
		c.RoundCap = DefaultRoundCap
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

// Escalation is one parking decision for a target's sibling state dir.
// It is data only: this package never applies it — the applier (foundry
// dispatch watch) turns it into label + comment + one journal escalation
// entry, at most once per EpisodeID.
type Escalation struct {
	// Issue is the issue number the claim belongs to, as it appears in
	// the lease file name. Empty means a target-level evaluation
	// failure, which the applier must surface rather than skip.
	Issue string
	// EpisodeID is the deterministic idempotency key: stable across
	// passes over unchanged state, split by any progress or loop
	// change (see the schemes at their construction sites).
	EpisodeID string
	// Kind is KindStale or KindNackLoop.
	Kind string
	// Reason is a diagnosable human-readable summary; evaluation
	// failures are prefixed "evaluation error:".
	Reason string
	// Evidence carries the detail a human needs: timestamps, source
	// paths, and the NACK round history.
	Evidence []string
}

// EscalationEventID returns the journal event ID the applier must use
// when recording an escalation for episodeID (kind "escalation"), so
// Evaluate's dedupe and the applier's write agree on one string.
func EscalationEventID(episodeID string) string {
	return "escalation:" + episodeID
}

// Evaluate runs one watchdog pass over the given sibling state
// directories and returns the escalations to apply. It never returns an
// error: unreadable state becomes a fail-closed decision, so callers
// can only distinguish "nothing to do" by an empty result. Each state
// dir is evaluated locally and sequentially (design D4).
func Evaluate(cfg Config, stateDirs ...string) []Escalation {
	cfg = cfg.withDefaults()
	var out []Escalation
	seen := make(map[string]bool)
	for _, stateDir := range stateDirs {
		for _, d := range evaluateTarget(cfg, stateDir) {
			key := stateDir + "\x00" + d.EpisodeID
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, d)
		}
	}
	return out
}

// evaluateTarget scans every claim (lease file) under <state>/jobs/.
// A missing jobs directory means the target never claimed anything:
// nothing to evaluate, not a failure.
func evaluateTarget(cfg Config, stateDir string) []Escalation {
	jobsDir := filepath.Join(stateDir, "jobs")
	des, err := os.ReadDir(jobsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		// Fail-closed: claims exist or may exist but cannot be
		// listed. The empty Issue marks this as target-level.
		return []Escalation{failClosed("", filepath.Base(stateDir),
			"cannot list claims under "+jobsDir+": "+err.Error(),
			[]string{stateDir, jobsDir})}
	}
	var out []Escalation
	for _, de := range des {
		name := de.Name()
		if !strings.HasSuffix(name, ".base") {
			continue
		}
		issue := strings.TrimSuffix(name, ".base")
		if issue == "" {
			continue
		}
		out = append(out, evaluateClaim(cfg, stateDir, issue)...)
	}
	return out
}

// failClosed builds the single fail-closed decision for state that
// could not be evaluated. The episode keys on leaseKey — the lease
// mtime when known, because a lease touch is the one progress signal
// the applier's own escalation write cannot shift — so re-passes over
// unchanged broken state dedupe against the recorded escalation, while
// any lease touch starts a new episode.
func failClosed(issue, leaseKey, reason string, evidence []string) Escalation {
	return Escalation{
		Issue:     issue,
		EpisodeID: "stale:" + issue + ":" + leaseKey,
		Kind:      KindStale,
		Reason:    "evaluation error: " + reason,
		Evidence:  evidence,
	}
}

// joinErrors flattens gathered evaluation errors into one diagnosable
// Reason clause.
func joinErrors(errs []error) string {
	parts := make([]string, len(errs))
	for i, e := range errs {
		parts[i] = e.Error()
	}
	return strings.Join(parts, "; ")
}

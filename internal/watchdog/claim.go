package watchdog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

// claimState is the evidence gathered for one claim in one pass.
type claimState struct {
	leaseTime time.Time

	journalMtime    time.Time
	hasJournalMtime bool
	headTime        time.Time
	hasHead         bool
	newestEntrySeq  uint64
	newestEntryTS   time.Time
	hasNewestEntry  bool

	rounds []round // verdict entries in sequence order

	recorded map[string]bool // escalation event IDs already in the journal
	replayOK bool            // recorded is trustworthy only when true
}

// evaluateClaim evaluates one claim: a jobs/<issue>.base lease whose
// worktree exists. A lease without its worktree is not a claim (the
// claim command already refuses that state for human inspection) and is
// skipped; every other unreadable or undecidable state yields exactly
// one fail-closed decision instead of a healthy read.
func evaluateClaim(cfg Config, stateDir, issue string) []Escalation {
	leasePath := filepath.Join(stateDir, "jobs", issue+".base")
	wtPath := filepath.Join(stateDir, "worktrees", "job-"+issue)

	lfi, err := os.Stat(leasePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // raced away between listing and evaluation
		}
		return []Escalation{failClosed(issue, "unknown",
			"cannot stat lease "+leasePath+": "+err.Error(),
			[]string{leasePath, wtPath})}
	}
	leaseTime := lfi.ModTime()
	leaseKey := fmt.Sprintf("%d", leaseTime.Unix())
	evidence := []string{leasePath, wtPath}

	wfi, err := os.Stat(wtPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // lease without worktree: not a claim
		}
		return []Escalation{failClosed(issue, leaseKey,
			"cannot stat worktree "+wtPath+": "+err.Error(), evidence)}
	}
	if !wfi.IsDir() {
		return []Escalation{failClosed(issue, leaseKey,
			"worktree path "+wtPath+" is not a directory", evidence)}
	}
	if !lfi.Mode().IsRegular() {
		return []Escalation{failClosed(issue, leaseKey,
			"lease "+leasePath+" is not a regular file", evidence)}
	}

	st := claimState{leaseTime: leaseTime}
	var errs []error
	if b, rerr := os.ReadFile(leasePath); rerr != nil {
		errs = append(errs, fmt.Errorf("cannot read lease %s: %w", leasePath, rerr))
	} else if sha := strings.TrimSpace(string(b)); !validClaimSHA(sha) {
		errs = append(errs, fmt.Errorf("lease %s holds invalid claim sha %q", leasePath, sha))
	}
	errs = append(errs, gatherJournal(&st, stateDir, issue)...)
	errs = append(errs, gatherHead(&st, wtPath)...)

	var out []Escalation
	if len(errs) > 0 {
		out = []Escalation{failClosed(issue, leaseKey, joinErrors(errs), evidence)}
	} else {
		if d := staleDecision(cfg, st, issue); d != nil {
			out = append(out, *d)
		}
		d, nerr := nackDecision(cfg, st, wtPath, issue)
		if nerr != nil {
			// The loop check itself failed: uncertainty supersedes
			// the partial conclusions above — one fail-closed
			// decision, not a mix of guesses.
			out = []Escalation{failClosed(issue, leaseKey, nerr.Error(), evidence)}
		} else if d != nil {
			out = append(out, *d)
		}
	}
	return dropRecorded(st, out)
}

// gatherJournal replays the issue's journal (progress evidence, round
// history, and the recorded-escalation set) and stats the log file for
// its mtime, which counts as progress even for entries whose wall-clock
// story the replay cannot tell.
func gatherJournal(st *claimState, stateDir, issue string) []error {
	log, err := journal.Open(stateDir, issue)
	if err != nil {
		return []error{fmt.Errorf("journal open: %w", err)}
	}
	var errs []error
	entries, quarantined, err := log.Replay()
	if err != nil {
		errs = append(errs, fmt.Errorf("journal replay: %w", err))
	} else {
		st.replayOK = true
		st.recorded = make(map[string]bool, len(entries))
		for _, e := range entries {
			if e.Kind == "escalation" && e.EventID != "" {
				st.recorded[e.EventID] = true
			}
		}
		if len(quarantined) > 0 {
			// Boundary validation (D5): a quarantined record may be
			// the escalation or verdict this pass depends on — the
			// state is undecidable, so it parks.
			errs = append(errs, fmt.Errorf("%d malformed journal entries quarantined at %s",
				len(quarantined), log.QuarantinePath()))
		}
		for _, e := range entries {
			ts, terr := time.Parse(time.RFC3339, e.TS)
			if terr != nil {
				errs = append(errs, fmt.Errorf("journal entry seq=%d has invalid timestamp %q",
					e.Seq, e.TS))
				continue
			}
			if !st.hasNewestEntry || ts.After(st.newestEntryTS) {
				st.newestEntrySeq, st.newestEntryTS, st.hasNewestEntry = e.Seq, ts, true
			}
			if e.Kind == "verdict" {
				r, rerr := parseRound(e, ts)
				if rerr != nil {
					errs = append(errs, rerr)
					continue
				}
				st.rounds = append(st.rounds, r)
			}
		}
	}
	if fi, serr := os.Stat(log.Path()); serr == nil {
		st.journalMtime, st.hasJournalMtime = fi.ModTime(), true
	} else if !os.IsNotExist(serr) {
		errs = append(errs, fmt.Errorf("cannot stat journal %s: %w", log.Path(), serr))
	}
	return errs
}

// gatherHead reads the claimed worktree's HEAD commit time — local git
// only, no GitHub API.
func gatherHead(st *claimState, wtPath string) []error {
	out, err := execx.Capture("", "git", "-C", wtPath, "log", "-1", "--format=%cI")
	if err != nil {
		return []error{fmt.Errorf("worktree git log: %w", err)}
	}
	s := strings.TrimSpace(out)
	if s == "" {
		return []error{fmt.Errorf("worktree %s has no commit", wtPath)}
	}
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return []error{fmt.Errorf("worktree HEAD commit date %q: %w", s, err)}
	}
	st.headTime, st.hasHead = ts, true
	return nil
}

// staleDecision returns a KindStale decision when the newest progress
// signal is older than cfg.TTL, or nil for an active claim.
//
// Episode ID: "stale:<issue>:<lastProgressUnix>" — deterministic from
// the evidence alone, stable while the claim stays stale, and split by
// any progress (a new lastProgressUnix is a new episode, so a claim
// that moves again and later goes stale earns a fresh comment).
func staleDecision(cfg Config, st claimState, issue string) *Escalation {
	type source struct {
		label string
		ts    time.Time
	}
	sources := make([]source, 0, 4)
	if st.hasNewestEntry {
		sources = append(sources, source{fmt.Sprintf("journal entry seq=%d", st.newestEntrySeq), st.newestEntryTS})
	}
	if st.hasJournalMtime {
		sources = append(sources, source{"journal file mtime", st.journalMtime})
	}
	if st.hasHead {
		sources = append(sources, source{"worktree HEAD commit", st.headTime})
	}
	sources = append(sources, source{"lease mtime", st.leaseTime})

	newest := sources[0]
	for _, s := range sources[1:] {
		if s.ts.After(newest.ts) {
			newest = s
		}
	}
	age := cfg.Now().Sub(newest.ts)
	if age <= cfg.TTL {
		return nil // active claim: untouched
	}

	evidence := make([]string, 0, len(sources)+1)
	for _, s := range sources {
		evidence = append(evidence, fmt.Sprintf("%s: %s", s.label, s.ts.Format(time.RFC3339Nano)))
	}
	evidence = append(evidence, fmt.Sprintf("last progress: %s at %s (age %s > ttl %s)",
		newest.label, newest.ts.Format(time.RFC3339Nano), age.Round(time.Second), cfg.TTL))
	return &Escalation{
		Issue:     issue,
		EpisodeID: fmt.Sprintf("stale:%s:%d", issue, newest.ts.Unix()),
		Kind:      KindStale,
		Reason:    fmt.Sprintf("no progress for %s (ttl %s)", age.Round(time.Second), cfg.TTL),
		Evidence:  evidence,
	}
}

// dropRecorded filters decisions whose escalation the journal already
// holds — the exactly-once precondition, applied whenever replay
// succeeded (when replay failed the claim already failed closed and
// there is nothing trustworthy to filter against).
func dropRecorded(st claimState, decs []Escalation) []Escalation {
	if !st.replayOK || len(decs) == 0 {
		return decs
	}
	out := make([]Escalation, 0, len(decs))
	for _, d := range decs {
		if st.recorded[EscalationEventID(d.EpisodeID)] {
			continue
		}
		out = append(out, d)
	}
	return out
}

// validClaimSHA accepts what the claim command writes: a full
// hex Git object ID (40 for sha1, 64 for sha256 repos).
func validClaimSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

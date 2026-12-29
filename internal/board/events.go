package board

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/allentv/foundry/internal/journal"
)

// eventsRoute is the read-only event-history endpoint the drawer's
// timeline reads (spec: execution-graph — "one GET endpoint that
// returns the recorded journal events for a task's bound children"):
// journal reads only, no collect, no spawn, no mutation. It is not an
// allowlist row because it mutates nothing.
const eventsRoute = "/api/board/events"

// eventsCap bounds one response to the newest entries after the merge,
// on top of journal retention's own 720 h bound.
const eventsCap = 200

// wireEvent is one projected journal entry: a factory-vocabulary kind
// and a timestamp — nothing else ever serializes here (spec: "kind and
// a timestamp only — no raw command arguments, no log paths, no engine
// names"; journal payloads carry argv and excerpts and are dropped
// whole).
type wireEvent struct {
	TS   string `json:"ts"`
	Kind string `json:"kind"`
}

// eventKinds is the factory-vocabulary whitelist. Anything else in a
// journal projects as "event" rather than being echoed — kind strings
// are data too, so unknown ones never reach the client verbatim.
var eventKinds = map[string]bool{
	"comment":    true,
	"verdict":    true,
	"label":      true,
	"escalation": true,
}

// wireEvents is the endpoint payload; Events is always a non-nil
// array so an empty history reads as [] and the client can render its
// "no recorded history" state from absence, not from null.
type wireEvents struct {
	Events []wireEvent `json:"events"`
}

// handleEvents serves GET
// /api/board/events?repo=<owner/repo>&issue=<n>[&children=<owner/repo#N,…>].
// Malformed parameters answer 400; a repo outside the configured
// targets answers 404 before any state is read. The root issue's own
// journal plus each named child's are read read-only through
// journal.Read (which never creates state), projected, merged by
// timestamp, and capped to the newest eventsCap entries.
func (s *server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeRefusal(w, http.StatusMethodNotAllowed, "the event history accepts GET only")
		return
	}
	s.refreshTargets(false)
	targets := s.targetsSnapshot()

	repo := r.URL.Query().Get("repo")
	if !validRepoShape(repo) {
		writeRefusal(w, http.StatusBadRequest, "malformed repo: "+repo)
		return
	}
	root, ok := targetFor(targets, repo)
	if !ok {
		writeRefusal(w, http.StatusNotFound, "unknown target: "+repo)
		return
	}
	issue := r.URL.Query().Get("issue")
	if !validIssueNum(issue) {
		writeRefusal(w, http.StatusBadRequest, "malformed issue: "+issue)
		return
	}

	// The root issue plus the children the drawer's own board payload
	// already declared bound — validated against the configured targets
	// exactly as strictly as the root, so an unknown repo in the list
	// refuses the request before any read.
	type slot struct {
		target Target
		issue  string
	}
	slots := []slot{{root, issue}}
	if raw := r.URL.Query().Get("children"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			childRepo, childIssue, cut := strings.Cut(part, "#")
			if !cut || !validRepoShape(childRepo) || !validIssueNum(childIssue) {
				writeRefusal(w, http.StatusBadRequest, "malformed child ref: "+part)
				return
			}
			ct, ok := targetFor(targets, childRepo)
			if !ok {
				writeRefusal(w, http.StatusNotFound, "unknown target: "+childRepo)
				return
			}
			slots = append(slots, slot{ct, childIssue})
		}
	}

	events := make([]wireEvent, 0, eventsCap)
	for _, sl := range slots {
		entries, err := journal.Read(journal.StateDir(sl.target.Dir), sl.issue)
		if err != nil {
			writeRefusal(w, http.StatusInternalServerError, "cannot read the event history")
			return
		}
		for _, e := range entries {
			if !eventKinds[e.Kind] {
				events = append(events, wireEvent{TS: e.TS, Kind: "event"})
				continue
			}
			events = append(events, wireEvent{TS: e.TS, Kind: e.Kind})
		}
	}
	// Merged order: oldest to newest by timestamp (RFC3339 compares
	// lexicographically); sort is stable so equal timestamps keep the
	// root-before-children input order — deterministic for a fixed query.
	sort.SliceStable(events, func(i, j int) bool { return events[i].TS < events[j].TS })
	if len(events) > eventsCap {
		events = events[len(events)-eventsCap:]
	}
	writeJSON(w, http.StatusOK, wireEvents{Events: events})
}

// validRepoShape accepts exactly owner/repo with non-empty halves.
func validRepoShape(repo string) bool {
	if repo == "" {
		return false
	}
	owner, name, ok := strings.Cut(repo, "/")
	return ok && owner != "" && name != "" && !strings.Contains(name, "/")
}

// validIssueNum accepts a positive decimal issue number.
func validIssueNum(issue string) bool {
	n, err := strconv.Atoi(issue)
	return err == nil && n > 0
}

// targetFor finds the configured target with exactly this slug.
func targetFor(targets []Target, repo string) (Target, bool) {
	for _, t := range targets {
		if t.Repo == repo {
			return t, true
		}
	}
	return Target{}, false
}

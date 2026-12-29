package board

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/allentv/foundry/webui"
)

// CollectFunc gathers the factory state of the configured targets.
// Production wires CollectAll; tests inject a fixture collector so the
// handlers run through httptest with zero I/O.
type CollectFunc func(targets []Target) ([]TargetState, error)

// server serves the board's routes: the JSON projection at /api/board,
// the action verbs of the allowlist table at /api/board/actions/ (the
// enumerated spawn-through-CLI carve-out of the read-only guarantee),
// the read-only directory listing at /api/board/fs (the onboarding
// picker's navigation), the read-only per-task event history at
// /api/board/events (journal reads projected to factory vocabulary),
// and the embedded UI (dist bundle) at / plus its
// asset paths, 404 elsewhere. It holds no engine state, runs no mutating gh/git command
// itself — an accepted action spawns the foundry CLI detached through
// the spawn seam — and reaches GitHub/git read-only through the
// collectors' allowlist.
type server struct {
	mu sync.RWMutex
	// targets is the live set, swapped wholesale by refreshTargets
	// (never mutated in place); regStamp is the registry version it
	// was last resolved from.
	targets  []Target
	regStamp regStamp
	collect  CollectFunc
	spawn    SpawnFunc
}

// newServer builds the handler around the given targets, collector, and
// spawn seam (production: spawnCLI).
func newServer(targets []Target, collect CollectFunc, spawn SpawnFunc) *server {
	return &server{
		targets:  targets,
		regStamp: stampRegistry(),
		collect:  collect,
		spawn:    spawn,
	}
}

// handler returns the server's route mux.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/board", s.handleBoard)
	mux.HandleFunc(actionRoute, s.handleAction)
	mux.HandleFunc(fsRoute, s.handleFS)
	mux.HandleFunc(eventsRoute, s.handleEvents)
	mux.HandleFunc("/", s.handleIndex)
	return mux
}

// The /api/board wire shape (pinned contract): columns in display order,
// tasks carrying identity, title, column, progress, and their drawer
// children, and the additive targets key — the configured slugs, sorted,
// from which the screens pick (factory-ui: "Screens know the configured
// targets"; no second read endpoint exists). Every key is factory
// vocabulary — nothing engine-derived is ever marshaled here.
type wireBoard struct {
	Columns []string   `json:"columns"`
	Tasks   []wireTask `json:"tasks"`
	Targets []string   `json:"targets"`
}

// wireTask is one board card. The card's board tier is id/title/column/
// progress; children (with park reasons and receipts) feed the drawer;
// createdAt is the root issue's creation time, omitted when unknown
// (omitempty, F2's card age).
type wireTask struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Column    Column      `json:"column"`
	Progress  Progress    `json:"progress"`
	Children  []wireChild `json:"children"`
	CreatedAt string      `json:"createdAt,omitempty"`
}

// wireChild is one drawer row. Core keys are always present: parkReasons
// and labels are arrays (empty when none), receipt and prUrl strings
// (empty when none) — labels carries the factory queue/verdict vocabulary
// of the issue plus its linked PR, prUrl the linked PR's URL (design
// decision #8, both additive for the drawer only). The age stamps are
// additive and omitted when unknown (omitempty): parkedAt while Parked
// (F34), prOpenedAt/mergedAt from the linked PR (F86).
type wireChild struct {
	ID          string   `json:"id"`
	Repo        string   `json:"repo"`
	Title       string   `json:"title"`
	Column      Column   `json:"column"`
	ParkReasons []string `json:"parkReasons"`
	Receipt     string   `json:"receipt"`
	Labels      []string `json:"labels"`
	PRURL       string   `json:"prUrl"`
	ParkedAt    string   `json:"parkedAt,omitempty"`
	PROpenedAt  string   `json:"prOpenedAt,omitempty"`
	MergedAt    string   `json:"mergedAt,omitempty"`
}

// handleBoard serves the JSON board: columns in display order, tasks
// sorted by column display order then id so the response is deterministic.
func (s *server) handleBoard(w http.ResponseWriter, r *http.Request) {
	// Pick up any registry change (accepted target action, terminal
	// edit) before projecting; the stat is the poll's only extra cost
	// when nothing changed.
	s.refreshTargets(false)
	targets := s.targetsSnapshot()
	states, err := s.collect(targets)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	board := buildBoard(states)
	board.Targets = make([]string, 0, len(targets))
	for _, t := range targets {
		board.Targets = append(board.Targets, t.Repo)
	}
	sort.Strings(board.Targets)
	// json.Marshal's default HTML escaping is required here: titles are
	// untrusted text and must reach the browser escaped, never as markup.
	body, err := json.Marshal(board)
	if err != nil {
		http.Error(w, "allentv-foundry: cannot encode board", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(body)
}

// bundleTypes maps the extensions the Vite build emits to the content
// types they are served with; anything else is an unknown route (404) or
// falls through as an opaque download.
var bundleTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".map":   "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".ico":   "image/x-icon",
	".woff":  "font/woff",
	".woff2": "font/woff2",
}

// handleIndex serves the embedded dist bundle: index.html at / and
// /index.html, the emitted asset files under their own paths, and 404 on
// every path the bundle does not contain (no other routes exist).
func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || name == "index.html" {
		name = "dist/index.html"
	} else {
		name = "dist/" + name
	}
	body, err := fs.ReadFile(webui.Dist, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct, ok := bundleTypes[path.Ext(name)]
	if !ok {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(body)
}

// buildBoard projects collected state into the wire payload: columns from
// ColumnOrder, tasks ordered by column display order then id.
func buildBoard(states []TargetState) wireBoard {
	cols := ColumnOrder()
	columns := make([]string, len(cols))
	for i, c := range cols {
		columns[i] = string(c)
	}

	tasks := Aggregate(states, ParseBindings(states))
	sort.SliceStable(tasks, func(i, j int) bool {
		ri, rj := columnRank[tasks[i].Column], columnRank[tasks[j].Column]
		if ri != rj {
			return ri < rj
		}
		return taskID(tasks[i]) < taskID(tasks[j])
	})

	out := wireBoard{Columns: columns, Tasks: make([]wireTask, 0, len(tasks))}
	for _, t := range tasks {
		out.Tasks = append(out.Tasks, wireTask{
			ID:        taskID(t),
			Title:     t.Title,
			Column:    t.Column,
			Progress:  t.Progress,
			Children:  wireChildren(t.Children),
			CreatedAt: t.CreatedAt,
		})
	}
	return out
}

// taskID is a card's identity: the root issue's owner/repo#N ref.
func taskID(t Task) string {
	return IssueRef{Repo: t.Repo, Number: t.Number}.String()
}

// wireChildren shapes the drawer rows: the child's identity is its issue
// number ref ("#N") shown beside its home repo.
func wireChildren(children []Child) []wireChild {
	out := make([]wireChild, 0, len(children))
	for _, c := range children {
		reasons := c.ParkReasons
		if reasons == nil {
			reasons = []string{}
		}
		labels := c.Labels
		if labels == nil {
			labels = []string{}
		}
		out = append(out, wireChild{
			ID:          "#" + strconv.Itoa(c.Number),
			Repo:        c.Repo,
			Title:       c.Title,
			Column:      c.Column,
			ParkReasons: reasons,
			Receipt:     c.Receipt,
			Labels:      labels,
			PRURL:       c.PRURL,
			ParkedAt:    c.ParkedAt,
			PROpenedAt:  c.PROpenedAt,
			MergedAt:    c.MergedAt,
		})
	}
	return out
}

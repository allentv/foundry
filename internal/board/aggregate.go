package board

import (
	"slices"
	"sort"
	"strconv"
	"strings"
)

// DoneCap is how many of the most recently completed tasks the Done column
// keeps (spec: "The Done column is capped at the 20 most recently completed
// tasks").
const DoneCap = 20

// Progress is the card's k/m progress chip: children in Done over the
// total number of children.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// Child is one bound issue as the drawer shows it: its own column, the
// latest park reasons when it sits in Parked, the receipt (the linked PR
// body, trimmed) or empty, the factory queue/verdict labels it carries
// (its own plus its linked PR's), and the linked PR's URL or empty. The
// optional timestamps (omitempty) carry the ages F34/F86 render: the
// parked-at stamp while Parked, the linked PR's creation and merge.
type Child struct {
	Repo        string   `json:"repo"`
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	Column      Column   `json:"column"`
	ParkReasons []string `json:"parkReasons,omitempty"`
	Receipt     string   `json:"receipt,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	PRURL       string   `json:"prUrl,omitempty"`
	ParkedAt    string   `json:"parkedAt,omitempty"`
	PROpenedAt  string   `json:"prOpenedAt,omitempty"`
	MergedAt    string   `json:"mergedAt,omitempty"`
}

// Task is one board card: a task's identity (the root issue), title,
// progress chip, column (its weakest child's), and its children for the
// drawer. Multi-repo tasks are one card, never fragments. CreatedAt is
// the root issue's creation time (omitempty) — the card-age anchor F2's
// meta line renders.
type Task struct {
	Repo        string   `json:"repo"`
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	Column      Column   `json:"column"`
	Progress    Progress `json:"progress"`
	Children    []Child  `json:"children"`
	CreatedAt   string   `json:"createdAt,omitempty"`
	CompletedAt string   `json:"completedAt,omitempty"`
}

// Chip renders the progress chip, e.g. "1/3".
func (t Task) Chip() string {
	return strconv.Itoa(t.Progress.Done) + "/" + strconv.Itoa(t.Progress.Total)
}

// Aggregate turns bindings over collected state into board cards (spec:
// "Task column is the weakest child, with parked override", "Cards carry
// progress at a glance"). Each child is projected into its column; the
// task takes its weakest child's column under the blocking order Parked <
// Inbox < Ready < In progress < In review < Done, so a task is Done only
// when every child is Done. Afterward the Done column keeps only the
// DoneCap most recently completed tasks.
func Aggregate(states []TargetState, bindings []Binding) []Task {
	byRepo := map[string]TargetState{}
	for _, st := range states {
		byRepo[st.Repo] = st
	}

	tasks := make([]Task, 0, len(bindings))
	for _, b := range bindings {
		rootState, ok := byRepo[b.Root.Repo]
		if !ok {
			continue
		}
		rootIssue, ok := rootState.Issue(b.Root.Number)
		if !ok {
			continue
		}
		task := Task{
			Repo:      b.Root.Repo,
			Number:    b.Root.Number,
			Title:     rootIssue.Title,
			CreatedAt: rootIssue.CreatedAt,
			Progress:  Progress{Total: len(b.Children)},
		}
		for _, cref := range b.Children {
			cst, ok := byRepo[cref.Repo]
			if !ok {
				continue
			}
			ci, ok := cst.Issue(cref.Number)
			if !ok {
				continue
			}
			col := projectChild(cst, ci)
			child := Child{
				Repo:   cref.Repo,
				Number: cref.Number,
				Title:  ci.Title,
				Column: col,
				Labels: queueLabels(ci.Labels),
			}
			if col == ColumnParked {
				child.ParkReasons = append(child.ParkReasons, ci.Comments...)
				child.ParkedAt = ci.ParkedAt
			}
			if pr, ok := linkedPR(cst, cref.Number); ok {
				child.Receipt = strings.TrimSpace(pr.Body)
				child.PRURL = pr.URL
				child.PROpenedAt = pr.CreatedAt
				child.MergedAt = pr.MergedAt
				for _, l := range queueLabels(pr.Labels) {
					if !slices.Contains(child.Labels, l) {
						child.Labels = append(child.Labels, l)
					}
				}
			}
			if col == ColumnDone {
				task.Progress.Done++
			}
			if task.Column == "" || columnRank[col] < columnRank[task.Column] {
				task.Column = col
			}
			task.CompletedAt = later(task.CompletedAt, childCompletedAt(cst, ci))
			task.Children = append(task.Children, child)
		}
		tasks = append(tasks, task)
	}

	sort.Slice(tasks, func(i, j int) bool {
		ri, rj := columnRank[tasks[i].Column], columnRank[tasks[j].Column]
		if ri != rj {
			return ri < rj
		}
		if tasks[i].Column == ColumnDone && tasks[i].CompletedAt != tasks[j].CompletedAt {
			return newer(tasks[i].CompletedAt, tasks[j].CompletedAt)
		}
		if tasks[i].Repo != tasks[j].Repo {
			return tasks[i].Repo < tasks[j].Repo
		}
		return tasks[i].Number < tasks[j].Number
	})

	// Done tasks are sorted newest-completed first, so keeping the first
	// DoneCap of them applies the cap.
	out := make([]Task, 0, len(tasks))
	done := 0
	for _, t := range tasks {
		if t.Column == ColumnDone {
			if done >= DoneCap {
				continue
			}
			done++
		}
		out = append(out, t)
	}
	return out
}

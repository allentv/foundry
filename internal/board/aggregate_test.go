package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// bindingOf is shorthand for a single-binding literal.
func bindingOf(root IssueRef, children ...IssueRef) Binding {
	return Binding{Root: root, Children: children}
}

// Task 1.4 — every aggregation scenario from the spec: weakest child under
// the blocking order, parked override, all-done gate, and the k/m chip.
func TestAggregateWeakestChildScenarios(t *testing.T) {
	merged10 := PullRequest{Number: 5, State: StateMerged, HeadBranch: IssueBranch(10), MergedAt: "2026-12-01T00:00:00Z"}

	cases := []struct {
		name         string
		states       []TargetState
		binding      Binding
		wantColumn   Column
		wantProgress Progress
		wantChip     string
	}{
		{
			// Spec: children [Done, In progress] → the card sits in In
			// progress ("One repo lags the feature").
			name: "one repo lags the feature",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen}}, PRs: []PullRequest{merged10}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen}}, Branches: []string{IssueBranch(22)}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnInProgress,
			wantProgress: Progress{Done: 1, Total: 2},
			wantChip:     "1/2",
		},
		{
			// Spec: any child Parked → the whole feature sits in Parked.
			name: "a parked child surfaces the feature",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen}}, PRs: []PullRequest{merged10}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen, Labels: []string{LabelNeedsHuman}}}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnParked,
			wantProgress: Progress{Done: 1, Total: 2},
			wantChip:     "1/2",
		},
		{
			// Spec: every child has a merged PR → the card sits in Done.
			name: "fully merged feature",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen}}, PRs: []PullRequest{merged10}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen}}, PRs: []PullRequest{
					{Number: 6, State: StateMerged, HeadBranch: IssueBranch(22), MergedAt: "2026-12-02T00:00:00Z"},
				}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnDone,
			wantProgress: Progress{Done: 2, Total: 2},
			wantChip:     "2/2",
		},
		{
			// Spec: a parked child surfaces the whole feature even when a
			// sibling already merged.
			name: "parked beats done siblings",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen}}, PRs: []PullRequest{merged10}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen, Labels: []string{LabelNeedsHuman}}}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnParked,
			wantProgress: Progress{Done: 1, Total: 2},
			wantChip:     "1/2",
		},
		{
			name: "inbox weakest over ready",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen, Labels: []string{LabelReady}}}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen}}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnInbox,
			wantProgress: Progress{Done: 0, Total: 2},
			wantChip:     "0/2",
		},
		{
			name: "ready weakest over in review",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen, Labels: []string{LabelReady}}}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen}}, PRs: []PullRequest{
					{Number: 8, State: StateOpen, Labels: []string{LabelReview}, HeadBranch: IssueBranch(22)},
				}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnReady,
			wantProgress: Progress{Done: 0, Total: 2},
			wantChip:     "0/2",
		},
		{
			name: "in review weakest over done",
			states: []TargetState{
				{Repo: "acme/api", Issues: []Issue{{Number: 10, State: StateOpen}}, PRs: []PullRequest{merged10}},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen}}, PRs: []PullRequest{
					{Number: 8, State: StateOpen, Labels: []string{LabelReview}, HeadBranch: IssueBranch(22)},
				}},
			},
			binding:      bindingOf(IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnInReview,
			wantProgress: Progress{Done: 1, Total: 2},
			wantChip:     "1/2",
		},
		{
			// Spec: "WHEN a task has three children, one merged THEN its
			// card shows 1/3".
			name: "progress chip",
			states: []TargetState{
				{
					Repo:   "acme/api",
					Issues: []Issue{{Number: 10, State: StateOpen}, {Number: 11, State: StateOpen}},
					PRs:    []PullRequest{merged10},
				},
				{Repo: "acme/web", Issues: []Issue{{Number: 22, State: StateOpen}}},
			},
			binding: bindingOf(IssueRef{"acme/api", 10},
				IssueRef{"acme/api", 10}, IssueRef{"acme/api", 11}, IssueRef{"acme/web", 22}),
			wantColumn:   ColumnInbox,
			wantProgress: Progress{Done: 1, Total: 3},
			wantChip:     "1/3",
		},
		{
			// Task of one is still a task card with exactly one child.
			name:         "task of one",
			states:       []TargetState{st("acme/api", fac(7, "Solo", ""))},
			binding:      bindingOf(IssueRef{"acme/api", 7}, IssueRef{"acme/api", 7}),
			wantColumn:   ColumnInbox,
			wantProgress: Progress{Done: 0, Total: 1},
			wantChip:     "0/1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tasks := Aggregate(tc.states, []Binding{tc.binding})
			if len(tasks) != 1 {
				t.Fatalf("got %d tasks, want 1: %+v", len(tasks), tasks)
			}
			got := tasks[0]
			if got.Column != tc.wantColumn {
				t.Errorf("column = %q, want %q", got.Column, tc.wantColumn)
			}
			if got.Progress != tc.wantProgress {
				t.Errorf("progress = %+v, want %+v", got.Progress, tc.wantProgress)
			}
			if got.Chip() != tc.wantChip {
				t.Errorf("Chip() = %q, want %q", got.Chip(), tc.wantChip)
			}
			if len(got.Children) != tc.wantProgress.Total {
				t.Errorf("children = %d, want %d", len(got.Children), tc.wantProgress.Total)
			}
		})
	}
}

// Task 1.4 — the card carries the root's identity and title, children
// carry their home repos for the drawer, a parked child surfaces its park
// reasons, and receipts come from the linked PR body (trimmed).
func TestAggregateCardAndDrawerFields(t *testing.T) {
	states := []TargetState{
		{
			Repo: "acme/api",
			Issues: []Issue{{
				Number: 10, Title: "Ship widget", Body: "root body stays off the card",
				State: StateOpen, Labels: []string{LabelFactory},
				CreatedAt: "2026-12-10T09:00:00Z",
			}},
		},
		{
			Repo: "acme/web",
			Issues: []Issue{{
				Number: 22, Title: "Widget UI", State: StateOpen,
				Labels:   []string{LabelFactory, LabelNeedsHuman},
				Comments: []string{"needs a design decision", "waiting on copy"},
				ParkedAt: "2026-12-20T09:00:00Z",
			}},
			PRs: []PullRequest{{
				Number: 8, State: StateOpen, Labels: []string{LabelReview},
				HeadBranch: IssueBranch(22), Body: "  review receipt  ",
				CreatedAt: "2026-12-18T09:00:00Z",
				URL:       "https://github.com/acme/web/pull/8",
			}},
		},
	}
	tasks := Aggregate(states, []Binding{bindingOf(
		IssueRef{"acme/api", 10},
		IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22},
	)})
	if len(tasks) != 1 {
		t.Fatalf("got %d tasks, want 1", len(tasks))
	}
	task := tasks[0]
	if task.Repo != "acme/api" || task.Number != 10 || task.Title != "Ship widget" {
		t.Errorf("card identity = %s#%d %q", task.Repo, task.Number, task.Title)
	}
	if strings.Contains(task.Title, "root body") {
		t.Error("issue body leaked into the card")
	}
	if task.Column != ColumnParked {
		t.Errorf("column = %q, want Parked", task.Column)
	}
	if len(task.Children) != 2 {
		t.Fatalf("children = %+v, want 2", task.Children)
	}
	root, child := task.Children[0], task.Children[1]
	if root.Repo != "acme/api" || root.Column != ColumnInbox {
		t.Errorf("root child = %+v", root)
	}
	if child.Repo != "acme/web" || child.Column != ColumnParked {
		t.Errorf("bound child = %+v", child)
	}
	if len(child.ParkReasons) != 2 || child.ParkReasons[0] != "needs a design decision" {
		t.Errorf("parkReasons = %v", child.ParkReasons)
	}
	if child.Receipt != "review receipt" {
		t.Errorf("receipt = %q, want trimmed linked PR body", child.Receipt)
	}
	if want := []string{LabelNeedsHuman, LabelReview}; !slices.Equal(child.Labels, want) {
		t.Errorf("child labels = %v, want queue+verdict from issue and linked PR %v",
			child.Labels, want)
	}
	if child.PRURL != "https://github.com/acme/web/pull/8" {
		t.Errorf("child prUrl = %q, want the linked PR URL", child.PRURL)
	}
	if root.Receipt != "" {
		t.Errorf("root receipt = %q, want empty (no linked PR)", root.Receipt)
	}
	if len(root.Labels) != 0 || root.PRURL != "" {
		t.Errorf("root labels/prUrl = %v/%q, want empty (bare factory marker and no PR)",
			root.Labels, root.PRURL)
	}
	if len(root.ParkReasons) != 0 {
		t.Errorf("non-parked child has parkReasons: %v", root.ParkReasons)
	}
	// F2/F34/F86 stamps: root createdAt on the card, the parked child's
	// newest park-reason time, the linked PR's creation (still open, so
	// no merge time); the unparked child surfaces no park timestamp.
	if task.CreatedAt != "2026-12-10T09:00:00Z" {
		t.Errorf("task createdAt = %q, want 2026-12-10T09:00:00Z", task.CreatedAt)
	}
	if child.ParkedAt != "2026-12-20T09:00:00Z" {
		t.Errorf("parked child parkedAt = %q, want 2026-12-20T09:00:00Z", child.ParkedAt)
	}
	if child.PROpenedAt != "2026-12-18T09:00:00Z" || child.MergedAt != "" {
		t.Errorf("child prOpenedAt/mergedAt = %q/%q, want the open PR's creation and no merge",
			child.PROpenedAt, child.MergedAt)
	}
	if root.ParkedAt != "" || root.PROpenedAt != "" || root.MergedAt != "" {
		t.Errorf("unparked child without PR has timestamps: %q/%q/%q",
			root.ParkedAt, root.PROpenedAt, root.MergedAt)
	}
}

// F86 wire stamps on merged children: the linked PR's createdAt and
// mergedAt surface; a child with no linked PR carries neither key's value.
func TestAggregateChildPRTimestamps(t *testing.T) {
	states := []TargetState{
		{
			Repo: "acme/api",
			Issues: []Issue{
				{Number: 10, Title: "Ship widget", State: StateOpen, Labels: []string{LabelFactory}},
				{Number: 11, Title: "Lagging child", State: StateOpen, Labels: []string{LabelFactory}},
			},
			PRs: []PullRequest{{
				Number: 5, State: StateMerged, HeadBranch: IssueBranch(10),
				CreatedAt: "2026-12-10T09:00:00Z", MergedAt: "2026-12-12T10:00:00Z",
			}},
			Branches: []string{"main"},
		},
	}
	tasks := Aggregate(states, []Binding{bindingOf(
		IssueRef{"acme/api", 10},
		IssueRef{"acme/api", 10}, IssueRef{"acme/api", 11},
	)})
	if len(tasks) != 1 || len(tasks[0].Children) != 2 {
		t.Fatalf("tasks = %+v, want one task with two children", tasks)
	}
	mergedChild, plainChild := tasks[0].Children[0], tasks[0].Children[1]
	if mergedChild.Number != 10 || mergedChild.Column != ColumnDone {
		t.Fatalf("first child = %+v, want the merged #10 in Done", mergedChild)
	}
	if mergedChild.PROpenedAt != "2026-12-10T09:00:00Z" {
		t.Errorf("merged child prOpenedAt = %q, want the PR's createdAt", mergedChild.PROpenedAt)
	}
	if mergedChild.MergedAt != "2026-12-12T10:00:00Z" {
		t.Errorf("merged child mergedAt = %q, want the PR's mergedAt", mergedChild.MergedAt)
	}
	if plainChild.PROpenedAt != "" || plainChild.MergedAt != "" || plainChild.ParkedAt != "" {
		t.Errorf("child without PR/park has timestamps: %+v", plainChild)
	}
}

// Task 1.4 — task order follows the column display order, no matter what
// order bindings arrive in.
func TestAggregateFollowsColumnDisplayOrder(t *testing.T) {
	// One factory issue per column inside a single target state.
	state := TargetState{Repo: "acme/api"}
	bind := func(issue Issue, prs ...PullRequest) {
		state.Issues = append(state.Issues, issue)
		state.PRs = append(state.PRs, prs...)
	}
	bind(Issue{Number: 1, State: StateOpen}) // Inbox
	bind(Issue{Number: 2, State: StateOpen, Labels: []string{LabelFactory, LabelNeedsHuman}})
	bind(Issue{Number: 3, State: StateOpen, Labels: []string{LabelFactory, LabelReady}})
	bind(Issue{Number: 4, State: StateOpen, Labels: []string{LabelFactory}})
	state.Branches = []string{IssueBranch(4)} // #4 In progress
	bind(Issue{Number: 5, State: StateOpen, Labels: []string{LabelFactory}},
		PullRequest{Number: 1, State: StateOpen, Labels: []string{LabelReview}, HeadBranch: IssueBranch(5)}) // #5 In review
	bind(Issue{Number: 6, State: StateOpen, Labels: []string{LabelFactory}},
		PullRequest{Number: 2, State: StateMerged, HeadBranch: IssueBranch(6), MergedAt: "2026-12-01T00:00:00Z"}) // #6 Done

	// Scrambled binding order; the result must still follow display order.
	bindings := []Binding{
		bindingOf(IssueRef{"acme/api", 5}, IssueRef{"acme/api", 5}),
		bindingOf(IssueRef{"acme/api", 2}, IssueRef{"acme/api", 2}),
		bindingOf(IssueRef{"acme/api", 6}, IssueRef{"acme/api", 6}),
		bindingOf(IssueRef{"acme/api", 1}, IssueRef{"acme/api", 1}),
		bindingOf(IssueRef{"acme/api", 4}, IssueRef{"acme/api", 4}),
		bindingOf(IssueRef{"acme/api", 3}, IssueRef{"acme/api", 3}),
	}
	wantOrder := []struct {
		number int
		column Column
	}{
		{2, ColumnParked},
		{1, ColumnInbox},
		{3, ColumnReady},
		{4, ColumnInProgress},
		{5, ColumnInReview},
		{6, ColumnDone},
	}
	tasks := Aggregate([]TargetState{state}, bindings)
	if len(tasks) != len(wantOrder) {
		t.Fatalf("got %d tasks, want %d: %+v", len(tasks), len(wantOrder), tasks)
	}
	for i, w := range wantOrder {
		if tasks[i].Number != w.number || tasks[i].Column != w.column {
			t.Errorf("tasks[%d] = #%d %q, want #%d %q",
				i, tasks[i].Number, tasks[i].Column, w.number, w.column)
		}
	}
}

// Task 1.4 — the Done column keeps the 20 most recently completed tasks:
// the oldest completed tasks drop off, Done orders newest-first by
// completion time, and non-Done tasks are untouched by the cap.
func TestAggregateDoneCapKeepsNewestTwenty(t *testing.T) {
	state := TargetState{Repo: "acme/api"}
	var bindings []Binding
	// 22 completed task-of-one issues, completed in ascending order.
	for i := range 22 {
		number := i + 1
		completed := fmt.Sprintf("2026-01-01T00:%02d:00Z", i)
		state.Issues = append(state.Issues, Issue{
			Number: number, State: StateClosed, ClosedAt: completed,
			Labels: []string{LabelFactory},
		})
		state.PRs = append(state.PRs, PullRequest{
			Number: 100 + number, State: StateMerged,
			HeadBranch: IssueBranch(number), MergedAt: completed,
		})
		bindings = append(bindings, bindingOf(
			IssueRef{"acme/api", number}, IssueRef{"acme/api", number}))
	}
	// One in-flight task must survive the cap untouched.
	web := TargetState{
		Repo:   "acme/web",
		Issues: []Issue{{Number: 50, State: StateOpen, Labels: []string{LabelFactory}}},
	}
	bindings = append(bindings, bindingOf(
		IssueRef{"acme/web", 50}, IssueRef{"acme/web", 50}))

	tasks := Aggregate([]TargetState{state, web}, bindings)
	if len(tasks) != DoneCap+1 {
		t.Fatalf("got %d tasks, want %d (20 done + 1 in flight)", len(tasks), DoneCap+1)
	}

	doneTasks := make([]Task, 0, DoneCap)
	for _, tk := range tasks {
		if tk.Column == ColumnDone {
			doneTasks = append(doneTasks, tk)
		}
		if tk.Number == 50 && tk.Column != ColumnInbox {
			t.Errorf("in-flight task column = %q, want Inbox", tk.Column)
		}
	}
	if len(doneTasks) != DoneCap {
		t.Fatalf("Done column holds %d tasks, want %d", len(doneTasks), DoneCap)
	}
	// Newest first: #22 down to #3; the two oldest (#1, #2) dropped.
	if doneTasks[0].Number != 22 || doneTasks[DoneCap-1].Number != 3 {
		t.Errorf("Done order spans #%d … #%d, want #22 … #3",
			doneTasks[0].Number, doneTasks[DoneCap-1].Number)
	}
	for _, tk := range tasks {
		if tk.Number == 1 || tk.Number == 2 {
			t.Errorf("oldest completed task #%d still on the board", tk.Number)
		}
	}
}

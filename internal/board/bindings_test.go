package board

import "testing"

// fac builds a factory-labeled issue for fixtures.
func fac(number int, title, body string, labels ...string) Issue {
	return Issue{
		Number: number,
		Title:  title,
		Body:   body,
		Labels: append([]string{LabelFactory}, labels...),
		State:  StateOpen,
	}
}

// st builds one target's state from its issues.
func st(repo string, issues ...Issue) TargetState {
	return TargetState{Repo: repo, Issues: issues}
}

// wantBinding asserts one binding's root and children.
func wantBinding(t *testing.T, b Binding, root IssueRef, children ...IssueRef) {
	t.Helper()
	if b.Root != root {
		t.Errorf("root = %s, want %s", b.Root, root)
	}
	if len(b.Children) != len(children) {
		t.Fatalf("children = %v, want %v", b.Children, children)
	}
	for i := range children {
		if b.Children[i] != children[i] {
			t.Errorf("children[%d] = %s, want %s", i, b.Children[i], children[i])
		}
	}
}

// Task 1.3 — a multi-repo feature collapses to one card: the root's body
// reference binds the labeled child, which never becomes its own card.
func TestBindingMultiRepoCollapse(t *testing.T) {
	bindings := ParseBindings([]TargetState{
		st("acme/api", fac(10, "Ship widget", "Implements acme/web#22.")),
		st("acme/web", fac(22, "Widget UI", "")),
	})
	if len(bindings) != 1 {
		t.Fatalf("got %d bindings, want 1: %+v", len(bindings), bindings)
	}
	wantBinding(t, bindings[0],
		IssueRef{"acme/api", 10},
		IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22})
}

// Task 1.3 — a factory issue no task binds is a task of one: exactly one
// child, itself.
func TestBindingLoneIssueIsTaskOfOne(t *testing.T) {
	bindings := ParseBindings([]TargetState{
		st("acme/api", fac(7, "Solo", "")),
	})
	if len(bindings) != 1 {
		t.Fatalf("got %d bindings, want 1: %+v", len(bindings), bindings)
	}
	wantBinding(t, bindings[0], IssueRef{"acme/api", 7}, IssueRef{"acme/api", 7})
}

// Task 1.3 — references outside configured targets, to unknown numbers,
// and to non-factory issues bind nothing; non-factory issues never become
// cards.
func TestBindingExternalAndUnknownRefsIgnored(t *testing.T) {
	// Configured targets: acme/api and acme/web only. other/repo is not a
	// target; acme/api#999 does not exist; acme/web#7 exists but is not
	// factory-labeled; myacme/api names an unknown repo.
	bindings := ParseBindings([]TargetState{
		st("acme/api",
			fac(10, "Root", "See other/repo#5, acme/api#999, acme/web#7, myacme/api#10."),
			// #7 exists in a configured target but is not factory-labeled.
			Issue{Number: 7, Title: "not factory", State: StateOpen},
		),
		st("acme/web",
			Issue{Number: 7, Title: "also not factory", State: StateOpen},
		),
	})
	if len(bindings) != 1 {
		t.Fatalf("got %d bindings, want 1: %+v", len(bindings), bindings)
	}
	wantBinding(t, bindings[0], IssueRef{"acme/api", 10}, IssueRef{"acme/api", 10})
}

// Task 1.3 — a bound child is excluded from standalone cards even though
// it carries a factory label itself.
func TestBindingBoundChildExcludedFromStandalone(t *testing.T) {
	bindings := ParseBindings([]TargetState{
		st("acme/api", fac(10, "Root", "Binds acme/web#22.")),
		st("acme/web", fac(22, "Child", "")),
	})
	for _, b := range bindings {
		if b.Root == (IssueRef{"acme/web", 22}) {
			t.Errorf("bound child became its own task: %+v", bindings)
		}
	}
}

// Task 1.3 — only root bodies bind: a bound child's own references are
// ignored (no nesting), so its referenced issue lands as its own task of
// one rather than a grandchild.
func TestBindingNoNesting(t *testing.T) {
	bindings := ParseBindings([]TargetState{
		st("acme/api", fac(10, "Root", "Binds acme/web#22.")),
		st("acme/web", fac(22, "Child", "Also needs acme/db#3.")),
		st("acme/db", fac(3, "Data half", "")),
	})
	if len(bindings) != 2 {
		t.Fatalf("got %d bindings, want 2 (root task + db task of one): %+v", len(bindings), bindings)
	}
	wantBinding(t, bindings[0],
		IssueRef{"acme/api", 10},
		IssueRef{"acme/api", 10}, IssueRef{"acme/web", 22})
	wantBinding(t, bindings[1], IssueRef{"acme/db", 3}, IssueRef{"acme/db", 3})
}

// Task 1.3 — root identity does not depend on processing order: a
// higher-numbered root binding a lower-numbered sibling in the same repo
// still wins, regardless of the order the states arrive in.
func TestBindingSameRepoRootNotOrderDependent(t *testing.T) {
	want := func(t *testing.T, states []TargetState) {
		t.Helper()
		bindings := ParseBindings(states)
		if len(bindings) != 1 {
			t.Fatalf("got %d bindings, want 1: %+v", len(bindings), bindings)
		}
		wantBinding(t, bindings[0],
			IssueRef{"acme/api", 30},
			IssueRef{"acme/api", 30}, IssueRef{"acme/api", 5})
	}
	root := st("acme/api",
		fac(30, "Epic", "Split into acme/api#5."),
		fac(5, "Half", ""),
	)
	childFirst := st("acme/api",
		fac(5, "Half", ""),
		fac(30, "Epic", "Split into acme/api#5."),
	)
	want(t, []TargetState{root})
	want(t, []TargetState{childFirst})
}

// Task 1.3 — mutual references are cycles: both sides fall back to tasks
// of one so neither card disappears.
func TestBindingMutualReferenceFallsBackToTasksOfOne(t *testing.T) {
	bindings := ParseBindings([]TargetState{
		st("acme/api",
			fac(1, "A", "See acme/api#2."),
			fac(2, "B", "See acme/api#1."),
		),
	})
	if len(bindings) != 2 {
		t.Fatalf("got %d bindings, want 2: %+v", len(bindings), bindings)
	}
	wantBinding(t, bindings[0], IssueRef{"acme/api", 1}, IssueRef{"acme/api", 1})
	wantBinding(t, bindings[1], IssueRef{"acme/api", 2}, IssueRef{"acme/api", 2})
}

// Task 1.3 — every reference in a body binds, deduplicated, in order.
func TestBodyRefsParsesAndDedupes(t *testing.T) {
	got := bodyRefs("Fixes acme/api#10 and acme/web#22, again acme/web#22; also (other/repo#3).")
	want := []IssueRef{{"acme/api", 10}, {"acme/web", 22}, {"other/repo", 3}}
	if len(got) != len(want) {
		t.Fatalf("bodyRefs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bodyRefs[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

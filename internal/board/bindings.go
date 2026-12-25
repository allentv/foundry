package board

import (
	"regexp"
	"sort"
	"strconv"
)

// IssueRef identifies one issue: its "owner/repo" and number.
type IssueRef struct {
	Repo   string
	Number int
}

// String renders the ref GitHub-style: owner/repo#N.
func (r IssueRef) String() string {
	return r.Repo + "#" + strconv.Itoa(r.Number)
}

// Binding is one task root and its children. Children always include the
// root issue itself, so a task of one is a binding with exactly one child.
type Binding struct {
	Root     IssueRef
	Children []IssueRef
}

// refPattern matches GitHub-style owner/repo#N references. The prefix group
// keeps matches from starting mid-identifier (myacme/api#10 names a
// different repo and simply will not resolve); a slash before the match is
// allowed so URL suffixes like github.com/acme/api#10 still count.
var refPattern = regexp.MustCompile(`(^|[^A-Za-z0-9._-])([A-Za-z0-9-]+/[A-Za-z0-9._-]+)#(\d+)`)

// bodyRefs returns the owner/repo#N references in a body, in order of
// appearance, deduplicated.
func bodyRefs(body string) []IssueRef {
	var out []IssueRef
	seen := map[IssueRef]bool{}
	for _, m := range refPattern.FindAllStringSubmatch(body, -1) {
		n, err := strconv.Atoi(m[3])
		if err != nil {
			continue
		}
		ref := IssueRef{Repo: m[2], Number: n}
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	return out
}

// ParseBindings resolves task identity from factory GitHub state (spec:
// "Task identity from factory GitHub state" and "Bindings restricted to
// configured factory targets").
//
// A binding's children are the root issue itself plus every owner/repo#N
// reference in the root's body that resolves to a factory-labeled issue in
// a configured target. Only roots' bodies bind: an issue another binding
// claims never contributes bindings of its own (no nesting), and any
// factory issue no binding claims is a task of one — a binding whose sole
// child is itself. Mutual references fall back to tasks of one so nothing
// disappears or loops.
func ParseBindings(states []TargetState) []Binding {
	entries := factoryIssues(states)
	if len(entries) == 0 {
		return nil
	}
	inScope := map[IssueRef]bool{}
	for _, e := range entries {
		inScope[e.ref] = true
	}

	// Candidate edges from every factory issue body; only edges out of
	// roots are honored when bindings are emitted below.
	edges := map[IssueRef][]IssueRef{}
	for _, e := range entries {
		for _, t := range bodyRefs(e.issue.Body) {
			if t == e.ref || !inScope[t] {
				continue
			}
			if !containsRef(edges[e.ref], t) {
				edges[e.ref] = append(edges[e.ref], t)
			}
		}
	}

	unresolved := map[IssueRef]bool{}
	for _, e := range entries {
		unresolved[e.ref] = true
	}

	var bindings []Binding
	for len(unresolved) > 0 {
		// Roots: unresolved issues no other unresolved issue references.
		var roots []IssueRef
		for _, e := range entries {
			if !unresolved[e.ref] || referencedFromUnresolved(e.ref, edges, unresolved) {
				continue
			}
			roots = append(roots, e.ref)
		}
		if len(roots) == 0 {
			// Reference cycle among the remainder: emit tasks of one.
			for _, e := range entries {
				if unresolved[e.ref] {
					bindings = append(bindings, Binding{Root: e.ref, Children: []IssueRef{e.ref}})
					delete(unresolved, e.ref)
				}
			}
			break
		}
		for _, r := range roots {
			children := append([]IssueRef{r}, edges[r]...)
			bindings = append(bindings, Binding{Root: r, Children: children})
			delete(unresolved, r)
			for _, t := range edges[r] {
				delete(unresolved, t)
			}
		}
	}

	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].Root.Repo != bindings[j].Root.Repo {
			return bindings[i].Root.Repo < bindings[j].Root.Repo
		}
		return bindings[i].Root.Number < bindings[j].Root.Number
	})
	return bindings
}

// issueEntry pairs a factory issue with its ref.
type issueEntry struct {
	ref   IssueRef
	issue Issue
}

// factoryIssues returns every factory-labeled issue across the targets,
// sorted by repo then number for deterministic parsing.
func factoryIssues(states []TargetState) []issueEntry {
	var out []issueEntry
	for _, st := range states {
		for _, is := range st.Issues {
			if hasLabel(is.Labels, LabelFactory) {
				out = append(out, issueEntry{
					ref:   IssueRef{Repo: st.Repo, Number: is.Number},
					issue: is,
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ref.Repo != out[j].ref.Repo {
			return out[i].ref.Repo < out[j].ref.Repo
		}
		return out[i].ref.Number < out[j].ref.Number
	})
	return out
}

// referencedFromUnresolved reports whether any unresolved factory issue's
// body references n.
func referencedFromUnresolved(n IssueRef, edges map[IssueRef][]IssueRef, unresolved map[IssueRef]bool) bool {
	for ref, targets := range edges {
		if ref == n || !unresolved[ref] {
			continue
		}
		if containsRef(targets, n) {
			return true
		}
	}
	return false
}

// containsRef reports whether refs contains r.
func containsRef(refs []IssueRef, r IssueRef) bool {
	for _, x := range refs {
		if x == r {
			return true
		}
	}
	return false
}

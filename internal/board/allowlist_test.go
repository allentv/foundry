package board

import "testing"

// Task 2.2 — the allowlist accepts exactly the read verbs the collectors
// use and the spec pins: gh list/view, GET/HEAD api, read-only git.
func TestReadOnlyAllowlistAccepts(t *testing.T) {
	cases := [][]string{
		{"gh", "issue", "list", "--state", "all", "--limit", "200", "--json", "number,title,body,labels,state,closedAt"},
		{"gh", "issue", "view", "42", "--json", "comments"},
		{"gh", "pr", "list", "--state", "open", "--json", "number,title"},
		{"gh", "pr", "view", "9"},
		{"gh", "label", "list", "--json", "name"},
		{"gh", "label", "view", "factory"},
		{"gh", "api", "repos/acme/api/issues/10"},
		{"gh", "api", "--method", "GET", "repos/acme/api/issues/10/comments"},
		{"gh", "api", "-X", "HEAD", "repos/acme/api"},
		{"git", "for-each-ref", "--format=%(refname:short)", "refs/heads"},
		{"git", "-C", "/src/api", "for-each-ref", "--format=%(refname:short)", "refs/heads"},
		{"git", "rev-parse", "HEAD"},
		{"git", "branch", "--list"},
		{"git", "branch", "-l", "foundry/*"},
		{"git", "status", "--porcelain"},
		{"git", "log", "-1"},
		{"git", "show", "HEAD"},
		{"git", "ls-remote", "origin"},
	}
	for _, args := range cases {
		if err := checkReadOnly(args[0], args[1:]); err != nil {
			t.Errorf("checkReadOnly(%q) = %v, want nil", args, err)
		}
	}
}

// Task 2.2 — the allowlist rejects mutations and anything unrecognized,
// fail-closed.
func TestReadOnlyAllowlistRejects(t *testing.T) {
	cases := []struct {
		args []string
		why  string
	}{
		{[]string{"gh", "issue", "edit", "42", "--add-label", "factory:ready"}, "issue edit mutates"},
		{[]string{"gh", "issue", "comment", "42", "--body", "hi"}, "issue comment mutates"},
		{[]string{"gh", "pr", "create", "--title", "x"}, "pr create mutates"},
		{[]string{"gh", "pr", "merge", "9"}, "pr merge mutates"},
		{[]string{"gh", "pr", "edit", "9", "--add-label", "factory:review"}, "pr edit mutates"},
		{[]string{"gh", "label", "create", "factory:x"}, "label create mutates"},
		{[]string{"gh", "api", "--method", "POST", "repos/acme/api/issues", "--field", "body=x"}, "POST api mutates"},
		{[]string{"gh", "api", "-X", "DELETE", "repos/acme/api/issues/10"}, "DELETE api mutates"},
		{[]string{"gh", "api", "--input", "-"}, "api with input implies POST"},
		{[]string{"gh", "api", "graphql", "-f", "query=x"}, "api graphql is always a POST"},
		{[]string{"git", "push", "origin", "HEAD"}, "git push mutates"},
		{[]string{"git", "commit", "-m", "x"}, "git commit mutates"},
		{[]string{"git", "branch", "feature/x"}, "branch create mutates"},
		{[]string{"git", "status"}, "not the pinned --porcelain form"},
		{[]string{"git", "rebase", "main"}, "unrecognized verb"},
		{[]string{"curl", "https://api.github.com/repos/acme/api"}, "unknown binary"},
		{[]string{"rm", "-rf", "/tmp/x"}, "unknown binary"},
		{[]string{"gh"}, "no verb"},
	}
	for _, tc := range cases {
		if err := checkReadOnly(tc.args[0], tc.args[1:]); err == nil {
			t.Errorf("checkReadOnly(%q) = nil, want rejection (%s)", tc.args, tc.why)
		}
	}
}

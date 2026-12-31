package contextpack

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Item is one piece of related work surfaced in the pack.
type Item struct {
	Source  string // "linked" | "cross-referenced" | "label-matched"
	Kind    string // "issue" | "pr"
	Number  int
	Title   string
	State   string
	URL     string
	Labels  []string // spec: each related item carries its labels
	Updated string   // label-matched items only; sorts newest-first
}

// line renders the bullet: source, kind, number, state, labels, title,
// URL — the spec scenario requires number, state, AND labels per item.
func (it Item) line() string {
	kind := "issue"
	if it.Kind == "pr" {
		kind = "pr"
	}
	s := fmt.Sprintf("- %s %s #%d (%s", it.Source, kind, it.Number,
		strings.ToLower(it.State))
	if len(it.Labels) > 0 {
		s += ", labels: " + strings.Join(it.Labels, ", ")
	}
	s += "): " + it.Title
	if it.URL != "" {
		s += " — " + it.URL
	}
	return s
}

// fetchIssue reads the current issue once for the pack (depth pack
// includes state; depth shallow stays byte-compatible with the old
// fetch step and is handled in Build).
func fetchIssue(deps Deps, target, issue string) (string, issueInfo, error) {
	raw, err := deps.Capture(target, "gh", "issue", "view", issue,
		"--json", "title,body,labels,state")
	if err != nil {
		return "", issueInfo{}, err
	}
	info, err := parseIssue(raw)
	if err != nil {
		return "", issueInfo{}, err
	}
	return raw, info, nil
}

// relatedWork assembles linked/cross-referenced items (one GraphQL
// query, hard-capped there) plus label-matched closed issues and merged
// PRs (two list queries per matched label, capped at limit per kind
// with the overflow counted). Labels are matched in sorted order and
// the merged list is ordered newest-first, so the result is
// deterministic for unchanged state.
func relatedWork(deps Deps, opts Options, slug string, labels []string) (relatedResult, error) {
	items, err := linkedWork(deps, opts, slug)
	if err != nil {
		return relatedResult{}, err
	}
	seen := map[string]bool{}
	for _, it := range items {
		seen[fmt.Sprintf("%s#%d", it.Kind, it.Number)] = true
	}

	omitted, err := labelMatched(deps, opts, slug, labels, opts.LimitOrDefault(), seen, &items)
	if err != nil {
		return relatedResult{}, err
	}
	return relatedResult{Items: items, Omitted: omitted}, nil
}

// relatedResult is one concept — the Related work section's content.
type relatedResult struct {
	Items   []Item
	Omitted int
}

// linkedWork runs the single GraphQL query covering linked
// (ConnectedEvent), closing (ClosedEvent closer), and cross-reference
// timeline events — all of them issue-side timeline entries;
// Issue.closingIssuesReferences does not exist (that field is on
// PullRequest).
func linkedWork(deps Deps, opts Options, slug string) ([]Item, error) {
	owner, name, ok := strings.Cut(slug, "/")
	if !ok {
		return nil, fmt.Errorf("bad repository slug %q", slug)
	}
	const query = `query($owner:String!,$name:String!,$number:Int!,$lim:Int!){
  repository(owner:$owner,name:$name){
    issue(number:$number){
      timelineItems(itemTypes:[CONNECTED_EVENT,CLOSED_EVENT,CROSS_REFERENCED_EVENT],first:$lim){
        nodes{
          __typename
          ... on ConnectedEvent{subject{
            ... on Issue{__typename number title state url labels(first:5){nodes{name}}}
            ... on PullRequest{__typename number title state url labels(first:5){nodes{name}}}
          }}
          ... on ClosedEvent{closer{
            ... on PullRequest{__typename number title state url labels(first:5){nodes{name}}}
          }}
          ... on CrossReferencedEvent{source{
            ... on Issue{__typename number title state url labels(first:5){nodes{name}}}
            ... on PullRequest{__typename number title state url labels(first:5){nodes{name}}}
          }}
        }
      }
    }
  }
}`
	out, err := deps.Capture(opts.Target, "gh", "api", "graphql",
		"-f", "query="+query,
		"-f", "owner="+owner,
		"-f", "name="+name,
		"-F", "number="+opts.Issue,
		"-F", "lim="+fmt.Sprint(opts.LimitOrDefault()))
	if err != nil {
		return nil, err
	}
	lim := opts.LimitOrDefault()

	var resp struct {
		Data struct {
			Repository struct {
				Issue *struct {
					TimelineItems struct {
						Nodes []gqlEvent `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		return nil, fmt.Errorf("graphql response: %w", err)
	}
	iss := resp.Data.Repository.Issue
	if iss == nil {
		return nil, nil
	}

	var items []Item
	for i, ev := range iss.TimelineItems.Nodes {
		if i >= lim {
			break
		}
		if tgt := ev.Subject; tgt != nil { // ConnectedEvent: explicit link
			items = append(items, tgt.item("linked", tgt.kind()))
		} else if tgt := ev.Closer; tgt != nil { // ClosedEvent: the PR that closed it
			items = append(items, tgt.item("linked", tgt.kind()))
		} else if tgt := ev.Source; tgt != nil { // CrossReferencedEvent
			items = append(items, tgt.item("cross-referenced", tgt.kind()))
		}
	}
	return items, nil
}

// gqlEvent is one timeline node: exactly one of subject/closer/source
// is populated, by event type (Connected/Closed/CrossReferenced).
type gqlEvent struct {
	Subject *gqlNode `json:"subject"`
	Closer  *gqlNode `json:"closer"`
	Source  *gqlNode `json:"source"`
}

// gqlNode is one node in the linked-work GraphQL response.
type gqlNode struct {
	Typename string `json:"__typename"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	State    string `json:"state"`
	URL      string `json:"url"`
	Labels   struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
}

func (n gqlNode) item(source, kind string) Item {
	labels := make([]string, 0, len(n.Labels.Nodes))
	for _, l := range n.Labels.Nodes {
		labels = append(labels, l.Name)
	}
	return Item{Source: source, Kind: kind, Number: n.Number,
		Title: n.Title, State: n.State, URL: n.URL, Labels: labels}
}

// kind maps the node's __typename to the pack's item vocabulary.
func (n gqlNode) kind() string {
	if n.Typename == "PullRequest" {
		return "pr"
	}
	return "issue"
}

// labelMatched appends label-matched closed issues and merged PRs to
// dst via two search queries — one per kind with a comma-OR label
// qualifier, so the union over ALL the issue's labels is exact (no
// label-count narrowing) — newest-first, capped at limit per kind.
// The returned omitted count is exact: total_count minus what was
// fetched, per kind. Duplicates against seen (linked work) are dropped.
func labelMatched(deps Deps, opts Options, slug string, labels []string, limit int, seen map[string]bool, dst *[]Item) (int, error) {
	if len(labels) == 0 {
		return 0, nil
	}
	sorted := append([]string(nil), labels...)
	sort.Strings(sorted)

	omitted := 0
	for _, kind := range []string{"issue", "pr"} {
		items, total, err := searchWork(deps, opts.Target, slug, kind, sorted, limit)
		if err != nil {
			return 0, fmt.Errorf("label search: %w", err)
		}
		if total > len(items) {
			omitted += total - len(items)
		}
		for _, it := range items {
			key := fmt.Sprintf("%s#%d", it.Kind, it.Number)
			if seen[key] {
				continue
			}
			seen[key] = true
			*dst = append(*dst, it)
		}
	}
	return omitted, nil
}

// searchWork queries GitHub's search API for label-matched work of one
// kind: `label:"a","b"` is comma-OR, so a single query covers every
// matched label and its total_count is the exact union size. Results
// are sorted newest-first (sort=updated) and bounded at limit.
func searchWork(deps Deps, target, slug, kind string, labels []string, limit int) ([]Item, int, error) {
	qualifier := make([]string, 0, len(labels))
	for _, l := range labels {
		qualifier = append(qualifier, `"`+strings.ReplaceAll(l, `"`, "")+`"`)
	}
	matched, state := "closed", "closed"
	if kind == "pr" {
		matched, state = "merged", "MERGED"
	}
	q := fmt.Sprintf("repo:%s is:%s is:%s label:%s",
		slug, kind, matched, strings.Join(qualifier, ","))
	out, err := deps.Capture(target, "gh", "api", "-X", "GET", "search/issues",
		"-f", "q="+q,
		"-f", "sort=updated",
		"-f", "order=desc",
		"-f", "per_page="+fmt.Sprint(limit))
	if err != nil {
		return nil, 0, err
	}
	var resp struct {
		TotalCount int `json:"total_count"`
		Items      []struct {
			Number    int    `json:"number"`
			Title     string `json:"title"`
			State     string `json:"state"`
			URL       string `json:"html_url"`
			UpdatedAt string `json:"updated_at"`
			Labels    []struct {
				Name string `json:"name"`
			} `json:"labels"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		return nil, 0, fmt.Errorf("search response: %w", err)
	}
	items := make([]Item, 0, len(resp.Items))
	for _, r := range resp.Items {
		labels := make([]string, 0, len(r.Labels))
		for _, l := range r.Labels {
			labels = append(labels, l.Name)
		}
		st := r.State
		if kind == "pr" {
			st = state // is:merged matched — search reports the PR as "closed"
		}
		items = append(items, Item{Source: "label-matched", Kind: kind,
			Number: r.Number, Title: r.Title, State: st,
			URL: r.URL, Labels: labels, Updated: r.UpdatedAt})
	}
	return items, resp.TotalCount, nil
}

// relatedBody renders the Related work section: every item in assembly
// order (linked, cross-referenced, then label-matched newest-first),
// the omitted count when the caps trimmed the gathered matches, or the
// explicit empty state.
func relatedBody(items []Item, omitted, limit int) string {
	if len(items) == 0 {
		return "Nothing to surface: no linked, cross-referenced, or label-matched work."
	}
	var b strings.Builder
	for _, it := range items {
		b.WriteString(it.line())
		b.WriteString("\n")
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "- omitted: %d label-matched items beyond the cap of %d (most recent kept)\n",
			omitted, limit)
	}
	return b.String()
}

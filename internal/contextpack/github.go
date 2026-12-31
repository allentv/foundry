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
	Updated string // label-matched items only; sorts newest-first
}

// label renders the bullet prefix: "- label-matched pr #7 (merged):".
func (it Item) line() string {
	kind := "issue"
	if it.Kind == "pr" {
		kind = "pr"
	}
	s := fmt.Sprintf("- %s %s #%d (%s): %s", it.Source, kind, it.Number,
		strings.ToLower(it.State), it.Title)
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

	omitted, err := labelMatched(deps, opts, labels, opts.LimitOrDefault(), seen, &items)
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
            ... on Issue{__typename number title state url}
            ... on PullRequest{__typename number title state url}
          }}
          ... on ClosedEvent{closer{
            ... on PullRequest{__typename number title state url}
          }}
          ... on CrossReferencedEvent{source{
            ... on Issue{__typename number title state url}
            ... on PullRequest{__typename number title state url}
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
}

func (n gqlNode) item(source, kind string) Item {
	return Item{Source: source, Kind: kind, Number: n.Number,
		Title: n.Title, State: n.State, URL: n.URL}
}

// kind maps the node's __typename to the pack's item vocabulary.
func (n gqlNode) kind() string {
	if n.Typename == "PullRequest" {
		return "pr"
	}
	return "issue"
}

// labelMatched appends label-matched closed issues and merged PRs to
// dst, capped at limit per kind, newest-first, deduped against seen;
// it returns how many gathered items were omitted beyond the caps.
func labelMatched(deps Deps, opts Options, labels []string, limit int, seen map[string]bool, dst *[]Item) (int, error) {
	if len(labels) == 0 {
		return 0, nil
	}
	sorted := append([]string(nil), labels...)
	sort.Strings(sorted)
	if len(sorted) > maxMatchLabels {
		sorted = sorted[:maxMatchLabels]
	}

	var issues, prs []Item
	for _, l := range sorted {
		oi, err := listWork(deps, opts.Target, "issue", l, limit)
		if err != nil {
			return 0, fmt.Errorf("label %q: %w", l, err)
		}
		op, err := listWork(deps, opts.Target, "pr", l, limit)
		if err != nil {
			return 0, fmt.Errorf("label %q: %w", l, err)
		}
		issues = append(issues, oi...)
		prs = append(prs, op...)
	}

	omitted := 0
	for _, group := range [][]Item{issues, prs} {
		group = dedupeNewest(group)
		if len(group) > limit {
			omitted += len(group) - limit
			group = group[:limit]
		}
		for _, it := range group {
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

// maxMatchLabels bounds how many of the issue's labels are matched
// (each label costs two gh list queries).
const maxMatchLabels = 2

// listWork fetches closed issues or merged PRs carrying one label,
// newest first, via the gh list seam.
func listWork(deps Deps, target, kind, label string, limit int) ([]Item, error) {
	var args []string
	if kind == "issue" {
		args = []string{"issue", "list", "--state", "closed"}
	} else {
		args = []string{"pr", "list", "--state", "merged"}
	}
	args = append(args, "--label", label,
		"--limit", fmt.Sprint(limit),
		"--json", "number,title,state,url,updatedAt")
	out, err := deps.Capture(target, "gh", args...)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		State     string `json:"state"`
		URL       string `json:"url"`
		UpdatedAt string `json:"updatedAt"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{Source: "label-matched", Kind: kind,
			Number: r.Number, Title: r.Title, State: r.State,
			URL: r.URL, Updated: r.UpdatedAt})
	}
	return items, nil
}

// dedupeNewest keeps the first occurrence per kind+number after
// ordering newest-first (updatedAt desc, number asc on ties).
func dedupeNewest(items []Item) []Item {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Updated != items[j].Updated {
			return items[i].Updated > items[j].Updated
		}
		return items[i].Number < items[j].Number
	})
	out := items[:0]
	seen := map[string]bool{}
	for _, it := range items {
		key := fmt.Sprintf("%s#%d", it.Kind, it.Number)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, it)
	}
	return out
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

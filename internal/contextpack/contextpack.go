// Package contextpack assembles the per-issue context pack behind
// `foundry dispatch context`: the current issue, related GitHub work,
// local run history (journal checkpoint, tail, evaluations), and
// optional external sources (JIRA/Confluence) — all fetched under the
// operator's own identity through injected seams, all assembled in
// memory. The verb persists nothing: Output carries the pack for
// stdout, the soft-failure warnings, and the FOUNDRY: context
// footprint line as separate channels so stdout stays pack-clean.
package contextpack

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/registry"
)

// liveCapture resolves execx.Capture at call time so a test seam swap
// applies to every gh/git invocation the pack makes.
var liveCapture = func(dir, name string, args ...string) (string, error) {
	return execx.Capture(dir, name, args...)
}

// Depth values accepted by the verb. Deep (pack + synthesis agent) is a
// workflow-level depth: only a dagu harness step can run a model
// session, so the verb itself stops at pack.
const (
	DepthShallow = "shallow" // today's fetch step: issue JSON only
	DepthPack    = "pack"    // full deterministic context pack
)

// DefaultLimit is the fixed cap on related-work items per kind
// (linked/cross-referenced, label-matched issues, label-matched PRs)
// and the label-matching window, so pack size stays budgetable.
const DefaultLimit = 10

// maxExternalLinks bounds the external references considered per issue.
const maxExternalLinks = 5

// Hard refusals: the verb maps these to exit 2 before producing
// anything (the fail direction other dispatch verbs share). Everything
// else is a soft failure or an ordinary error (exit 1).
var (
	// ErrCredential: no usable GitHub credential for the operator.
	ErrCredential = errors.New("no usable GitHub credential")
	// ErrRepo: the target's origin remote cannot be resolved to owner/repo.
	ErrRepo = errors.New("cannot resolve repository identity")
)

// Deps are the injection seams. Zero fields take live defaults
// (execx.Capture is resolved at call time so test swaps apply).
type Deps struct {
	Capture func(dir, name string, args ...string) (string, error)
	Do      func(req *http.Request) (*http.Response, error)
	Getenv  func(string) string
	// ConfigRoot is the base directory holding per-target context
	// config at <slug> (owner/repo). Empty = the XDG default
	// ~/.config/foundry/context.
	ConfigRoot string
}

func (d Deps) withDefaults() Deps {
	if d.Capture == nil {
		d.Capture = liveCapture
	}
	if d.Do == nil {
		d.Do = http.DefaultClient.Do
	}
	if d.Getenv == nil {
		d.Getenv = os.Getenv
	}
	return d
}

// Options selects what to assemble.
type Options struct {
	Target string // absolute path to the target checkout (stateless: gh/git run here)
	Issue  string // GitHub issue number
	Depth  string // "" or DepthShallow | DepthPack
	Limit  int    // related cap per kind; <1 means DefaultLimit
}

// LimitOrDefault returns the related-work cap, applying DefaultLimit
// when unset.
func (o Options) LimitOrDefault() int {
	if o.Limit < 1 {
		return DefaultLimit
	}
	return o.Limit
}

// Output is one successful assembly.
type Output struct {
	Pack      string   // stdout content: issue JSON at shallow, markdown otherwise
	Warnings  []string // full FOUNDRY: lines for soft failures (stderr)
	Footprint string   // the one FOUNDRY: context footprint line (stderr)
}

// Build assembles the pack. Order is contractual: at pack depth the
// credential preflight runs before any other fetch (missing credential
// ⇒ ErrCredential with nothing produced — no issue read, no external
// fetch), then the repository identity, then the sources.
func Build(deps Deps, opts Options) (Output, error) {
	deps = deps.withDefaults()
	depth := opts.Depth
	if depth == "" {
		depth = DepthShallow
	}
	if depth != DepthShallow && depth != DepthPack {
		return Output{}, fmt.Errorf("unknown depth %q (valid: %s, %s)", depth, DepthShallow, DepthPack)
	}
	if opts.Target == "" || opts.Issue == "" {
		return Output{}, errors.New("target and issue are required")
	}
	limit := opts.Limit
	if limit < 1 {
		limit = DefaultLimit
	}

	if depth == DepthShallow {
		raw, err := deps.Capture(opts.Target, "gh", "issue", "view", opts.Issue,
			"--json", "title,body,labels")
		if err != nil {
			return Output{}, fmt.Errorf("issue %s: %w", opts.Issue, err)
		}
		pack := strings.TrimRight(raw, "\n") + "\n"
		return Output{
			Pack:      pack,
			Footprint: footprint(opts.Issue, depth, 1, 0, len(pack)),
		}, nil
	}

	// Pack depth: preflight first, before any content fetch.
	if _, err := deps.Capture(opts.Target, "gh", "api", "user", "--jq", ".login"); err != nil {
		return Output{}, fmt.Errorf("%w: gh api user: %v", ErrCredential, err)
	}
	slug, err := resolveSlug(deps, opts.Target)
	if err != nil {
		return Output{}, fmt.Errorf("%w: %v", ErrRepo, err)
	}

	var warns []string

	issueJSON, info, err := fetchIssue(deps, opts.Target, opts.Issue)
	if err != nil {
		return Output{}, fmt.Errorf("issue %s: %w", opts.Issue, err)
	}

	// Related work is advisory: a failed or refused GitHub query omits
	// the section with a warning and the pack still ships (spec: source
	// reads fail soft; only the issue itself is load-bearing).
	rel, err := relatedWork(deps, opts, slug, info.Labels)
	if err != nil {
		warns = append(warns, fmt.Sprintf("FOUNDRY: context: related work: %v", err))
		rel = relatedResult{}
	}

	hist, w := runHistory(opts.Target, opts.Issue, rel.Items)
	warns = append(warns, w...)

	ext, w := externalReferences(deps, opts.Issue, info.Body, slug)
	warns = append(warns, w...)

	sections := []section{
		{title: "Current issue", body: issueJSON},
		{title: "Related work", body: relatedBody(rel.Items, rel.Omitted, limit)},
		{title: "Run history", body: hist},
	}
	if ext != nil {
		sections = append(sections, *ext)
	}

	pack := render(opts.Issue, sections)
	return Output{
		Pack:      pack,
		Warnings:  warns,
		Footprint: footprint(opts.Issue, depth, len(sections), len(rel.Items), len(pack)),
	}, nil
}

// section is one "## Title" block of the pack. Sections are assembled
// in fixed order so two runs over unchanged state render identically.
type section struct {
	title string
	body  string
}

// render lays the pack out: a title, then each section as "## title".
func render(issue string, sections []section) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Deep context pack — issue %s\n", issue)
	for _, s := range sections {
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", s.title, strings.TrimRight(s.body, "\n"))
	}
	return b.String()
}

// footprint is the one-per-run cost line (stderr).
func footprint(issue, depth string, sections, related, bytes int) string {
	return fmt.Sprintf("FOUNDRY: context issue=%s depth=%s sections=%d related=%d bytes=%d",
		issue, depth, sections, related, bytes)
}

// resolveSlug derives owner/repo from the target's origin remote
// through the local git seam (no network: ls-remote --get-url only
// echoes the configured URL). The slug is validated before anything
// uses it: origin URLs are attacker-influenceable, and a slug with
// path-traversal segments must never reach the config join.
func resolveSlug(deps Deps, target string) (string, error) {
	out, err := deps.Capture(target, "git", "ls-remote", "--get-url", "origin")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "origin" {
		return "", errors.New("no origin remote — the target needs a GitHub origin remote")
	}
	slug, err := registry.SlugFromRemoteURL(out)
	if err != nil {
		return "", err
	}
	if !validSlug(slug) {
		return "", fmt.Errorf("origin slug %q has invalid path segments", slug)
	}
	return slug, nil
}

// validSlug accepts exactly owner/repo with GitHub's character set —
// no ".", "..", empty segments, or separators, so a crafted remote URL
// cannot steer any path join outside its root.
func validSlug(slug string) bool {
	owner, repo, ok := strings.Cut(slug, "/")
	if !ok || strings.Contains(repo, "/") {
		return false
	}
	for _, seg := range []string{owner, repo} {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for _, r := range seg {
			if !isSlugRune(r) {
				return false
			}
		}
	}
	return true
}

// isSlugRune accepts the character set GitHub allows in owner/repo
// names: letters, digits, dot, hyphen, underscore.
func isSlugRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	case r == '.' || r == '-' || r == '_':
		return true
	}
	return false
}

// issueInfo is the parsed subset of the issue JSON the assembly needs.
type issueInfo struct {
	Title  string
	Body   string
	Labels []string
}

// parseIssue extracts title/body/labels from `gh issue view --json`
// output without a second dependency on the label objects' full shape.
func parseIssue(raw string) (issueInfo, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return issueInfo{}, err
	}
	var info issueInfo
	if v, ok := obj["title"]; ok {
		_ = json.Unmarshal(v, &info.Title)
	}
	if v, ok := obj["body"]; ok {
		_ = json.Unmarshal(v, &info.Body)
	}
	if v, ok := obj["labels"]; ok {
		var labels []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(v, &labels); err == nil {
			for _, l := range labels {
				if l.Name != "" {
					info.Labels = append(info.Labels, l.Name)
				}
			}
		}
	}
	return info, nil
}

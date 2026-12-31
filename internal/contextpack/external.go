package contextpack

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

// External fetch budgets: links considered per issue and characters of
// extracted text per reference — packs stay bounded even when a source
// page is enormous.
const (
	externalTextCap = 4000
	externalBodyCap = 256 << 10 // 256 KiB response read cap
)

// externalReferences builds the External references section, or nil
// when no per-target config exists (the spec: no configuration ⇒ the
// pack carries only the GitHub and local-history sections). Configured
// sources that fail — unreachable, unauthorized, malformed — are
// omitted with FOUNDRY: lines; the section itself never fails the pack.
func externalReferences(deps Deps, issue, body, slug string) (*section, []string) {
	srcs, warns, err := loadSources(deps, slug)
	if err != nil {
		return nil, append(warns, fmt.Sprintf("FOUNDRY: context: external config: %v", err))
	}
	if len(srcs) == 0 {
		return nil, warns
	}

	links := discoverLinks(body, srcs)
	s := &section{title: "External references"}
	if len(links) == 0 {
		s.body = "Nothing to surface: no configured external references in the issue body."
		return s, warns
	}

	var b strings.Builder
	for _, l := range links {
		text, err := fetchLinkText(deps, l)
		if err != nil {
			warns = append(warns, fmt.Sprintf("FOUNDRY: context: %s %s: %v", l.kind, l.id, err))
			continue
		}
		b.WriteString(l.heading())
		b.WriteString("\n\n")
		b.WriteString(text)
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		s.body = "Nothing to surface: every configured reference failed to fetch (see warnings)."
	} else {
		s.body = b.String()
	}
	return s, warns
}

// extLink is one external reference discovered in the issue body.
type extLink struct {
	kind string // "jira" | "confluence"
	base string
	url  string
	id   string // JIRA key (KEY-123) or Confluence page id
	user string
	tok  string
}

func (l extLink) heading() string {
	if l.kind == "jira" {
		return "### JIRA " + l.id
	}
	return "### Confluence page " + l.id
}

var (
	urlRe      = regexp.MustCompile(`https?://[^\s<>"')\]]+`)
	jiraKeyRe  = regexp.MustCompile(`/browse/([A-Za-z][A-Za-z0-9]+-\d+)`)
	pageIDRe   = regexp.MustCompile(`/pages/(\d+)`)
	htmlTagRe  = regexp.MustCompile(`<[^>]*>`)
	spaceRunRe = regexp.MustCompile(`[ \t\r\n]+`)
)

// discoverLinks finds references to the configured sources in the
// issue body, in order of appearance, deduped, capped at
// maxExternalLinks. Only URLs under a configured base are considered —
// a link to an unconfigured host is ignored (that host would not carry
// the operator's credential anyway).
func discoverLinks(body string, srcs []source) []extLink {
	var out []extLink
	seen := map[string]bool{}
	for _, u := range urlRe.FindAllString(body, -1) {
		if len(out) >= maxExternalLinks {
			break
		}
		u = strings.TrimSuffix(u, ".")
		for _, src := range srcs {
			if !strings.HasPrefix(u, src.base) {
				continue
			}
			var l extLink
			switch src.kind {
			case "jira":
				m := jiraKeyRe.FindStringSubmatch(u)
				if m == nil {
					continue
				}
				l = extLink{kind: "jira", base: src.base, url: u, id: m[1],
					user: src.user, tok: src.token}
			case "confluence":
				m := pageIDRe.FindStringSubmatch(u)
				if m == nil {
					continue
				}
				l = extLink{kind: "confluence", base: src.base, url: u, id: m[1],
					user: src.user, tok: src.token}
			default:
				continue
			}
			key := l.kind + "#" + l.id
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, l)
		}
	}
	return out
}

// fetchLinkText fetches one reference under the operator's credential
// and returns bounded plain text. Exactly one attempt: an
// authorization refusal is reported as-is, never retried under a
// different identity (spec: source reads use the operator's principal
// only).
func fetchLinkText(deps Deps, l extLink) (string, error) {
	var url string
	if l.kind == "jira" {
		url = l.base + "/rest/api/3/issue/" + l.id + "?fields=summary,status,description"
	} else {
		url = l.base + "/rest/api/content/" + l.id + "?expand=body.storage"
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "foundry-context/1")
	switch {
	case l.user != "" && l.tok != "":
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(l.user+":"+l.tok)))
	case l.tok != "":
		req.Header.Set("Authorization", "Bearer "+l.tok)
	}

	resp, err := deps.Do(req)
	if err != nil {
		return "", fmt.Errorf("unreachable: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d (%s)", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, externalBodyCap))
	if err != nil {
		return "", err
	}

	if l.kind == "jira" {
		return jiraText(raw)
	}
	return confluenceText(raw)
}

// jiraText extracts summary/status/description from a JIRA issue
// payload. The description is plain text (v2) or Atlassian Document
// Format JSON (v3); ADF is flattened by collecting its text nodes.
func jiraText(raw []byte) (string, error) {
	var payload struct {
		Summary string `json:"summary"`
		Status  struct {
			Name string `json:"name"`
		} `json:"status"`
		Description json.RawMessage `json:"description"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("malformed response: %v", err)
	}
	desc := adfText(payload.Description)
	head := strings.TrimSpace(payload.Summary + " [" + payload.Status.Name + "]")
	text := strings.TrimSpace(head + "\n\n" + desc)
	if text == "" {
		return "", fmt.Errorf("malformed response: no content")
	}
	return capText(text), nil
}

// adfText flattens a JIRA description value: a JSON string is used as
// is; an ADF document is walked for its text nodes.
func adfText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	var parts []string
	collectADF(v, &parts)
	return strings.TrimSpace(strings.Join(parts, " "))
}

// collectADF walks a decoded ADF value collecting text-node strings.
// Map keys are visited in sorted order so two runs over the same JSON
// render identical text (Go map iteration is randomized).
func collectADF(v any, out *[]string) {
	switch t := v.(type) {
	case map[string]any:
		if s, ok := t["text"].(string); ok {
			*out = append(*out, s)
			return
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			collectADF(t[k], out)
		}
	case []any:
		for _, item := range t {
			collectADF(item, out)
		}
	}
}

// confluenceText extracts title and storage-format body (HTML) from a
// Confluence content payload, stripping tags to plain text.
func confluenceText(raw []byte) (string, error) {
	var payload struct {
		Title string `json:"title"`
		Body  struct {
			Storage struct {
				Value string `json:"value"`
			} `json:"storage"`
		} `json:"body"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("malformed response: %v", err)
	}
	text := strings.TrimSpace(payload.Title + "\n\n" + html.UnescapeString(stripTags(payload.Body.Storage.Value)))
	if text == "\n\n" || strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("malformed response: no content")
	}
	return capText(text), nil
}

// stripTags removes HTML markup and collapses whitespace — enough to
// put a page's text into a pack without an HTML dependency.
func stripTags(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	return spaceRunRe.ReplaceAllString(s, " ")
}

// capText bounds extracted external text at externalTextCap runes.
func capText(s string) string {
	runes := []rune(s)
	if len(runes) <= externalTextCap {
		return s
	}
	return string(runes[:externalTextCap]) + "\n…[truncated]"
}

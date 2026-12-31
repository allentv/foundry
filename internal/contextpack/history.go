package contextpack

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/allentv/foundry/internal/journal"
)

// runHistory renders the Run history section for the current issue and
// its related issues: the journal checkpoint summary, the tail counts
// after the watermark, and the full evaluation artifacts for the
// current issue first, then each related issue in assembly order.
// Every read is strictly read-only (journal.Read / ReadCheckpointOf
// never create or mutate state); a read failure degrades to a warning
// line instead of failing the pack.
func runHistory(target, issue string, related []Item) (string, []string) {
	var warns []string
	state := journal.StateDir(target)

	entries, err := journal.Read(state, issue)
	if err != nil {
		warns = append(warns, fmt.Sprintf("FOUNDRY: context: journal read: %v", err))
		entries = nil
	}
	ck, hasCK, err := journal.ReadCheckpointOf(state, issue)
	if err != nil {
		warns = append(warns, fmt.Sprintf("FOUNDRY: context: checkpoint read: %v", err))
		hasCK = false
	}

	tail := 0
	for _, e := range entries {
		if !hasCK || e.Seq > ck.Seq {
			tail++
		}
	}

	// Evaluation artifacts: the current issue first, then related
	// issues (deduped, assembly order preserved).
	issueOrder := []string{issue}
	seen := map[string]bool{issue: true}
	for _, it := range related {
		if it.Kind != "issue" {
			continue
		}
		n := fmt.Sprint(it.Number)
		if seen[n] {
			continue
		}
		seen[n] = true
		issueOrder = append(issueOrder, n)
	}

	type evalFile struct{ rel, content string }
	var evals []evalFile
	for _, n := range issueOrder {
		files, err := evalFiles(state, n)
		if err != nil {
			warns = append(warns, fmt.Sprintf("FOUNDRY: context: evaluations/%s: %v", n, err))
			continue
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				warns = append(warns, fmt.Sprintf("FOUNDRY: context: evaluations/%s: %v", n, err))
				continue
			}
			rel, _ := filepath.Rel(state, f)
			evals = append(evals, evalFile{rel: rel, content: string(data)})
		}
	}

	if !hasCK && len(entries) == 0 && len(evals) == 0 {
		return "Nothing to surface: no journal or evaluation history.", warns
	}

	var b strings.Builder
	b.WriteString("### Journal checkpoint\n")
	if hasCK {
		fmt.Fprintf(&b, "- seq=%d summary=%q\n", ck.Seq, ck.Summary)
	} else {
		b.WriteString("- no checkpoint recorded\n")
	}

	b.WriteString("\n### Tail\n")
	fmt.Fprintf(&b, "- entries after checkpoint: %d\n", tail)
	fmt.Fprintf(&b, "- journal entries total: %d\n", len(entries))

	if len(evals) > 0 {
		b.WriteString("\n### Prior evaluations\n")
		for _, ef := range evals {
			fmt.Fprintf(&b, "#### %s\n\n````markdown\n%s\n````\n",
				ef.rel, strings.TrimRight(ef.content, "\n"))
		}
	} else {
		b.WriteString("\n### Prior evaluations\n- Nothing to surface: no evaluation artifacts.\n")
	}
	return b.String(), warns
}

// evalFiles lists an issue's evaluation artifacts (sorted by name for
// stable output); a missing directory reads as no files.
func evalFiles(state, issue string) ([]string, error) {
	if !isIssueNumber(issue) {
		return nil, fmt.Errorf("invalid issue number %q", issue)
	}
	dir := filepath.Join(state, "evaluations", issue)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

// isIssueNumber reports whether s is a non-empty run of ASCII digits —
// the only shape journal/eval paths accept.
func isIssueNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

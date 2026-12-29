package dispatch

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/allentv/foundry/internal/journal"
	"github.com/allentv/foundry/internal/registry"
)

// defaultKeep is the retention window for `dispatch prune`: 30 days.
const defaultKeep = 720 * time.Hour

func init() { register("prune", runPrune) }

// pruneCounts is one target's removal tally, by category.
type pruneCounts struct {
	inbox   int
	journal int
	logs    int
	evals   int
	quarant int
}

func (c pruneCounts) total() int {
	return c.inbox + c.journal + c.logs + c.evals + c.quarant
}

// runPrune is the retention pass (task 1.1, run-journal retention
// spec): registry-driven, credential-free (it runs no gh), age-based
// removal under hard keep-lists. Nothing is deleted before the registry
// check passes; a failing target is a FOUNDRY: line while the others
// still prune. Exit codes: 2 = no registry / bad flags (nothing
// deleted), 1 = at least one target failed, 0 = everything pruned.
func runPrune(args []string) int {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	keep := fs.Duration("keep", defaultKeep, "remove state older than this duration")
	if err := fs.Parse(args); err != nil {
		fmt.Printf("FOUNDRY: prune refused: %v\n", err)
		return 2
	}
	if *keep <= 0 {
		fmt.Printf("FOUNDRY: prune refused: -keep must be positive, got %s\n", *keep)
		return 2
	}
	targets := registry.Read()
	if len(targets) == 0 {
		fmt.Printf("FOUNDRY: prune refused: no targets registered in %s\n", registry.Path())
		return 2
	}

	cutoff := time.Now().Add(-*keep)
	exit := 0
	for _, target := range targets {
		counts, err := pruneTarget(target, cutoff)
		if err != nil {
			fmt.Printf("FOUNDRY: prune: target=%s failed after %d removals: %v\n",
				target, counts.total(), err)
			exit = 1
			continue
		}
		fmt.Printf("FOUNDRY: prune: target=%s removed=%d (inbox=%d journal=%d logs=%d evaluations=%d quarantine=%d)\n",
			target, counts.total(), counts.inbox, counts.journal,
			counts.logs, counts.evals, counts.quarant)
	}
	return exit
}

// pruneTarget applies the keep-lists to one sibling state dir. It never
// leaves the state dir: live inbox messages, leases (jobs/), worktrees,
// checkpoints, and post-watermark journal entries are untouched no
// matter how old (design D2).
func pruneTarget(target string, cutoff time.Time) (pruneCounts, error) {
	var c pruneCounts
	state := journal.StateDir(target)
	if fi, err := os.Stat(state); err != nil || !fi.IsDir() {
		return c, nil // nothing to prune
	}

	// Inbox: consumed / quarantined / orphaned-tmp files only.
	inboxRoot := filepath.Join(state, "inbox")
	issues, err := readDirNames(inboxRoot)
	if err != nil && !os.IsNotExist(err) {
		return c, err
	}
	for _, issue := range issues {
		n, err := journal.PruneInbox(state, issue, cutoff)
		c.inbox += n
		if err != nil {
			return c, fmt.Errorf("inbox/%s: %w", issue, err)
		}
	}

	// Journal: compaction (checkpoint-covered, old-TS entries only) and
	// derived quarantine records.
	journalRoot := filepath.Join(state, "journal")
	files, err := readDirNames(journalRoot)
	if err != nil && !os.IsNotExist(err) {
		return c, err
	}
	for _, name := range files {
		p := filepath.Join(journalRoot, name)
		switch {
		case strings.HasSuffix(name, ".log"):
			issue := strings.TrimSuffix(name, ".log")
			dropped, _, err := journal.Compact(state, issue, cutoff)
			c.journal += dropped
			if err != nil {
				return c, fmt.Errorf("journal/%s: %w", name, err)
			}
		case strings.HasSuffix(name, ".quarantine"):
			if olderThan(p, cutoff) {
				if err := os.Remove(p); err != nil {
					return c, fmt.Errorf("journal/%s: %w", name, err)
				}
				c.quarant++
			}
		default:
			// Unknown journal file: never a prune candidate.
		}
	}

	// Detached-spawn logs: pure age.
	logsRoot := filepath.Join(state, "logs")
	logNames, err := readDirNames(logsRoot)
	if err != nil && !os.IsNotExist(err) {
		return c, err
	}
	for _, name := range logNames {
		p := filepath.Join(logsRoot, name)
		if olderThan(p, cutoff) {
			if err := os.Remove(p); err != nil {
				return c, fmt.Errorf("logs/%s: %w", name, err)
			}
			c.logs++
		}
	}

	// Evaluations: age-based, but the newest artifact per issue is
	// always kept (the current score must stay reviewable).
	evalRoot := filepath.Join(state, "evaluations")
	evalIssues, err := readDirNames(evalRoot)
	if err != nil && !os.IsNotExist(err) {
		return c, err
	}
	for _, issue := range evalIssues {
		dir := filepath.Join(evalRoot, issue)
		infos, err := os.ReadDir(dir)
		if err != nil {
			return c, fmt.Errorf("evaluations/%s: %w", issue, err)
		}
		type aged struct {
			name string
			mt   time.Time
		}
		var list []aged
		for _, de := range infos {
			if de.IsDir() {
				continue
			}
			fi, err := de.Info()
			if err != nil {
				return c, fmt.Errorf("evaluations/%s: %w", issue, err)
			}
			list = append(list, aged{de.Name(), fi.ModTime()})
		}
		sort.Slice(list, func(i, j int) bool { return list[i].mt.After(list[j].mt) })
		for i, a := range list {
			if i == 0 {
				continue // newest survives regardless of age
			}
			p := filepath.Join(dir, a.name)
			if a.mt.Before(cutoff) {
				if err := os.Remove(p); err != nil {
					return c, fmt.Errorf("evaluations/%s: %w", issue, err)
				}
				c.evals++
			}
		}
	}
	return c, nil
}

// olderThan reports whether path's mtime predates cutoff; an
// unreadable path counts as NOT older (retention never removes what it
// cannot inspect).
func olderThan(path string, cutoff time.Time) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	return fi.ModTime().Before(cutoff)
}

// readDirNames lists a directory's entry names, or no names when the
// directory does not exist.
func readDirNames(dir string) ([]string, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	names := make([]string, 0, len(des))
	for _, de := range des {
		names = append(names, de.Name())
	}
	return names, nil
}

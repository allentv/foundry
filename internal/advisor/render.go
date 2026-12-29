package advisor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// criterion is one scored rubric line: the deterministic rule from
// dagu/rubrics/evaluate.md applied to the recorded evidence.
type criterion struct {
	id       string
	name     string
	weight   int
	got      int
	evidence string
}

// breakdown is the full score: the five rubric criteria, the total, and
// the band. Weights and rules mirror dagu/rubrics/evaluate.md exactly —
// when one changes, the other must too.
type breakdown struct {
	criteria []criterion
	total    int
	band     string
}

// scoreRun applies the rubric's fixed rules to the recorded evidence.
// Pure: same journal, same score.
func scoreRun(ev *evidence) breakdown {
	b := breakdown{}

	// C1 Outcome (30): final recorded verdict.
	c1 := criterion{id: "C1", name: "outcome", weight: 30}
	if n := len(ev.verdicts); n > 0 {
		final := ev.verdicts[n-1]
		switch final.verdict {
		case "approve":
			c1.got = 30
		case "request_changes":
			c1.got = 10
		}
		c1.evidence = fmt.Sprintf("seq %d verdict %s (PR #%s)", final.seq, final.verdict, final.pr)
	} else {
		c1.evidence = "no verdict entry recorded"
	}
	b.criteria = append(b.criteria, c1)

	// C2 Verdict rounds (20): 20 for one round, -7 per extra round.
	c2 := criterion{id: "C2", name: "verdict rounds", weight: 20}
	if rounds := len(ev.verdicts); rounds > 0 {
		c2.got = clamp0(20 - 7*(rounds-1))
		c2.evidence = countLabel(rounds, "round", "rounds") + ": " + verdictSeqList(ev.verdicts)
	} else {
		c2.evidence = "no verdict rounds recorded"
	}
	b.criteria = append(b.criteria, c2)

	// C3 Rework (15): -5 per rework event (recovery entry, or intent
	// recorded after the first verdict round).
	c3 := criterion{id: "C3", name: "rework", weight: 15}
	c3.got = clamp0(15 - 5*len(ev.rework))
	if len(ev.rework) > 0 {
		c3.evidence = countLabel(len(ev.rework), "event", "events") + ": " + reworkList(ev.rework)
	} else {
		c3.evidence = "no rework events recorded"
	}
	b.criteria = append(b.criteria, c3)

	// C4 Gate health (20): -10 per FAIL/MISCONFIGURED gate entry.
	c4 := criterion{id: "C4", name: "gate health", weight: 20}
	c4.got = clamp0(20 - 10*len(ev.gateFails))
	if len(ev.gateFails) > 0 {
		c4.evidence = countLabel(len(ev.gateFails), "failure", "failures") + ": " + gateList(ev.gateFails)
	} else {
		c4.evidence = "no gate failures recorded"
	}
	b.criteria = append(b.criteria, c4)

	// C5 Escalations (15): -15 per escalation entry.
	c5 := criterion{id: "C5", name: "escalations", weight: 15}
	c5.got = clamp0(15 - 15*len(ev.escalations))
	if len(ev.escalations) > 0 {
		c5.evidence = countLabel(len(ev.escalations), "escalation", "escalations") +
			": " + fmtSeqs(ev.escalations)
	} else {
		c5.evidence = "no escalation entries recorded"
	}
	b.criteria = append(b.criteria, c5)

	for _, c := range b.criteria {
		b.total += c.got
	}
	b.band = band(b.total)
	return b
}

// countLabel renders "1 failure" vs "2 failures" for evidence cells.
func countLabel(n int, singular, pluralForm string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", n, pluralForm)
}

func clamp0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

func band(score int) string {
	switch {
	case score >= 90:
		return "excellent"
	case score >= 70:
		return "good"
	case score >= 40:
		return "needs attention"
	default:
		return "poor"
	}
}

func verdictLabel(verdict string) string {
	switch verdict {
	case "approve":
		return "factory-approved"
	case "request_changes":
		return "factory-request-changes"
	}
	return verdict
}

func fmtSeqs(seqs []uint64) string {
	parts := make([]string, len(seqs))
	for i, s := range seqs {
		parts[i] = fmt.Sprintf("seq %d", s)
	}
	return strings.Join(parts, ", ")
}

func verdictSeqList(vs []verdictRec) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fmt.Sprintf("seq %d", v.seq)
	}
	return strings.Join(parts, ", ")
}

func reworkList(r []reworkRec) string {
	parts := make([]string, len(r))
	for i, w := range r {
		parts[i] = fmt.Sprintf("seq %d (%s)", w.seq, w.why)
	}
	return strings.Join(parts, ", ")
}

func gateList(g []gateRec) string {
	parts := make([]string, len(g))
	for i, rec := range g {
		s := fmt.Sprintf("seq %d %s", rec.seq, rec.verdict)
		if rec.exitCode != nil {
			s += fmt.Sprintf(" (exit code %d)", *rec.exitCode)
		}
		parts[i] = s
	}
	return strings.Join(parts, ", ")
}

// costSummary renders the recorded cost footprint: a total when cost
// fields exist, "not recorded" when the journal carries none — never a
// fabricated number.
func costSummary(ev *evidence) string {
	if len(ev.costs) == 0 {
		return "not recorded"
	}
	var total float64
	for _, c := range ev.costs {
		total += c.value
	}
	return fmt.Sprintf("%g (%d recorded entries)", total, len(ev.costs))
}

// writeArtifact allocates a never-reused run ID, renders the artifact,
// and writes it — the advisor's only write. Two runs of one issue always
// produce two files: same-second collisions get a -2, -3, … suffix.
func writeArtifact(cfg Config, ev *evidence, b breakdown, rubricHash string) (Result, error) {
	dir := filepath.Join(cfg.StateDir, "evaluations", cfg.Issue)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("evaluations dir: %w", err)
	}
	base := time.Now().UTC().Format("20060102T150405Z") +
		fmt.Sprintf("-s%04d", lastSeq(ev))
	var lastErr error
	for i := 1; i <= 1000; i++ {
		run := base
		if i > 1 {
			run = fmt.Sprintf("%s-%d", base, i)
		}
		path := filepath.Join(dir, run+".md")
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if os.IsExist(err) {
				lastErr = err
				continue // never overwrite a prior run's artifact
			}
			return Result{}, fmt.Errorf("create %s: %w", path, err)
		}
		md := render(cfg, ev, b, run, rubricHash)
		if _, err := f.Write(md); err != nil {
			_ = f.Close()
			_ = os.Remove(path)
			return Result{}, fmt.Errorf("write %s: %w", path, err)
		}
		if err := f.Close(); err != nil {
			return Result{}, fmt.Errorf("close %s: %w", path, err)
		}
		return Result{
			Run:          run,
			Artifact:     path,
			Score:        b.total,
			Band:         b.band,
			Rounds:       len(ev.verdicts),
			Rework:       len(ev.rework),
			GateFailures: len(ev.gateFails),
			Escalations:  len(ev.escalations),
			Cost:         costSummary(ev),
		}, nil
	}
	return Result{}, fmt.Errorf("cannot allocate a unique run ID under %s (last error: %v)", dir, lastErr)
}

func lastSeq(ev *evidence) uint64 {
	if n := len(ev.entries); n > 0 {
		return ev.entries[n-1].Seq
	}
	return 0
}

// render builds the evaluation artifact: rubric path + hash, overall
// score, the breakdown table, and findings every one of which is keyed to
// journal sequences, verdict labels, or gate exit codes.
func render(cfg Config, ev *evidence, b breakdown, run, rubricHash string) []byte {
	var s strings.Builder

	fmt.Fprintf(&s, "# Foundry run evaluation — issue %s\n\n", cfg.Issue)
	fmt.Fprintf(&s, "- Run: %s\n", run)
	fmt.Fprintf(&s, "- Rubric: %s (sha256 %s)\n", cfg.Rubric, rubricHash)
	fmt.Fprintf(&s, "- Score: %d/100 (%s)\n", b.total, b.band)
	fmt.Fprintf(&s, "- Journal: %s (%d entries", ev.logPath, len(ev.entries))
	if ev.quarantined > 0 {
		fmt.Fprintf(&s, "; %d malformed lines excluded from scoring", ev.quarantined)
	}
	s.WriteString(")\n")
	if ev.ckpt != nil {
		fmt.Fprintf(&s, "- Checkpoint: seq %d — %s\n", ev.ckpt.Seq, ev.ckpt.Summary)
	} else {
		s.WriteString("- Checkpoint: none\n")
	}
	s.WriteString("\n")

	s.WriteString("## Score breakdown\n\n")
	s.WriteString("| Criterion | Weight | Score | Evidence |\n")
	s.WriteString("| --- | ---: | ---: | --- |\n")
	for _, c := range b.criteria {
		fmt.Fprintf(&s, "| %s %s | %d | %d | %s |\n", c.id, c.name, c.weight, c.got, c.evidence)
	}
	fmt.Fprintf(&s, "| **Total** | **100** | **%d** | band: %s |\n\n", b.total, b.band)

	s.WriteString("## Findings\n\n")
	for _, c := range b.criteria {
		fmt.Fprintf(&s, "- **%s %s — %d/%d:** %s\n", c.id, c.name, c.got, c.weight, c.finding(ev))
	}
	for _, v := range ev.verdicts {
		pr := ""
		if v.pr != "" {
			pr = fmt.Sprintf(" (PR #%s)", v.pr)
		}
		fmt.Fprintf(&s, "- **Verdict round:** seq %d `%s`%s — verdict label `%s`.\n",
			v.seq, v.verdict, pr, verdictLabel(v.verdict))
	}
	if len(ev.costs) > 0 {
		for _, c := range ev.costs {
			fmt.Fprintf(&s, "- **Cost recorded:** seq %d %s=%g.\n", c.seq, c.field, c.value)
		}
	}
	s.WriteString("\n")

	s.WriteString("## Wall-clock\n\n")
	if ev.points >= 2 {
		fmt.Fprintf(&s, "- first recorded entry: seq %d at %s\n", ev.first.seq, ev.first.ts.Format(time.RFC3339Nano))
		fmt.Fprintf(&s, "- last recorded entry: seq %d at %s\n", ev.last.seq, ev.last.ts.Format(time.RFC3339Nano))
		fmt.Fprintf(&s, "- elapsed: %s (first → last journal entry)\n", fmtDuration(ev.last.ts.Sub(ev.first.ts)))
	} else if ev.points == 1 {
		fmt.Fprintf(&s, "- single recorded entry: seq %d at %s (no span to report)\n",
			ev.first.seq, ev.first.ts.Format(time.RFC3339Nano))
	} else {
		s.WriteString("- not recorded (no parseable journal timestamps)\n")
	}
	s.WriteString("\n")

	s.WriteString("## Cost footprint\n\n")
	if len(ev.costs) == 0 {
		s.WriteString("- not recorded (no cost fields in any journal payload)\n")
	} else {
		for _, c := range ev.costs {
			fmt.Fprintf(&s, "- seq %d: %s=%g\n", c.seq, c.field, c.value)
		}
		fmt.Fprintf(&s, "- total: %s\n", costSummary(ev))
	}
	s.WriteString("\n")

	s.WriteString("## Labels (read-only)\n\n")
	if cfg.Labels.IssueErr != "" {
		fmt.Fprintf(&s, "- issue labels unavailable: %s — evaluated from journal evidence alone (offline floor)\n",
			cfg.Labels.IssueErr)
	} else if len(cfg.Labels.Issue) == 0 {
		fmt.Fprintf(&s, "- issue #%s: no labels recorded\n", cfg.Issue)
	} else {
		fmt.Fprintf(&s, "- issue #%s: %s\n", cfg.Issue, strings.Join(cfg.Labels.Issue, ", "))
	}
	cited := citedPRs(ev)
	if cfg.Labels.PRErr != "" {
		fmt.Fprintf(&s, "- PR labels unavailable: %s — evaluated from journal evidence alone (offline floor)\n",
			cfg.Labels.PRErr)
	} else if len(cited) == 0 {
		s.WriteString("- no PRs referenced in the journal\n")
	} else {
		for _, pr := range cited {
			if names, ok := cfg.Labels.PRs[pr]; ok && len(names) > 0 {
				fmt.Fprintf(&s, "- PR #%s: %s\n", pr, strings.Join(names, ", "))
			} else {
				fmt.Fprintf(&s, "- PR #%s: no labels recorded\n", pr)
			}
		}
	}
	s.WriteString("\n")

	return []byte(s.String())
}

// finding renders the criterion's one-line finding with the same
// evidence key as the table — every finding cites journal sequences,
// verdict labels, or gate exit codes.
func (c criterion) finding(ev *evidence) string {
	switch c.id {
	case "C1":
		if len(ev.verdicts) == 0 {
			return "no verdict entry recorded — outcome not established"
		}
		final := ev.verdicts[len(ev.verdicts)-1]
		pr := ""
		if final.pr != "" {
			pr = fmt.Sprintf(", PR #%s", final.pr)
		}
		return fmt.Sprintf("final verdict `%s` at seq %d%s — verdict label `%s`",
			final.verdict, final.seq, pr, verdictLabel(final.verdict))
	case "C2":
		if len(ev.verdicts) == 0 {
			return "no verdict rounds recorded"
		}
		var parts []string
		for _, v := range ev.verdicts {
			parts = append(parts, fmt.Sprintf("seq %d `%s` → label `%s`", v.seq, v.verdict, verdictLabel(v.verdict)))
		}
		return countLabel(len(ev.verdicts), "verdict round", "verdict rounds") +
			": " + strings.Join(parts, ", ")
	case "C3":
		if len(ev.rework) == 0 {
			return "no rework observed"
		}
		return "rework observed: " + reworkList(ev.rework)
	case "C4":
		if len(ev.gateFails) == 0 {
			return "no gate failures recorded"
		}
		var parts []string
		for _, g := range ev.gateFails {
			s := fmt.Sprintf("seq %d `%s`", g.seq, g.verdict)
			if g.exitCode != nil {
				s += fmt.Sprintf(" exit code %d", *g.exitCode)
			} else {
				s += " (exit code not recorded)"
			}
			if g.checks != "" {
				s += fmt.Sprintf(" [%s]", g.checks)
			}
			parts = append(parts, s)
		}
		return "gate failures: " + strings.Join(parts, "; ")
	case "C5":
		if len(ev.escalations) == 0 {
			return "no escalations recorded"
		}
		return "escalations recorded at " + fmtSeqs(ev.escalations)
	}
	return c.evidence
}

// citedPRs lists, in first-seen order, every PR the journal's verdict
// entries reference.
func citedPRs(ev *evidence) []string {
	var prs []string
	seen := map[string]bool{}
	for _, v := range ev.verdicts {
		if v.pr != "" && !seen[v.pr] {
			seen[v.pr] = true
			prs = append(prs, v.pr)
		}
	}
	return prs
}

func fmtDuration(d time.Duration) string {
	switch {
	case d >= time.Minute:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	case d >= time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%dms", d.Milliseconds())
	default:
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
}

package dispatch

import (
	"errors"
	"fmt"
	"strings"

	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
	"github.com/allentv/foundry/internal/watchdog"
)

// applyEscalation turns one watchdog decision into the handoff's fixed
// park sequence (design D8 — the same label+comment code path
// open-pr parking uses), then records the escalation entry so the next
// pass's Evaluate drops the same episode: idempotency keyed by episode
// ID, proven across repeated passes.
//
// Order matters: label and comment first (the park must exist), the
// journal record last — a crash between them re-applies the idempotent
// label and risks one duplicate comment rather than recording an
// escalation that never happened.
func applyEscalation(target string, d watchdog.Escalation) error {
	if execx.ExecInherit(target, "gh", "label", "create", "factory:needs-human",
		"--color", "D93F0B", "--description", "Escalated: foundry run parked", "--force") != 0 {
		return errors.New("gh label create failed")
	}
	if execx.ExecInherit(target, "gh", "issue", "edit", d.Issue,
		"--add-label", "factory:needs-human") != 0 {
		return errors.New("gh label add failed")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "**Foundry watchdog escalation** (%s): %s\n", d.Kind, d.Reason)
	b.WriteString("\nEvidence:\n")
	for _, line := range d.Evidence {
		fmt.Fprintf(&b, "- %s\n", line)
	}
	if execx.ExecInherit(target, "gh", "issue", "comment", d.Issue,
		"--body", neutralizeAt(b.String())) != 0 {
		return errors.New("gh comment failed")
	}

	log, err := journal.Open(journal.StateDir(target), d.Issue)
	if err != nil {
		return err
	}
	if _, err := log.Append("escalation", watchdog.EscalationEventID(d.EpisodeID),
		map[string]any{
			"kind":     d.Kind,
			"reason":   d.Reason,
			"evidence": d.Evidence,
		}); err != nil {
		return err
	}
	return nil
}

package dispatch

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/allentv/foundry/internal/advisor"
	"github.com/allentv/foundry/internal/execx"
	"github.com/allentv/foundry/internal/journal"
)

func init() { register("evaluate", runEvaluate) }

// runEvaluate scores one completed run out-of-band against
// dagu/rubrics/evaluate.md and writes the artifact under the sibling
// state dir (spec: run-advisor). It is strictly read-only: journal and
// checkpoint are read locally, labels are READ via gh (execx.Capture),
// and nothing mutates GitHub, the state dir's history, or the target.
// Exit codes: 0 = evaluation written, 1 = refusal (missing env exits
// inside RequireEnv with the FOUNDRY: line; bad state prints its own).
func runEvaluate(args []string) int {
	fs := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	comment := fs.Bool("comment", false,
		"surface the score as exactly one issue comment (non-gating)")
	if err := fs.Parse(args); err != nil {
		fmt.Printf("FOUNDRY: evaluate refused: %v\n", err)
		return 2
	}
	target := trimRepo(execx.RequireEnv("TARGET_REPO"))
	issue := execx.RequireEnv("ISSUE")
	if !isDir(target) {
		fmt.Printf("FOUNDRY: evaluate refused: %s is not a directory\n", target)
		return 1
	}
	stateDir := journal.StateDir(target)
	rubric, err := advisor.ResolveRubric()
	if err != nil {
		fmt.Printf("FOUNDRY: evaluate refused: %v\n", err)
		return 1
	}
	// Refuse before touching gh when there is nothing to evaluate.
	if err := advisor.Check(stateDir, issue); err != nil {
		fmt.Printf("FOUNDRY: evaluate refused: %v\n", err)
		return 1
	}
	res, err := advisor.Evaluate(advisor.Config{
		StateDir: stateDir,
		Issue:    issue,
		Rubric:   rubric,
		Labels:   readLabels(target, issue),
	})
	if err != nil {
		fmt.Printf("FOUNDRY: evaluate refused: %v\n", err)
		return 1
	}
	fmt.Printf("FOUNDRY_EVALUATE: issue=%s run=%s score=%d rounds=%d gate_failures=%d artifact=%s\n",
		issue, res.Run, res.Score, res.Rounds, res.GateFailures, res.Artifact)
	if !*comment {
		return 0
	}
	return postEvaluationComment(target, issue, rubric, res)
}

// postEvaluationComment surfaces a written artifact as exactly one
// issue comment (task 3.1): idempotent per run via the <artifact>.posted
// marker file (evaluate stays read-only over the journal), posted after
// the artifact exists, @-neutralized, and explicitly non-gating. A
// failed comment is a loud non-zero line — the artifact stays written.
func postEvaluationComment(target, issue, rubric string, res advisor.Result) int {
	marker := res.Artifact + ".posted"
	if _, err := os.Stat(marker); err == nil {
		fmt.Printf("FOUNDRY: evaluate: comment already posted for run=%s (marker %s)\n",
			res.Run, marker)
		return 0
	}
	body := evalCommentBody(issue, rubric, res)
	if execx.ExecInherit(target, "gh", "issue", "comment", issue,
		"--body", neutralizeAt(body)) != 0 {
		fmt.Printf("FOUNDRY: evaluate: comment failed on #%s (artifact kept at %s): gh issue comment failed — is the gh credential available?\n",
			issue, res.Artifact)
		return 1
	}
	if err := os.WriteFile(marker, []byte(res.Run+"\n"), 0o644); err != nil {
		fmt.Printf("FOUNDRY: evaluate: comment posted on #%s but marker write failed: %v (a repeat may duplicate the comment)\n",
			issue, err)
		return 1
	}
	fmt.Printf("FOUNDRY: evaluate: comment posted on #%s (run=%s)\n", issue, res.Run)
	return 0
}

// evalCommentBody renders the score summary: run marker for tooling,
// counts humans act on, the artifact path, and an explicit non-gating
// footer. It carries no label mutation and no verdict vocabulary.
func evalCommentBody(issue, rubric string, res advisor.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<!-- foundry-eval:%s -->\n", res.Run)
	fmt.Fprintf(&b, "**Foundry evaluation** of #%s (run `%s`) — shadow score, non-gating.\n\n",
		issue, res.Run)
	fmt.Fprintf(&b, "- Score: %d/100 (%s)\n", res.Score, res.Band)
	fmt.Fprintf(&b, "- Rubric: %s\n", rubric)
	fmt.Fprintf(&b, "- Rounds: %d · Rework: %d · Gate failures: %d · Escalations: %d\n",
		res.Rounds, res.Rework, res.GateFailures, res.Escalations)
	fmt.Fprintf(&b, "- Cost: %s\n", res.Cost)
	fmt.Fprintf(&b, "- Artifact: %s\n\n", res.Artifact)
	b.WriteString("This evaluation never changes verdicts, labels, or gates — it is a local\n" +
		"rubric score for humans reviewing the run.\n")
	return b.String()
}

// readLabels fetches the run's GitHub labels READ-only through the
// execx capture seam (gh issue view / gh pr list — never a mutation).
// Any failure degrades the evaluation to journal evidence alone: the
// reason rides on advisor.Labels and the artifact says the labels were
// unavailable (offline floor).
func readLabels(target, issue string) advisor.Labels {
	var l advisor.Labels
	if out, err := execx.Capture(target, "gh", "issue", "view", issue,
		"--json", "labels", "--jq", ".labels[].name"); err != nil {
		l.IssueErr = err.Error()
	} else {
		for _, ln := range strings.Split(out, "\n") {
			if ln = strings.TrimSpace(ln); ln != "" {
				l.Issue = append(l.Issue, ln)
			}
		}
	}
	if out, err := execx.Capture(target, "gh", "pr", "list", "--state", "all",
		"--json", "number,labels"); err != nil {
		l.PRErr = err.Error()
	} else {
		var prs []struct {
			Number int `json:"number"`
			Labels []struct {
				Name string `json:"name"`
			} `json:"labels"`
		}
		if err := json.Unmarshal([]byte(out), &prs); err != nil {
			l.PRErr = "cannot parse gh pr list output: " + err.Error()
		} else {
			l.PRs = make(map[string][]string, len(prs))
			for _, pr := range prs {
				names := make([]string, 0, len(pr.Labels))
				for _, lab := range pr.Labels {
					names = append(names, lab.Name)
				}
				l.PRs[strconv.Itoa(pr.Number)] = names
			}
		}
	}
	return l
}

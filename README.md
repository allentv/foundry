# foundry

A local-first software factory: **dagu is the clock and state machine, omp is
the worker and reviewer, and plain scripts decide everything that matters.**
No queue service, no database, no merge automation — GitHub labels + git
refs carry the state, and a human merges.

```text
foundry/
├── dagu/                  # workflows + their prompt files (dagu requires
│   │                      # prompt paths literal & DAG-dir-local — no `..`)
│   ├── triage.yaml        # issue -> graded submission -> labels (decided in code)
│   ├── implement.yaml     # back-pressure -> claim -> build -> gates -> verifier -> draft PR
│   ├── review.yaml        # diff -> cold review -> one verdict label
│   ├── report.yaml        # in-flight queue + review backlog + worktrees
│   ├── rubrics/           # triage / verify / review rubrics (prompt files)
│   └── prompts/           # implement prompt
├── policy/                # human-owned, versioned rules — tune here
│   ├── CHARTER.md         # protected paths, tiers, stop conditions (machine-read)
│   └── gates.sh           # deterministic gate; verdict line, exit 2 if misconfigured
├── extension/index.ts     # in-session charter gate, loaded via omp --extension
├── scripts/               # dispatcher-side plain code (claims, verdicts, push, PR)
├── templates/             # issue template + sample gates.conf for target repos
└── doctor.sh              # prints the fix under every failure
```

## How enforcement is layered

| Layer | Mechanism | Can the model talk past it? |
| --- | --- | --- |
| Guidance | rubrics + the target repo's `AGENTS.md` | yes — that's what guidance is |
| In-session block | `extension/index.ts` charter gate (fail-closed: configured-but-broken blocks **all** writes) | no — `tool_call` handler returns `{ block }` |
| Deterministic gate | `policy/gates.sh` run by the **dispatcher step**, not the agent; missing/empty conf = `MISCONFIGURED` exit 2 | no — exit code decides the DAG path |
| Cold verification | fresh `omp` session: revert-the-fix, prove the tests fail, then `output_schema` verdict | partially — schema + the dispatcher check its work |
| Merge | branch protection, human merges, draft PRs only | no — nothing here merges |

## Quickstart

```sh
./doctor.sh                                   # fix whatever it prints
dagu dry dagu/triage.yaml -- foundry=$PWD repo=/path/to/target issue=1
dagu start dagu/triage.yaml -- foundry=$PWD repo=/path/to/target issue=1
dagu start dagu/implement.yaml -- foundry=$PWD repo=/path/to/target issue=1
dagu start dagu/review.yaml  -- foundry=$PWD repo=/path/to/target issue=3
dagu start dagu/report.yaml  -- foundry=$PWD repo=/path/to/target
```

Target repository setup (once per repo):

```sh
mkdir -p .foundry && cp /path/to/foundry/templates/gates.conf .foundry/
$EDITOR .foundry/gates.conf        # the repo's real typecheck/lint/test commands
echo -e '.worktrees/\n.foundry/' >> .gitignore
```

Every workflow takes `foundry` (this repo) and `repo` (a checkout of the
target) as required params — nothing is hardcoded. Agent steps strip
`GH_TOKEN`/`GITHUB_TOKEN` and point `GH_CONFIG_DIR` at an empty dir, so only
the dispatcher scripts (which run outside the session) can push.

## Tuning

- **Protected paths / tiers / stop conditions** → `policy/CHARTER.md`. The
  extension re-reads it on mtime change; a broken charter fail-closes.
- **What "done" means** → `templates/gates.conf` in the target repo (the one
  knob that must exist per repo).
- **How the model is judged** → `dagu/rubrics/*.md` + the `output_schema`
  enums in the workflow (schema = the contract, rubric = the criteria).
- **Back-pressure** → `stop_if` param on `implement.yaml` (default 3 PRs
  awaiting review).

## Safety model

- Worker sessions get no GitHub credential; `open_pr.sh` pushes with
  `--force-with-lease` pinned to the sha observed at claim time.
- `@` in agent-authored comments is neutralized (`&#64;`) so triage text
  cannot notify anyone; issue/comment text is graded as evidence, never
  instruction (see the triage rubric).
- Protected factory files (`.github/`, `AGENTS.md`, `.foundry/`, the charter)
  are blocked in-session **and** are the ones a human must touch anyway.

## Limitations (honest)

- **Bash writes are not chartered.** The in-session gate parses write-tool
  payloads (`write`/`edit`/`apply_patch`/`ast_edit`), not arbitrary shell
  redirection. Backstop: the dispatcher reruns gates outside the session, and
  CI/branch protection is the final boundary.
- **Triage comments are agent-authored markdown** beyond `@` neutralization
  (no raw-HTML/mention scrubbing).
- **No cost/round caps yet** — back-pressure is the only budget control wired.
- **Failed runs park nothing.** A red step shows in the dagu UI; the worktree
  and branch stay for inspection (`claim.sh` resumes an existing claim).
- **One target repo per run**, single machine. No multi-machine leases (see
  melcutz/software-factory if you need that).
- The verifier is a second session with the same model — independent context,
  not independent model. Force divergence with `--model` on the verify step
  if self-review worries you.

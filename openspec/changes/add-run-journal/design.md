# Design

## Context

Foundry already has the primitives this change leans on: claims are
lease-pinned (`jobs/<issue>.base`, resume-or-refuse), handoff parks
uncertainty with `factory:needs-human`, the board is a ≥5 s poller, and
`dagu/report.yaml` demonstrates the scheduled-workflow pattern (cron
`schedule:` invoking a `foundry dispatch` command). What is missing is any
durable record of a run's *intent* — sessions are ephemeral, so termination
loses the plan and the failed attempts — and any process that reads GitHub
state looking for work to wake up. Constraints from AGENTS.md shape every
decision below: stdlib only (no `go.mod` changes), no shell in the
dispatcher (new behavior = Go commands in `internal/dispatch` / entry
points in `internal/cli`), all process execution via `internal/execx`,
nothing ever written into the target checkout, `internal/board` untouched,
and no planning-tool vocabulary in product code.

## Goals / Non-Goals

**Goals:**

- A run's intent and history survive process termination and are recoverable
  by replay from a checkpoint plus a short tail.
- A replacement agent inherits exactly the unfinished work of a dead one.
- GitHub events reach agents without a human re-launching every run.
- Stuck and looping runs escalate to a human instead of spinning.
- Completed runs are scored out-of-band for humans to read.

**Non-Goals:**

- No resume of the terminated model *conversation* — we recover evidence and
  queue, not transcript.
- No webhook server / inbound network surface (local-first).
- No changes to merge behavior, gate exit codes, `FOUNDRY*` line contracts,
  or the board's read-only guarantee / allowlist.
- No cross-issue scheduler: claims remain the concurrency arbiter.
- Advisor never becomes a gate or a signal inside the loop (see specs).

## Decisions

**D1. Journal = JSONL files in the sibling dir, not a database.**
Each issue gets `<repo>-foundry/journal/<issue>.log`, one JSON object per
line: `{seq, ts, kind, event_id?, payload}`. The WAL analogy drives the
*semantics* (append-before-act, ordered replay, checkpoints), not the
storage engine: stdlib-only rules out SQLite drivers, and a line-oriented
append file is crash-tolerant by construction — a torn last line is
skipped by replay, atomicity is per-entry. *Alternative considered:*
SQLite via a pure-Go driver — rejected (new dependency; the query needs
are "read all in order", which a file serves natively).

**D2. Inbox is a separate directory, not journal entries with a consumed
flag.** `<repo>-foundry/inbox/<issue>/` holds one file per message;
consumed messages are marked (rename or suffix) so append-only journal
history never mutates. The journal still records *delivery* events, so
audit shows what was offered when, while consumption state stays outside
the log. *Alternative:* inbox-as-journal-view — rejected: tracking
consumption would either mutate history or need a side-set file anyway,
while pretending to be one mechanism.

**D3. Dedupe key = source event ID, not message ID.** Producers may
re-deliver (level-based passes are idempotent by re-offering state), so the
idempotency key must be the *source* event — GitHub comment ID, label
transition `(label, from-state, to-state, sha)`, escalation episode ID —
never the message file's own name. Session-start drain filters on
event IDs already recorded as consumed in the journal.

**D4. Singleton registry-driven tick, level-based, sharded workers.** A
new `dagu/watch.yaml` (cron, mirroring `report.yaml`) runs one command —
`foundry dispatch watch`, with no repo parameter: it reads every
configured target from the registry (`internal/registry`,
`~/.config/foundry/targets` — the same registry the board boots from) and
reconciles them all in one process, then exits. Level-based reconciliation
was chosen over edge-based callbacks because local-first has no inbound
webhooks and a poller self-heals missed events for free.

Within the tick, concurrency is goroutines with an explicit structure —
shard-by-repo, sequential within: a **bounded worker pool** (small,
flag-tunable default) runs one goroutine per target so wall-clock per tick
≈ slowest repo, while each repo's pass stays strictly sequential
(diff → write-ahead inbox message → spawn), giving every journal/inbox
file exactly one writer per tick and preserving write-ahead ordering with
no locks. All workers draw tokens from **one shared stdlib token-bucket
rate limiter** (hand-rolled — the no-new-deps rule rules out
`golang.org/x/time/rate`), with 403/rate-limit responses backing off the
shared limiter, so parallelism never exceeds one GitHub budget. A worker's
repo-pass failure is reported and isolated — it never aborts the tick for
the other targets. The watchdog pass runs after the pool, sequentially and
locally (sibling-dir reads only, no API), keeping escalation episode-ID
idempotency trivial to test. Goroutines are an implementation detail
*inside* the singleton tick — the process model stays stateless: crash
mid-tick, next tick re-diffs everything.

*Alternatives considered:* per-repo cron tasks — rejected: N schedules, N
places to register a repo, fragmented rate budget; a resident daemon —
rejected: a new supervised process whose silent death becomes the exact
blindness the watchdog exists to catch, buying only startup amortization
and sub-tick latency that a human-scale factory does not need;
`gh --watch`/long-poll subprocesses — rejected: one process per event
source, no replay story, harder to test through `execx`.

**D5. Fault model borrowed from OTP at the shard boundary.** Four pieces,
one deliberate omission:

- *Actor ownership (corruption made unrepresentable).* Erlang isolates
  processes by having no shared mutable memory; Go shares one heap, so the
  equivalent discipline is imposed as a rule: each repo shard owns its
  sibling-dir files exclusively for the duration of its pass, and shards
  exchange only copied values on channels (per-target results, limiter
  tokens) — never pointers into another shard's state. Concurrent
  corruption of shared seams is structurally excluded, not merely
  unlikely.
- *Let it crash (shard = unit of atomic failure).* The only recover point
  is the worker boundary: `defer`/`recover` converts a panic into a
  structured exit reason (`{target, phase, error}`) reported in the tick's
  diagnosis, never killing sibling shards or the process. A shard's only
  pre-crash durable effects are write-ahead entries, valid individually by
  construction — so there is no half-committed shard state to repair, only
  a discarded in-memory shard to re-run.
- *The cron tick is the supervisor.* Restart-into-clean-state is free in a
  stateless process: the next tick rebuilds from GitHub (event source of
  truth for events) + journal (history). Crash-only design plus
  level-based re-diff = recovery by re-derivation.
- *Boundary validation (loud, not silent).* Records read back from disk
  (journal replay, inbox drain) are validated before use: a malformed
  *complete* record is quarantined with a diagnosable note — never
  silently fed to an agent — distinct from the torn-*tail* case, which
  replay skips silently. Every trusted record is re-derivable, so the
  recovery for a corrupt local file is delete-and-re-derive, not repair.
- *Deliberately not borrowed:* OTP restart intensity (maxR/maxT) — the
  cron cadence already bounds retries and quarantine would weaken the
  "next scheduled pass retries" requirement; hot code loading — no use
  here; OTP libraries themselves — new dependencies are forbidden, and
  the discipline above is ~tens of stdlib lines.

**D6. Write-ahead ordering is enforced at the seam, not by convention
alone.** The dispatch helper that spawns follow-ups takes the inbox message
as a required argument: it writes the message first, then spawns. Making
the write a precondition of the spawn API means forgetting it is a compile
shape error, not a discipline. The extension's session-start hook announces
drained inbox + last checkpoint so the agent *acts* from that state.

**D7. Checkpoint = compaction watermark + context snapshot.**
`journal/<issue>.ckpt` stores `{seq, summary}` where summary is the
compacted run context (what's done, what's in flight, current verdict
state). Triggered when the tail since last checkpoint exceeds a bounded
entry count, or at session end. Checkpoints never touch the inbox (spec'd),
so replay = `ckpt.summary` + entries `ckpt.seq+1..end`. *Alternative:*
periodic-only triggers — rejected: a long session dying just before the
timer forces full-tail replay.

**D8. Watchdog escalation rides existing fixed code paths.** Escalation =
apply `factory:needs-human` + one journal entry + one comment, through a
`foundry dispatch` verb with the same label/comment code the handoff uses —
no new GitHub mutation surface, no board verb (nothing here is
dashboard-triggerable, so the allowlist table is unchanged). Episode IDs
give idempotency: one escalation comment per episode regardless of how many
passes observe it.

**D9. Advisor is a dispatch command reading only recorded evidence.**
`foundry dispatch evaluate` (name finalized in tasks) reads journal +
labels + gate results, scores against a rubric file in `dagu/rubrics/`,
and writes `<repo>-foundry/evaluations/<issue>/<run>.md`. It is invocable
only by humans or the report workflow — never imported into
triage/implement/review paths — which is what "out of the control loop"
means mechanically. Cost footprint comes from what's already recorded
(journal timestamps, dagu step durations, gh API rate-limit headers if
persisted); no new telemetry pipeline.

## Risks / Trade-offs

- [Journal/inbox growth unbounded per issue] → checkpoint compaction bounds
  replay; inbox messages are consumed/renamed; retention of raw journal
  beyond N checkpoints is a deferrable cleanup (files are small text).
- [False escalations from an aggressive TTL] → progress is defined broadly
  (journal write, worktree commit, lease touch); TTL is configuration with
  a conservative default; escalation parks for human inspection, it never
  destroys state, so a false positive costs one look.
- [Replay costs tokens on restart] → checkpoint-plus-tail bounds context to
  the delta; summary carries forward, raw entries are not re-sent to the
  model unless the tail contains them.
- [Reconciler acts on stale reads (label changed again mid-pass)] →
  level-based design means the next pass re-diffs; dedupe by source event
  ID means double-delivery converges to one effect; dispatch commands
  re-validate state before mutating (existing refusal ladders).
- [Parallel workers trip GitHub rate limits faster than sequential] →
  one shared token-bucket limiter gates every repo pass regardless of
  worker count, and rate-limit responses back off the shared limiter, not
  the individual worker.
- [Concurrent goroutines corrupt shared seams] → sharding by repo means no
  journal/inbox file has two writers per tick; `internal/execx`'s default
  path must be verified goroutine-safe (no shared mutable state), and
  tests swap it with a concurrency-safe fake, running the pool with one
  worker wherever order is asserted.
- [Go shares one heap, unlike Erlang's per-process heaps, so a data race
  can corrupt process memory mid-tick] → detection in tests (`go test
  -race` on the reconciliation packages), prevention by the D5
  actor-ownership rule (no intended sharing), and a production backstop of
  boundary validation plus delete-and-re-derive: every trusted record is
  reconstructable from GitHub and the journal's seq chain, so corruption
  surfaces as a loud quarantine, never as plausible-looking garbage.
- [Divergence between inbox, journal, and GitHub during a crash window] →
  write-ahead ordering makes the worst case "message exists, action
  pending", and session-start reconciliation (drain inbox → re-read live
  state) resolves the rest; nothing is ever inferred from the log alone.
- [Two writers to journal (agent session, watch command)] → per-entry
  append with single-writer-at-a-time via the same claim/lease discipline;
  if journal appends are concurrent in practice, OS O_APPEND single-line
  writes keep entries whole (each entry ≤ one write).

## Migration Plan

Purely additive; no existing behavior changes. Journal and inbox paths are
created lazily on first use, so older runs simply have no journal (recovery
degrades to today's behavior: git + labels + dagu history). Rollback =
unschedule `dagu/watch.yaml` and stop invoking `evaluate`; state files
remain readable artifacts. Deploy order: journal/inbox + session-start hook
first (recovery value lands before any automation), reconciler + watchdog
second, advisor last (it consumes the journal the others write).

## Open Questions

- Default TTL and poll cadence numbers — tune empirically once the watch
  command exists; they are configuration, not spec, so they cannot change
  any requirement above.
- Whether evaluations also surface as a GitHub comment or stay local-only —
  spec'd local-only is the safe floor; adding a comment later is additive.

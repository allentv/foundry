# Design

## Context

See proposal.md for motivation. Grounded facts:

- The board payload (`GET /api/board`) already carries every token the
  overlay needs: `Task.Column`, `Child.Column`, `Child.ParkReasons`,
  `Progress`, plus the additive `targets` key — no second read endpoint
  exists today for board data, and factory-ui pins that.
- The flow topology is not arbitrary: it *is* factory-board's column
  precedence rule (`Inbox → Ready → In progress → In review → Done`,
  `Parked` reachable from any stage and resumable).
- Journal state lives in the sibling `<checkout>-foundry/` dir:
  `journal.StateDir(target)` derives it, entries are `{seq, ts, kind,
  event_id?, payload}` JSONL, retention compacts at 720 h.
  **`journal.Open` creates the journal directory on first use** — a
  write. The read-only endpoint must not call it.
- Constraints: stdlib-only Go; command packages (`internal/cli`,
  `internal/dispatch`, `internal/board`) disjoint; `internal/journal`
  is shared surface (not a command package) so board may import it;
  board performs no mutations; factory vocabulary only in everything
  rendered; webui: tokens-only CSS, committed `webui/dist/`.

## Goals / Non-Goals

**Goals:**

- Drawer graph + board overview strip derived from the existing payload
  (zero backend change for the overlay).
- One read-only endpoint serving projected journal history per task.
- Honest empty/pruned states; text-equivalent accessibility.

**Non-Goals:**

- No plan editor, cost tracking, or live push channel (poll stays ≥5 s).
- No engine-level (dagu step) graph — engine-invisible stays absolute.
- No journal format change, no journal retention change.
- No dynamic graph layout / auto-routing — the flow is fixed.
- No actions on the graph (mutations stay on drawer child rows).

## Decisions

**D1 — Topology is a client-side constant in `webui`.**
Alternative: emit a `flow` key from the server. Rejected: the topology
is fixed by factory-board's own spec (column precedence), the overlay
requirement forbids extra requests, and a payload key would grow
`GET /api/board` for static data. Drift risk is mitigated by a webui
test pinning the node set to the six column names; version-skew in the
*other* direction (unknown column in payload) is already the
"Unclassified node" scenario.

**D2 — Hand-rolled static SVG, no layout library.**
Alternative: mermaid or dagre/elk (JS runtime deps). Rejected: six
nodes on a fixed row-plus-off-ramp layout need only a small coordinate
table; a runtime JS dependency would contradict the self-contained
bundle (factory-board: no external assets) in spirit and add review
surface for zero flexibility gain. Colors exclusively via
`var(--…)` tokens; statuses carry non-color cues (glyph + label), per
the spec's no-color-alone rule.

**D3 — Endpoint: `GET /api/board/events?repo=<owner/repo>&issue=<n>`.**
Query parameters on a new route alongside `/api/board` and
`/api/board/fs` (no routing change, no allowlist row — it mutates
nothing). Responses: `200 {events: [...]}` ordered by `ts`; `400` for
malformed repo/issue; `404` for a repo outside the configured targets.
Bounded: newest 200 entries per response (retention already caps the
file). Alternative considered: embed events in the board payload —
rejected (board poll would carry per-task history every 5 s for closed
tasks too).

**D4 — New pure reader in `internal/journal`: `Read(stateDir, issue)`.
Open read-only, return entries; missing file ⇒ empty slice, nil error
("no recorded history" is rendered, not a 500); never create
directories — `Open` is deliberately not reused because it creates
`<state>/journal/` on first use, which would violate the endpoint's
read-only contract. Tolerate a torn trailing line (skip it) using the
same parse rule the replay path already applies; quarantined entries
are skipped, not reported (board is not the quarantine surface).

**D5 — Projection whitelist per kind.** The endpoint emits only
`{ts, kind, summary}` where `kind ∈ {comment, label, verdict, dispatch,
escalation, baseline}` and `summary` is built from a per-kind whitelist
of factory-vocabulary fields (label name, verdict word, dispatch verb).
Raw `payload`, `argv`, `event_id` internals, and log paths are never
serialized. Unknown kinds project to `kind: "event"` with empty
summary rather than echoing raw payload.

**D6 — Events fetch lifecycle.** The drawer fetches events when it
opens and re-fetches when the next board payload arrives while open
(same ≥5 s cadence, no independent timer). A failed fetch renders the
existing stale/error treatment ("could not refresh" / "no recorded
history" distinction: fetch failure ≠ empty history).

## Risks / Trade-offs

- [Journal is local state; board reading it could be seen as violating
  "board MUST NOT read engine state"] → Journal is *dispatch* state
  (factory's own), never dagu/engine state; D4/D5 keep the projection
  engine-invisible. Called out in a spec scenario.
- [Topology constant drifts from board column rules] → webui test
  pins node set to column vocabulary; unknown columns land on
  Unclassified (spec scenario).
- [`Read` decoding cost on large journals] → retention 720 h +
  newest-200 cap bound response size; one file read per child only
  when the drawer is open.
- [Route addition touches shared `server.go`] → additive mux
  registration next to existing reads; covered by board server tests.
- [SVG legibility at small drawer widths] → fixed viewBox scales;
  text equivalent carries the content for any layout failure.

## Migration Plan

Purely additive: new route + new webui components + one `internal/journal`
reader. Deploy = normal release; rollback = revert the commits. No data
or config migration; no workflow/env contract change.

## Open Questions

None — route shape (D3), vocabulary (D5), and topology source (D1) are
decided above; none affect the specs or task breakdown.

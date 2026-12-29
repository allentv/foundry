# Tasks

## 1. Journal read path (backend foundation)

- [x] 1.1 Add the pure reader `journal.Read(stateDir, issue)` — opens
      read-only, creates no directories, missing file returns an empty
      slice with no error, torn trailing lines and quarantined entries
      are skipped — with unit tests covering missing file, torn tail,
      and normal replay; verify `go test ./internal/journal/` passes.
- [x] 1.2 Document the reader's contract (read-only, never creates
      state) in its doc comment next to `Open`'s write-creating
      behavior; verify the doc test/lint passes via
      `go vet ./internal/journal/`.

## 2. Board events endpoint

- [x] 2.1 Register `GET /api/board/events?repo=<owner/repo>&issue=<n>`
      alongside the existing read routes, with a handler that answers
      `400` for malformed repo/issue and `404` for a repo outside the
      configured targets, and adds no mutation path; verify with board
      server tests for the 400/404/200 ladders and a test asserting the
      handler performs no writes (no `execx` spawn, no file creation).
- [x] 2.2 Implement the per-kind projection (`{ts, kind, summary}` with
      the factory-vocabulary whitelist; unknown kinds → `kind:"event"`;
      raw payload/argv/log paths never serialized; newest 200 entries
      capped) with unit tests asserting no `argv`/log-path/engine-name
      text can appear in the JSON; verify `go test ./internal/board/`
      passes.

## 3. Graph surface (webui)

- [x] 3.1 Build the stage-graph component: fixed six-node layout
      (Inbox, Ready, In progress, In review, Done, Parked) with the
      precedence-rule edges as hand-rolled SVG, colors only via
      `tokens.css` variables, child tokens overlaid on their current
      column, park reasons on Parked tokens, and an "Unclassified"
      node for unknown columns — with component tests pinning the node
      set to the board's column vocabulary and asserting no hardcoded
      color literals; verify `pnpm test` passes in `webui/`.
- [x] 3.2 Integrate the graph into the task drawer and add the
      executed-event timeline: fetch events when the drawer opens and
      again on the next board payload while open (no independent
      timer), render fetch-failure distinctly from "no recorded
      history", and expose the graph's ordered-stage text equivalent to
      assistive technology — with tests for the fetch lifecycle, the
      honest-empty state, and the text equivalent; verify `pnpm test`
      passes.
- [x] 3.3 Add the board-tier flow overview strip: per-stage child
      counts derived from the same `GET /api/board` payload with no
      additional fetch (asserted in test), rate-bounded refresh only —
      verify `pnpm test` passes and a browser test confirms the strip
      renders counts without an extra network request.

## 4. Documentation

- [x] 4.1 Add the factory-flow mermaid figure (same six stages and
      edges as the graph) to README and ARCHITECTURE where the flow is
      described, and verify the figure's stage names match the webui
      constant pinned in task 3.1.

## 5. Integration gate

- [x] 5.1 Run `pnpm lint` and `pnpm build` in `webui/`, commit the
      regenerated `webui/dist/` with the source change, then run
      `mise run verify` and confirm the whole gate (fmt → vet → test →
      lint) is green.
- [x] 5.2 Drive the real surface: start the dashboard, open a task
      drawer, and observe the graph tokens, park reasons, and timeline
      rendering from live board data — verifying the UI (text
      equivalent present, no console errors, strip counts match the
      board lanes). Verified live against temporary kayak-lab fixture
      state (issues/labels/state dir created, observed, then removed;
      repo restored to pristine).

## Workflow follow-up

- Sync the delta spec and archive the change after implementation
  review (per the openspec archive workflow).

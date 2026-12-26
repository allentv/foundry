# Tasks

## 1. Shared registry package

- [x] 1.1 Move the registry helpers (`registryPath`, read, write,
      remove-line, `checkoutDir`, slug derivation from the origin
      remote) from `internal/board` into a new stdlib-only
      `internal/registry` package consumed by both `internal/board`
      and `internal/cli` (neither command package imports the other);
      move/adapt the existing registry tests with it — verify
      `go test ./internal/registry ./internal/board` green.
- [x] 1.2 Make every registry write atomic (temp file + `os.Rename`
      in the same directory) and readers tolerant of missing/empty
      files — verify with round-trip tests covering write → read →
      remove-line → read, a missing file yielding nil, and a rename
      never leaving a partially readable file.

## 2. CLI target entry points

- [x] 2.1 Add `allentv-foundry target add <path>`: standard target
      guards, slug derived from the origin remote and printed,
      duplicate-record refusal, registry append — verify with
      `issue_test.go`-style tests asserting the registry line + slug
      output, the guard-failure message and non-zero exit with the
      registry unchanged, and the target working tree untouched.
- [x] 2.2 Add `allentv-foundry target remove <target>` matching a
      recorded path or an `owner/repo` slug, removing exactly the
      matching line and refusing when nothing matches — verify with
      tests for the single-line removal leaving other lines intact and
      the unknown-target refusal leaving the registry unchanged.
- [x] 2.3 Document both commands in `Usage()` and record the shared
      surfaces (Usage lines; `internal/registry`) in AGENTS.md —
      verify `TestUsageListsEveryCommand` updated and passing, and
      re-bless the two new usage lines in `sandbox/expected/guards.txt`
      so `go test ./internal/cli` stays green.

## 3. Board allowlist rows and live target refresh

- [x] 3.1 Add the `add-target` (new `shapePath`, absolute path body)
      and `remove-target` (`shapeRepo`, slug → live `Dir`) rows with
      `modeSync`, `target add|remove` argv builders, and their cwd
      choices — verify with table-driven tests asserting the exact
      captured argv for each accepted request and `200` output
      passthrough, modeled on the existing verb-table suites.
- [x] 3.2 Implement the refusal ladders: `400` for malformed bodies
      (non-absolute path included), `409` for not-a-directory /
      not-a-git-checkout / no-origin-remote / already-configured
      (recorded path OR live slug) / unknown slug / last target —
      verify each rung with a test asserting status code, zero spawns
      (recording seam), and an unchanged registry.
- [x] 3.3 Make the live target set refresh: re-resolve after an
      accepted target action completes, stat-based backstop per board
      request, `RWMutex` snapshot, and keep-the-last-snapshot on a
      torn read — verify with tests that add/remove through the action
      endpoint changes the next `/api/board` payload's `targets`, that
      an external registry edit is picked up on the next request, and
      that removing the last target leaves the board intact.
- [x] 3.4 Amend the README Actions section (sync config rows, the
      localhost-only path-on-wire exception for `add-target`, removal
      by slug) — verify the documented endpoint shapes match the
      tests' request bodies exactly.

## 4. Directory-listing endpoint

- [x] 4.1 Add `GET /api/board/fs` (no path → server `$HOME`; dirs
      first then name; 500-entry cap with `truncated`; `.git`-presence
      marks checkouts with no subprocess; slug derived via the swapped
      exec seam for marked entries; `400` malformed, `404` missing/
      non-directory) — verify with handler tests using temp dirs and a
      recording capture seam covering the entry shape, slug for a
      checkout, `slug: null` without a origin remote, the cap flag,
      and both refusal codes.

## 5. Webui picker and browser

- [x] 5.1 Extend the action layer and wire types with `add-target`
      (path) and `remove-target` (slug) plus the listing response —
      verify with unit tests for the request bodies and the `200`/`409`
      handling.
- [x] 5.2 Build the folder-browser modal (starts at the server's
      home, click-to-navigate, checkouts marked, select a checkout to
      surface the auto-populated slug and validation state, `truncated`
      shown when set, entry names rendered as text) — verify with
      component tests including the markup-name case and that no
      mutating request is sent while browsing or on cancel.
- [x] 5.3 Wire the picker chips in the New task screen: "Add target…"
      chip → browser → inline confirm → `add-target`; per-chip remove
      → inline confirm → `remove-target`; refusals as toasts; success
      surfacing through the ≥5 s poll — verify with component tests
      for cancel-sends-nothing, a `409` toast leaving the picker
      unchanged, and the chip list updating after the next poll.
- [x] 5.4 Rebuild and commit `webui/dist/` and note the picker in the
      README screens section — verify `pnpm lint && pnpm fmt:check &&
      pnpm test && pnpm test:browser` green in `webui/` and
      `pnpm build && git diff --exit-code -- webui/dist` clean.

## 6. Integration

- [x] 6.1 Run the full gate `mise run verify` (fmt → vet → test →
      lint) — verify it exits green.
- [x] 6.2 Run the sandbox suite and re-bless only the pinned usage
      lines if `guards.txt` legitimately changed — verify
      `mise run sandbox` green with diffs limited to the two new
      `target` command lines.
- [x] 6.3 Live smoke of the real surface: start the board with one
      recorded target, add a second checkout through the New task
      picker (browse → slug shown → confirm), observe it in the picker
      and board payload with no restart, then remove it and confirm
      the registry line is gone — verify each step in the browser and
      the registry file contents.

## Workflow follow-up

- Archive the change after the project's review requirements are
  satisfied (`openspec archive`), noting it stacks on `add-ui-mode`
  (archive that first if it is still open), then verify with
  `openspec validate`.

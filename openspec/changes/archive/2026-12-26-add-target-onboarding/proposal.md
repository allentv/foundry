# Proposal

## Why

The dashboard's target set is frozen at startup: onboarding a new local
checkout today means leaving the UI, re-running
`allentv-foundry dashboard <path>…` (or editing the registry by hand),
and restarting the session. A user who wants foundry to adopt another
repo should do it from the New task screen — pick the local path in a
browser, watch `owner/repo` and the validation fill in automatically,
confirm, and keep working with no restart.

## What Changes

- The action-verb allowlist table gains two **sync** rows for target
  management (`add-target`, `remove-target`): each validates
  deterministically read-only (directory, git checkout, origin remote
  present / target currently configured), then runs its
  `allentv-foundry` CLI entry point to completion and answers `200`
  with the captured output — the derived `owner/repo` slug for add.
  Every existing row's behavior is unchanged.
- New CLI entry points `allentv-foundry target add <path>` and
  `allentv-foundry target remove <slug>`: they apply the existing
  target guards, derive/verify the slug from the origin remote, and
  mutate the target registry at `~/.config/foundry/targets` — config
  outside every target, never inside one.
- The running dashboard picks up registry changes immediately after an
  accepted add/remove: the board serves the new target (or drops the
  removed one) on its next poll, and the next bare `allentv-foundry`
  boot inherits the same set. No restart anywhere in the flow.
- One new **read-only** HTTP endpoint: a directory listing for the
  path picker (`GET`, starting at the user's home), marking which
  entries are git checkouts. It reads directories and answers nothing
  about tasks; it mutates nothing.
- New task screen: the target picker gains an **"Add target…"**
  affordance opening a folder browser — navigate, see which folders
  are git checkouts, pick one; the server-derived `owner/repo` slug
  and validation result are shown before an inline confirm sends
  `add-target`. Configured targets gain a remove control behind the
  same confirm-refusal contract (refusals render as toasts; cancelling
  sends nothing; outcomes surface through the ≥5 s poll).
- **Contract amendments** (same change, same commit as the code):
  the wire carries a filesystem path for the first time — only on the
  two target verbs, only over localhost, never into collectors or gh/
  git; the allowlist grows two rows; the "no second read endpoint"
  constraint is scoped to task reads (the picker's directory listing
  is not one); `Usage()` and the sandbox expected outputs gain the two
  `target` command lines.

### Assumptions (recorded, per minor-detail latitude)

- "Necessary information auto-populated" = the `owner/repo` slug
  derived from the origin remote plus validation state (directory, git
  checkout, remote present); the form posts only the path — nothing
  else about a target exists to collect.
- Removing the final configured target is refused (`409`): a board
  with zero targets cannot render and the next bare boot would fail
  fast; the user removes targets down to one and edits the registry by
  hand to clear it entirely.
- The picker browses from the user's home directory (the server's
  `$HOME`); the path bar remains editable for paths outside it.

## Capabilities

### New Capabilities

(none — target onboarding is a behavior of the existing capabilities,
not a new cohesive boundary)

### Modified Capabilities

- `factory-board` — allowlist table grows `add-target`/`remove-target`
  sync rows with their refusal ladders; the dashboard gains a
  read-only directory-listing endpoint; the registry gains a mutation
  path driven by accepted actions (it is written on bind today);
  read-only guarantee wording covers the two new rows.
- `factory-cli` — two new entry points (`target add` / `target
  remove`) with the standard guard style and registry effects.
- `factory-ui` — the New task target picker gains add/remove
  affordances under the uniform confirm-refusal-poll contract; the
  picker's browse step renders the directory listing as text
  (untrusted names) and shows the auto-populated slug before confirm.

## Impact

- `internal/board/`: verb table (+2 rows), new handler for the
  directory listing, live target-set refresh after accepted target
  actions (registry becomes the source of truth the server re-reads).
- `internal/cli/`: `target` command family + `Usage()` lines;
  `internal/cli/root_test.go`, `sandbox/expected/guards.txt` pins.
- `webui/`: New task screen picker + browse modal, action-layer call
  for the two verbs, types; rebuilt `webui/dist/` (embedded bundle).
- Docs: README's Actions/wire section (path-on-wire amendment),
  AGENTS.md allowlist table row count wording if it names verbs.
- Concurrency: the board's target list becomes mutable at runtime —
  reads are poll-bounded, writes happen only through accepted sync
  actions.

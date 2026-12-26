# Tasks

Finding IDs map 1:1 to `docs/ui/critique-findings.md`; the backlog's
fix text and recorded 2026-12-26 decisions are authoritative. Each
task flips its IDs' `Status` to `fixed` and appends a fix-phase log
line at close (task 10.3).

## 1. Cross-screen roots (fix once, close many)

- [x] 1.1 `action.ts` `startedText` → plain message + destination;
      `command`/`log` demoted to a `Toast.tsx` link/disclosure; drawer
      and Run/Review consume the shared helper — closes **F22, F44,
      F73** (+ F30's shared-contract half); verify with the toast
      tests asserting the plain message and no raw command text.
- [x] 1.2 App header clock: visible timestamp `aria-live="off"`, a
      separate `role="status"` node for transitions only (load /
      failure / recovery) — closes **F3, F111**; verify with a test
      that poll ticks announce nothing and transitions announce once.
- [x] 1.3 Promote every hardcoded hex/rgba in screen CSS modules into
      `tokens.css` roles (`--lane-parked`, `--chip-*`, `--badge-*`,
      `--parked-*`, `--toast-*`, `--hover`, `--danger`, `--panel-alt`,
      column-heading color) — closes **F17, F35, F51, F65, F108, F18**;
      verify with a grep for color literals outside `tokens.css` = 0.
- [x] 1.4 App-level durable state: New task draft lifted, last report
      per target + generated stamp, last doctor result + run stamp —
      closes **F43, F103, F117**; verify by switching tabs and
      re-rendering each without loss.
- [x] 1.5 Confirm-swap focus pattern: focus Confirm on open, Esc
      cancels + restores focus, refusal keeps confirm open with input
      intact — closes **F42, F87, F28** (pattern reused by screens);
      verify with focus assertions in the affected component tests.
- [x] 1.6 Sync exit-code contract (P0): `internal/board` sync rows
      answer `200` with captured stdout on non-zero exit, `500` only
      when nothing ran — closes **F112** and covers `report`; verify
      with a Go test asserting `doctor` exit 1 → `200` + FAIL output,
      and a spawn failure → `500`.

## 2. Board (F1–F19)

- [x] 2.1 Parked card: park-reason line + "Action needed" pill,
      exception treatment for the Parked lane (full border/tint, never
      one-sided bar) — **F1, F6, F9** (lane gap + `Parked (needs you)`
      header); update `Board.test.tsx` id+title pins.
- [x] 2.2 Relative-time meta line per card from task timestamps —
      **F2**.
- [x] 2.3 Empty lanes collapse to 44px strips with next-action
      guidance on Inbox — **F5**; Unclassified lane for unknown
      columns — **F13**.
- [x] 2.4 Focus outline on cards — **F4**; progress chip
      `aria-label` "N of M child tasks done" — **F8**; card chevron
      affordance — **F16**.
- [x] 2.5 Nav: System → gear icon (5 destinations) — **F7**; rename
      nav/lane to one term — **F14**; `Auto-updated Ns ago` + dot —
      **F15**; ⟳ refresh button calling `refresh()` and resetting the
      poll — **F12**.
- [x] 2.6 Toolbar: repo pills + `/`-focusable search over
      `owner/repo#N`/title — **F10**; `j`/`k`/`r`/`?` keyboard
      accelerators + cheat-sheet — **F11**.
- [x] 2.7 Type scale step ≥1.25:1 — **F19**.

## 3. Task drawer (F20–F36)

- [x] 3.1 One verb across button/confirm/toast — **F20**; Requeue
      primary accent + sublabels, Re-triage demoted — **F21**; plain
      toast + Run-log link — **F22** (root 1.1), engine-invisible
      copy throughout.
- [x] 3.2 Park reasons actionable: link each to its issue/PR —
      **F23**; parked-at timestamp "latest park reason · Nd ago" —
      **F34**; h3 heading (no skip) + announced callout — **F31**.
- [x] 3.3 Receipt `<h4>` caption + command/exit-code prefix — **F24**;
      child refs `repo#id`, drop single-child repetition — **F25**;
      plain-language `fire()` failures — **F26**.
- [x] 3.4 Sending label "Starting…" + immediate refetch after 202 —
      **F27** (root 1.5 for focus); footer glossary/`<details>` +
      term tooltips — **F29**.
- [x] 3.5 Refactor drawer onto `useAction()` + `Toast.tsx` — **F30**;
      content-height panel / actions pinned — **F32**; touch targets
      (actions ≥32px, close 44px) — **F33**; badge/id font ≥12px —
      **F36**.

## 4. New task (F37–F55)

- [x] 4.1 CTA above the fold at 1365×768: sticky action row +
      two-column short fields (Title+Target, Scope+Touches, Exit
      gate) — **F37, F47** (sub-group headings + required marks).
- [x] 4.2 Client validation before confirm, inline plain-words errors
      under named fields, confirm stays open — **F38**; `<form>`
      submit/Enter, Cmd/Ctrl+Enter, Esc — **F41**; focus Confirm on
      open + live region — **F42** (root 1.5).
- [x] 4.3 Sending state "Creating…" + spinner + `aria-busy` — **F39**;
      one-line placeholder/hint per field + linked `issue-task.md` —
      **F40, F48**; explicit target selection ("choose a target") —
      **F45**; single screen-level toast slot — **F46**.
- [x] 4.4 Adjacent plain toast + Board link — **F44** (root 1.1);
      remove-× out of the creation form (hover/focus-only, 24px+) —
      **F49**; refusal keeps confirm open + Esc — **F50**.
- [x] 4.5 Tokenize `Screen.module.css` palette — **F51** (root 1.3);
      `.entryHint` ≥12px — **F52**; control-boundary contrast ≥3:1 —
      **F53**; disabled CTA reason hint — **F54**; type-scale step —
      **F55**.

## 5. Add-target folder dialog (F56–F69)

- [x] 5.1 Failed load: derive Up + error from `parentPath(typed)` —
      **F56**; empty-state "Press Up or check the path." — **F64**.
- [x] 5.2 Row semantics: chevrons on folders, badges on checkouts,
      Open control on a selected checkout — **F57, F61**; left type
      glyphs, hover-only hints — **F61**.
- [x] 5.3 Recents strip + incremental type-ahead + breadcrumb —
      **F58**; truncation "N entries, showing M" + fetch-on-scroll —
      **F59**; already-configured badge + duplicate-confirm block —
      **F60**.
- [x] 5.4 A11y: wire `aria-describedby` to footer hint,
      `aria-current` on picked row — **F62**; autoFocus path input
      pre-selected — **F63**; hover state ≥3:1 — **F68**.
- [x] 5.5 Polish: hover/error tokens (root 1.3) — **F65**; overlay dim
      ~0.5/blur — **F66**; 40px rows, 36–44px Close — **F67**; token
      font stack `--font` — **F69**.

## 6. Run (F70–F81)

- [x] 6.1 Per-row in-flight chip `Running · started HH:MM` + elapsed
      + confirm-gated Stop, persists until review — **F70, F72**.
- [x] 6.2 Row identity: key by task/child id, visible `Task`/`Child ·
      owner/repo#N` labels, plan scoped per row — **F71**.
- [x] 6.3 Plain toast "Watch it on Review" + disclosure — **F73**
      (root 1.1); per-row `Simulating plan…` + `aria-busy` —
      **F74**; Preview ghost-primary vs Triage secondary — **F75**.
- [x] 6.4 Per-row state chip + park-reason tooltip — **F76**;
      per-button help + lede destination — **F77**; one dismiss verb —
      **F78**; Enter/Space → Preview + "Preview all ready" — **F79**.
- [x] 6.5 Footer strip `N ready · N running · last run HH:MM` —
      **F80**; plain-language failure + Retry — **F81**.

## 7. Review (F82–F99)

- [x] 7.1 Verb split: link → "Open pull request" + external icon,
      button/confirm → "Run review"; actor named in lede — **F82,
      F91**; lede states queue size — **F94**; verb hint — **F98**.
- [x] 7.2 Honest data states: null → loading skeleton, error surfaced
      never "empty" — **F83**; empty copy with mechanism + Board link
      — **F85**; unparseable `prUrl` count reconciled — **F96**.
- [x] 7.3 Post-202 hold "Review started — see Run" keyed by target,
      verb disabled — **F84**; `target="_blank" rel="noreferrer"` —
      **F88**; toast link "Open GitHub review list" — **F89**.
- [x] 7.4 Evidence line `← parent · opened Nd · gates ●`, parent
      links to drawer — **F86**; stable sort by repo then PR —
      **F97**.
- [x] 7.5 Confirm focus/announcement/Esc — **F87** (root 1.5);
      `j/k/o/r` hints + "Run review for all (N)" — **F90**; link
      targets ≥24px — **F99**; filled primary, flat scale — **F92**;
      empty card frame dropped/filled — **F93**; toast auto-dismiss —
      **F95**.

## 8. Report (F100–F111)

- [x] 8.1 Auto-run on mount + target change, button "Re-run" —
      **F103, F106** (root 1.4 cache); target-keyed output + header
      `Report for owner/repo · run at HH:MM:SS` — **F100**; generation
      stamp + stale >60s flag — **F104**.
- [x] 8.2 Running label + completion announcement — **F101**;
      AbortController with Cancel button — **F102**; structured
      sections primary + raw disclosure — **F105**.
- [x] 8.3 Disabled-reason hint (loading targets / no targets) —
      **F107**; stale-marking after failed re-run + plain failures —
      **F110**; clock announcement via root 1.2 — **F111**.
- [x] 8.4 `--panel-alt` token — **F108** (root 1.3); target/report
      hint — **F109**.

## 9. System (F112–F128)

- [x] 9.1 Render refusal output in UI; verify `report` shares the
      root — **F112** (root 1.6); failing-fixture e2e if sandbox
      covers it.
- [x] 9.2 Stale results marking + run stamps — **F113** (root 1.4);
      auto-run on mount, button "Re-run" — **F116**; results persist
      across tabs — **F117** (root 1.4).
- [x] 9.3 Upgrade: version beside button + preflight latest + effect
      statement + buttons disabled while sending — **F114**; poll for
      terminal state "Upgrade finished — vX.Y.Z" — **F115**.
- [x] 9.4 Copy: lede names rows + button "Upgrade foundry" — **F118**;
      human check labels first, raw identifiers secondary — **F122**;
      badge legend/details — **F124**.
- [x] 9.5 Layout: verdict banner `N failed · N ok · N note` + grouped
      categories + collapsed paths — **F120**; header strip version ·
      targets · last checks — **F123**; filled primary + Confirm
      accent — **F119**; "Running…" + `aria-live` results — **F121**.
- [x] 9.6 Polish: Esc dismisses confirm — **F125**; copy icon per fix
      line + `R` — **F126**; button min-height 36/44 coarse — **F127**;
      `.checkBadge` ≥12px — **F128**.

## 10. Integration and verification

- [x] 10.1 Full gates: `pnpm lint && pnpm fmt:check && pnpm test &&
      pnpm test:browser && pnpm build` in `webui/`, `mise run verify`
      for Go, then commit the regenerated `webui/dist/` with the
      source (freshness check).
- [x] 10.2 Browser smoke at 1365×768 of Board, drawer, New task,
      folder dialog, Run, Review, Report, System: focus rings, sticky
      CTA above fold, honest loading/empty/stale states, no raw
      commands in toasts.
- [x] 10.3 Flip every ID in `docs/ui/critique-findings.md` to `fixed`
      and append the fix-phase log entry; `openspec validate` green.

## Workflow follow-up

- Archive after review (`openspec archive`), stacking on `add-ui-mode`
  and `add-target-onboarding` (archive those first while open).

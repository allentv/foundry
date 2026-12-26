# Tasks

Finding IDs map 1:1 to `docs/ui/critique-findings.md`; the backlog's
fix text and recorded 2026-12-26 decisions are authoritative. Each
task flips its IDs' `Status` to `fixed` and appends a fix-phase log
line at close (task 10.3).

## 1. Cross-screen roots (fix once, close many)

      `command`/`log` demoted to a `Toast.tsx` link/disclosure; drawer
      and Run/Review consume the shared helper — closes **F22, F44,
      F73** (+ F30's shared-contract half); verify with the toast
      tests asserting the plain message and no raw command text.
      separate `role="status"` node for transitions only (load /
      failure / recovery) — closes **F3, F111**; verify with a test
      that poll ticks announce nothing and transitions announce once.
      `tokens.css` roles (`--lane-parked`, `--chip-*`, `--badge-*`,
      `--parked-*`, `--toast-*`, `--hover`, `--danger`, `--panel-alt`,
      column-heading color) — closes **F17, F35, F51, F65, F108, F18**;
      verify with a grep for color literals outside `tokens.css` = 0.
      per target + generated stamp, last doctor result + run stamp —
      closes **F43, F103, F117**; verify by switching tabs and
      re-rendering each without loss.
      cancels + restores focus, refusal keeps confirm open with input
      intact — closes **F42, F87, F28** (pattern reused by screens);
      verify with focus assertions in the affected component tests.
      answer `200` with captured stdout on non-zero exit, `500` only
      when nothing ran — closes **F112** and covers `report`; verify
      with a Go test asserting `doctor` exit 1 → `200` + FAIL output,
      and a spawn failure → `500`.

## 2. Board (F1–F19)

      exception treatment for the Parked lane (full border/tint, never
      one-sided bar) — **F1, F6, F9** (lane gap + `Parked (needs you)`
      header); update `Board.test.tsx` id+title pins.
      **F2**.
      guidance on Inbox — **F5**; Unclassified lane for unknown
      columns — **F13**.
      `aria-label` "N of M child tasks done" — **F8**; card chevron
      affordance — **F16**.
      nav/lane to one term — **F14**; `Auto-updated Ns ago` + dot —
      **F15**; ⟳ refresh button calling `refresh()` and resetting the
      poll — **F12**.
      `owner/repo#N`/title — **F10**; `j`/`k`/`r`/`?` keyboard
      accelerators + cheat-sheet — **F11**.

## 3. Task drawer (F20–F36)

      primary accent + sublabels, Re-triage demoted — **F21**; plain
      toast + Run-log link — **F22** (root 1.1), engine-invisible
      copy throughout.
      **F23**; parked-at timestamp "latest park reason · Nd ago" —
      **F34**; h3 heading (no skip) + announced callout — **F31**.
      child refs `repo#id`, drop single-child repetition — **F25**;
      plain-language `fire()` failures — **F26**.
      **F27** (root 1.5 for focus); footer glossary/`<details>` +
      term tooltips — **F29**.
      content-height panel / actions pinned — **F32**; touch targets
      (actions ≥32px, close 44px) — **F33**; badge/id font ≥12px —
      **F36**.

## 4. New task (F37–F55)

      two-column short fields (Title+Target, Scope+Touches, Exit
      gate) — **F37, F47** (sub-group headings + required marks).
      under named fields, confirm stays open — **F38**; `<form>`
      submit/Enter, Cmd/Ctrl+Enter, Esc — **F41**; focus Confirm on
      open + live region — **F42** (root 1.5).
      one-line placeholder/hint per field + linked `issue-task.md` —
      **F40, F48**; explicit target selection ("choose a target") —
      **F45**; single screen-level toast slot — **F46**.
      remove-× out of the creation form (hover/focus-only, 24px+) —
      **F49**; refusal keeps confirm open + Esc — **F50**.
      `.entryHint` ≥12px — **F52**; control-boundary contrast ≥3:1 —
      **F53**; disabled CTA reason hint — **F54**; type-scale step —
      **F55**.

## 5. Add-target folder dialog (F56–F69)

      **F56**; empty-state "Press Up or check the path." — **F64**.
      Open control on a selected checkout — **F57, F61**; left type
      glyphs, hover-only hints — **F61**.
      **F58**; truncation "N entries, showing M" + fetch-on-scroll —
      **F59**; already-configured badge + duplicate-confirm block —
      **F60**.
      `aria-current` on picked row — **F62**; autoFocus path input
      pre-selected — **F63**; hover state ≥3:1 — **F68**.
      ~0.5/blur — **F66**; 40px rows, 36–44px Close — **F67**; token
      font stack `--font` — **F69**.

## 6. Run (F70–F81)

      + confirm-gated Stop, persists until review — **F70, F72**.
      owner/repo#N` labels, plan scoped per row — **F71**.
      (root 1.1); per-row `Simulating plan…` + `aria-busy` —
      **F74**; Preview ghost-primary vs Triage secondary — **F75**.
      per-button help + lede destination — **F77**; one dismiss verb —
      **F78**; Enter/Space → Preview + "Preview all ready" — **F79**.
      **F80**; plain-language failure + Retry — **F81**.

## 7. Review (F82–F99)

      button/confirm → "Run review"; actor named in lede — **F82,
      F91**; lede states queue size — **F94**; verb hint — **F98**.
      never "empty" — **F83**; empty copy with mechanism + Board link
      — **F85**; unparseable `prUrl` count reconciled — **F96**.
      verb disabled — **F84**; `target="_blank" rel="noreferrer"` —
      **F88**; toast link "Open GitHub review list" — **F89**.
      links to drawer — **F86**; stable sort by repo then PR —
      **F97**.
      `j/k/o/r` hints + "Run review for all (N)" — **F90**; link
      targets ≥24px — **F99**; filled primary, flat scale — **F92**;
      empty card frame dropped/filled — **F93**; toast auto-dismiss —
      **F95**.

## 8. Report (F100–F111)

      **F103, F106** (root 1.4 cache); target-keyed output + header
      `Report for owner/repo · run at HH:MM:SS` — **F100**; generation
      stamp + stale >60s flag — **F104**.
      AbortController with Cancel button — **F102**; structured
      sections primary + raw disclosure — **F105**.
      **F107**; stale-marking after failed re-run + plain failures —
      **F110**; clock announcement via root 1.2 — **F111**.
      hint — **F109**.

## 9. System (F112–F128)

      root — **F112** (root 1.6); failing-fixture e2e if sandbox
      covers it.
      auto-run on mount, button "Re-run" — **F116**; results persist
      across tabs — **F117** (root 1.4).
      statement + buttons disabled while sending — **F114**; poll for
      terminal state "Upgrade finished — vX.Y.Z" — **F115**.
      human check labels first, raw identifiers secondary — **F122**;
      badge legend/details — **F124**.
      categories + collapsed paths — **F120**; header strip version ·
      targets · last checks — **F123**; filled primary + Confirm
      accent — **F119**; "Running…" + `aria-live` results — **F121**.
      line + `R` — **F126**; button min-height 36/44 coarse — **F127**;
      `.checkBadge` ≥12px — **F128**.

## 10. Integration and verification

      pnpm test:browser && pnpm build` in `webui/`, `mise run verify`
      for Go, then commit the regenerated `webui/dist/` with the
      source (freshness check).
      folder dialog, Run, Review, Report, System: focus rings, sticky
      CTA above fold, honest loading/empty/stale states, no raw
      commands in toasts.
      and append the fix-phase log entry; `openspec validate` green.

## Workflow follow-up

- Archive after review (`openspec archive`), stacking on `add-ui-mode`
  and `add-target-onboarding` (archive those first while open).

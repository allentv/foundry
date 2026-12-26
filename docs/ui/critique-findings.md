# UI critique — findings backlog

Cross-session working file for the impeccable design critique of `webui/`.
Each critique run appends its screen section here; flip `Status` as fixes land.
Per-run archive snapshots live in `.impeccable/critique/` (score history for
`$impeccable polish`). This file is the actionable backlog.

- Status values: `open` · `partly fixed` · `fixed` · `wontfix` (with reason)
- Severity: P0 blocking · P1 major · P2 minor · P3 polish
- Fix phase decisions (2026-12-26): fix **all** findings, **state-visibility** first (F1, F2, F6), then a11y (F3, F4), then efficiency (F10–F12).

---

## Screen 1 — Board (Factory board) · score 25/40 (Acceptable) · run 2026-12-26

Snapshot: `.impeccable/critique/2026-12-26T02-50-10Z__webui-src.md`

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F1 | P1 | 6, 1 | Parked card `acme/api#42` | Highest-stakes state shows only repo id, title, grey `0/1` — no park reason, no "needs you" marker | Amber left border + one-line `Blocked — open for reason` sub-row + "Action needed" pill; update `Board.test.tsx` id+title+k/m pin | fixed |
| F2 | P1 | 1 | All task cards | No age/timestamp anywhere — staleness (core parked-task question) invisible | Mono relative-time meta line per card (`parked 2d`, `done 3h`) from task timestamps | fixed |
| F3 | P1 | 1 (a11y) | `App.tsx` header status | `role="status"` re-announces `Updated …` every 5 s poll — screen reader metronome | Visible timestamp `aria-live="off"`; separate `role="status"` node for transitions only (load/failure/recovery) | fixed |
| F4 | P1 | 4 (a11y) | `TaskCard.module.css` | `:focus-visible` = `border-color` change with `outline: none` — weaker than hover, lost across white lanes | `outline: 2px solid var(--accent); outline-offset: 2px` on `:focus-visible` | fixed |
| F5 | P1 | 10, 8 | Inbox/Ready/In progress/In review | Four identical bare "No tasks" rows — no guidance, repeated verification noise | Collapse empty lanes to 44px expandable strips (`Ready · 0 — nothing queued`); attach next action to Inbox (`file work with New task`) | fixed |
| F6 | P1 | 8 | Board region | 6 lanes in top 20% of 768px; ~75% void; Parked exception has same weight as Done | `.column { min-height: calc(100vh - 140px) }`; Parked lane exception treatment: amber header wash, `Needs you` suffix, red-tuned card accent | fixed |
| F7 | P2 | 4 | Top nav | 6 destinations (>5 guideline) | Move **System** to gear icon at header right → 5 choices | fixed |
| F8 | P2 | 2, 6 | Progress chips `0/1` `1/1` | Unlabeled denominator — children? gates? checks? | `title`/`aria-label` "1 of 1 child tasks done" derived from `task.progress` | fixed |
| F9 | P2 | 4 | Parked/Inbox boundary | Parked styled like workflow stage → parses as step 1 of happy path | 12px gap + vertical divider after Parked lane; header `Parked (needs you)`; mute workflow headers to one accent family | fixed |
| F10 | P2 | 7 | Board toolbar (absent) | No repo filter/search despite multi-repo promise — linear scroll of six lanes at scale | Filter row: repo pills (`acme/api ×`) + `/`-focusable search over `owner/repo#N` + title | fixed |
| F11 | P2 | 7 | Whole screen | No keyboard accelerators or hints | `j`/`k` card nav, `r` refresh, `?` cheat-sheet overlay | fixed |
| F12 | P2 | 3, 9 | Header status area | No manual refresh — passive passenger of the 5 s poll | ⟳ icon button right of timestamp calling `refresh()`, resetting poll timer, `aria-label="Refresh board"` | fixed |
| F13 | P2 | 5 | `Board.tsx` grouping logic | Unknown-column tasks **silently dropped** (version skew → tasks vanish) | Render in trailing `Unclassified` lane with count | fixed |
| F14 | P3 | 2, 4 | Nav `Review` vs lane `In review` | Two near-identical names for destination vs state | Rename to one term across nav/lanes/docs (e.g. nav `Reviews`) | fixed |
| F15 | P3 | 1 | Header timestamp | Seconds wall-clock, doesn't communicate auto-refresh | `Auto-updated 12s ago` + green dot; failure styling already exists | fixed |
| F16 | P3 | 6 | Task cards | Card is a button, no clickability signal | Right-chevron SVG on hover/focus; permanent muted at touch widths | fixed |
| F17 | P3 | 4 | `Board.module.css`, `TaskCard.module.css` | 6 hardcoded hex (`#7d4e00`, `#eaeef2`, `#dafbe1`, `#aceebb`, `#116329`, `#424a53`) bypass tokens | Promote to `--lane-parked`, `--chip-bg`, `--chip-done-*` in `tokens.css` | fixed |
| F18 | P3 | 4 | `h2._columnName` (detector) | Violet `#8250df` heading text — `ai-color-palette` anti-pattern | Tokenize into a defined palette role | fixed |
| F19 | P3 | 4 | Type scale (detector) | Body 12px / h2 13px / h1 16px — largest adjacent step 1.23:1 < 1.25:1 target (`flat-type-hierarchy`) | Widen one step or lean on weight contrast deliberately | fixed |

Strengths to preserve: resilient poll-failure copy ("Refresh failed — showing last data"), engine-invisible vocabulary, card→drawer progressive disclosure with confirm-gated destructive actions.

---

## Screen 2 — Task drawer · score 27/40 (Acceptable) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F20 | P1 | 2, 4 | Confirm `<span>` vs buttons | Press Requeue → confirm asks "Start implement?" — two naming systems for one action pair | Confirm restates clicked verb + consequence; one verb per action across button/confirm/toast | fixed |
| F21 | P1 | 5 | `.actions` row | Requeue/Re-triage equal-weight and identical; callout recommends Requeue but no button reflects it | Primary accent fill on Requeue ("restart implement" sublabel); demote Re-triage ("start over from triage") | fixed |
| F22 | P1 | 2 | Success toast | Prints raw CLI command + filesystem log paths — violates PRODUCT.md engine-invisible | "Implement started for acme/api#42 — watch it on the board" + small Run-log link. **Decided 2026-12-26: plain toast + Run-log link** | fixed |
| F23 | P1 | 6, 10 | `.ask` callout + park reasons | "address the reason below" — reasons are read-only; instruction unsatisfiable in-drawer | Make each reason actionable (issue link or copyable `foundry …` command), or reword to name where addressing happens. **Decided 2026-12-26: link each park reason to its issue/PR** | fixed |
| F24 | P2 | 6, 8 | `.receipt` `<pre>` | Receipt has no caption/command header; "Park reasons" has one | Matching `<h4>` "Receipt" in `.parkTitle` style + command or exit-code prefix | fixed |
| F25 | P2 | 4, 8 | `.head` vs `.childHead` | Same ref twice in two orders (`acme/api#42` vs `#42 acme/api`) | Child refs as `repo#id`; drop repetition if single-child | fixed |
| F26 | P2 | 9 | `fire()` fallbacks | Raw `HTTP {status}` and browser "Failed to fetch" | Pinned plain language: "Couldn't reach the local board — is the dashboard running?" / "Factory refused (409) — see reason above" | fixed |
| F27 | P2 | 1 | `.actionBtn:disabled`, post-202 | Sending = 40% dim only; after 202 badge still "Parked" until poll | Label → "Starting…" while sending; immediate board refetch after 202 | fixed |
| F28 | P2 | 7 | Confirm block | Clicked button unmounts → focus falls to `<body>` at the confirm step | `autoFocus` on Confirm when pending opens; Enter-to-confirm / Escape-to-cancel | fixed |
| F29 | P2 | 10, 6 | Drawer terminology | No help for Re-triage / receipts / park reasons anywhere | Tooltips on terms + one-line footer glossary or `<details>` "What do these do?" | fixed |
| F34 | P2 | 6 | `.park` list | Park reasons have no timestamp/ordering cue — newest unknown, order implicit | Add parked-at/observed-at to wire; render "latest park reason · 2d ago" | fixed |
| F30 | P3 | 4 | `fire()` vs `action.ts` | Drawer reimplements shared toast/POST contract (own Toast type dropped `backlog`, re-typed `startedText`) | Refactor onto `useAction()` + `Toast.tsx`; keep only `visit` guard wrapper | fixed |
| F31 | P3 | 4 (a11y) | `Dialog.Title` (h2) → `parkTitle` (h4) | Heading skips h3; callout unannounced (`aria-describedby={undefined}`) | h3 for "Park reasons"; `role="status"` on ask or restore `Dialog.Description` | fixed |
| F32 | P3 | 8 | Drawer panel below y≈340 | ~60% dead white in full-height panel | Content-height panel on short content, or pin actions to bottom | fixed |
| F33 | P3 | 4 | `.actionBtn` (≈26px), `.close` (28px) | Below 44×44pt touch convention | min-height 32px+ actions, 44px close | fixed |
| F35 | P3 | 4 | `TaskDrawer.module.css` (detector/B) | 15 hex + 2 rgba hardcoded, 0 in tokens.css | Tokenize (`--badge-*`, `--parked-*`, `--toast-*`); extends F17 to drawer | fixed |
| F36 | P3 | 8 | `TaskDrawer.module.css:35,113` | 11px fonts on `.id`, `.badge` — below 12px floor | ≥12px | fixed |

Overlay agreement: `skipped-heading` (h2→h4) caught independently by detector and design review (F31). Contrast: all pairs AA-pass (marginal 4.54 `#8250df` on `#fbefff`, 4.67 `#cf222e` on `#ffebe9`); disabled-button 4.24 = WCAG-inactive exempt.

Strengths to preserve: state-keyed `askFor` callout template · defensive confirm/refusal/`visit` contract · Radix dialog fundamentals with board visible behind scrim.

---

## Screen 3 — New task · score 22/40 (Acceptable, lowest of 3) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F37 | P1 | 8 | Card at 1365×768 | **Create task button below the fold** — exit unreachable after four prose fields | Sticky action row, or two-column short fields (Title+Target, Scope+Touches) so CTA clears 768px | fixed |
| F38 | P1 | 5, 9 | All five fields; `create()` | No client validation/required markers; 400 renders as `malformed body: exitGate is required` in top toast, field off-screen; confirm closes on refusal | `required`/`aria-required` + validate before confirm; inline plain-words error under named field; keep confirm open | fixed |
| F39 | P1 | 1 | `.btn:disabled` | Sending = opacity 0.6 only; no label change, no spinner, no `aria-busy` | Label → "Creating…" + spinner, `aria-busy` on card | fixed |
| F40 | P1 | 10, 6 | Lede + Scope/Touches/Exit gate labels | Zero contextual help; `issue-task.md` unlinked; "Touches" ambiguous | Muted one-line hint per label; link lede's `issue-task.md` to the template. **Decided 2026-12-26: one-line placeholder/example per field** (pairs with F48) | fixed |
| F41 | P1 | 7, 3 | Card / confirm row | Not a `<form>` (Enter dead), no Cmd/Ctrl+Enter, Esc doesn't cancel confirm | `form onSubmit`; Enter opens confirm, Cmd+Enter confirms, Esc cancels. **Decided 2026-12-26: keep the two-step confirm, add the accelerators; F50 folded in — confirm stays open on refusal** | fixed |
| F42 | P1 | 1, 3 | Create → confirm swap | Focused button unmounts → focus falls to `<body>`; confirm not announced | Focus Confirm on open (`useRef`); live region; restore focus on cancel | fixed |
| F43 | P1 | 3 | `App.tsx:104` | Draft destroyed by any tab switch — four prose textareas unmount | Lift form state to App or sessionStorage draft; restore on return | fixed |
| F44 | P2 | 1, 9, 2 | Toast above card; `action.ts startedText` | Success distant from CTA and machine-voiced (`202 started — <command>`) — **same root as F22** | Per F22 decision: plain message + Board link adjacent to action; command/log → disclosure. **One `action.ts` fix closes F22 + F44** | fixed |
| F45 | P2 | 5 | `NewTaskScreen.tsx:31` | Silent `targets[0]` auto-select; vanished slug silently retargets — costliest error (mis-filed task) | **Decided 2026-12-26: require explicit selection — "choose a target" until clicked** | fixed |
| F46 | P2 | 4 | `NewTaskScreen.tsx:58` + `TargetPicker.tsx` | Two independent `role="alert"` toast regions on one screen | One screen-level toast slot | fixed |
| F47 | P2 | 8, 4 | Card interior | Flat hierarchy: Title identical to prose boxes; no required marks; ~40% right column dead | Sub-group headings ("Task" / "issue-task.md sections"); required marks; two-column short fields | fixed |
| F53 | P2 | 4/9 (1.4.11) | `--border #d0d7de` on white | Control-boundary contrast 1.45:1 vs 3.0 non-text threshold (debated — label identifies field) | Darken border for controls or add boundary where 1.4.11 applies | fixed |
| F48 | P3 | 6 | Four textareas | Blank mono boxes, no placeholder/example | One-line placeholder per field (e.g. "Files and modules this change touches — src/, dagu/*.yaml") | fixed |
| F49 | P3 | 3, 4 | Target row × (~14px) | Destructive remove inside creation form, tiny target | Move removal to System; or hover/focus-only × with 24px+ hit area | fixed |
| F50 | P3 | 3, 7 | Confirm row | Mandatory two-step confirm for low-risk local action; refusal closes it | One-click + undo-able toast, or keep confirm open on refusal (+ Esc, see F41) | fixed |
| F51 | P3 | 4 | `Screen.module.css` (B) | 16 color occurrences, 6 values, 0 tokenized (header comment admits 2nd palette) | Tokenize; extends F17/F35 pattern | fixed |
| F52 | P3 | 8 (B) | `Screen.module.css:481` | 11px `.entryHint` on-screen — below 12px floor | ≥12px | fixed |
| F54 | P3 | 5 (B) | Disabled `.btnPrimary` | Resting-disabled CTA renders 2.57:1 (WCAG-exempt but ghosted) | Raise disabled contrast or hint why disabled ("pick a target") | fixed |
| F55 | P3 | 4 | Type scale (overlay) | body 14 / h2 15 / h1 16 = 1.07:1 step — flatter than board's 1.23:1 | Widen step or use weight/size deliberately | fixed |

Agreement note: F44 and drawer F22 share one root cause (`action.ts startedText`) — fix once (decided: plain message + link).

Strengths to preserve: confirm-refusal-preserve contract (keystrokes never lost) · target management co-located with the decision · disciplined token-driven restraint with solid a11y bones.

---

## Screen 4 — Add-target folder dialog · score 31/40 (Good, strongest of 4) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F56 | P1 | 1, 3, 9 | `FolderBrowser.tsx` `load()` ~L49–61, `up` L110 | After failed load, `Up` derives from the *stale previous* listing — recovery control points at the wrong directory | Derive `up` from `parentPath(pathInput.trim())` on failure so Up and error describe the same directory | fixed |
| F57 | P1 | 4, 3, 5 | Entry rows, `FolderBrowser.tsx` L149–196 | Two opposite click semantics on near-identical rows: folder → navigate, checkout → select; checkouts can never be entered | Chevron on navigable rows, repo badge on checkouts, allow entering a selected checkout (Open control). **Decided 2026-12-26: Open control + distinct row affordances** | fixed |
| F58 | P1 | 7, 6 | Path bar + entries | No type-ahead, recents, breadcrumb, or home shortcut — every visit re-walks the tree | Incremental type-ahead + "Recent checkouts" strip + breadcrumb segments. **Decided 2026-12-26: hybrid — recents + type-ahead + breadcrumb, walker kept as-is** | fixed |
| F59 | P2 | 1, 7 | Truncation branch, `FolderBrowser.tsx` L200–205 | Entries past server cap unreachable; notice only after the fact | Incremental fetch-on-scroll; show true total ("142 entries, showing 40") | fixed |
| F60 | P2 | 6, 5 | Picker list + confirm | Already-configured targets unmarked — can confirm a duplicate | Badge matching rows "on board"; disable Confirm with inline note | fixed |
| F61 | P2 | 8 | `.entryBtn`/`.entryHint` (`Screen.module.css` L440–483) | 15 identical rows, repeated right-aligned "folder" = noise; checkouts don't stand out | Left type glyphs, hint on hover/focus only, checkout rows lifted | fixed |
| F62 | P2 | 4, 6 | `FolderBrowser.tsx` L119 + entry buttons | `aria-describedby={undefined}` drops footer guidance from SR tree; `aria-pressed` misframes single-select list | Wire describedby to footer hint; `aria-current="true"` on picked row; nav rows plain buttons | fixed |
| F63 | P2 | 7, 10 | Initial focus (Radix first-tabbable) | Opens focused on Close × — Enter immediately closes; path field is the real entry point | `autoFocus` path input with text pre-selected | fixed |
| F68 | P2 | 1.4.11 | `.entryBtn` hover (`Screen.module.css` L457) (B) | Hover state 1.06:1 vs white — fails as sole state indicator (selected rescued by accent border 4.88:1, hover isn't) | Give hover a visible border/background ≥3:1 or pair with another cue | fixed |
| F64 | P3 | 9 | Empty state, `FolderBrowser.tsx` L196 | "This folder is empty." names state, suggests no move | Append "Press Up or check the path." | fixed |
| F65 | P3 | 4 | `Screen.module.css` L457,462,476,512,522 | Hover/selected `#f6f8fa`, error `#cf222e` hardcoded (dialog region) | Add `--hover`/`--danger` tokens (extends F51) | fixed |
| F66 | P3 | 8 | `.overlay` L343–349 | 0.35 dim leaves background form fully legible — competes with modal | Deepen to ~0.5 or backdrop blur | fixed |
| F67 | P3 | 4 | `.entryBtn` (32px), `.close` (28×28), `.btn` (~28–31px) (B computed) | Pass WCAG 2.2 24px floor, fail 44px platform guideline | 40px row minimum, 36–44px Close | fixed |
| F69 | P3 | 4 | Page font (overlay detector) | Primary font arial — 76% of text (`overused-font`) | Deliberate stack in tokens (`--font`) and reference it | fixed |

Cross-links: F68 deepens F53 (path-input border 1.45:1 is the sole visible edit affordance); F65 extends F51; F52 carried into this dialog's rows.

Strengths to preserve: commit-point triple-check (slug → path → named confirm) · errors that ship the exact fix command · conditional footer UI (guidance → actions only when a selection exists).

---

## Screen 5 — Run · score 25/40 (Acceptable) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F70 | P1 | 1 | `RunScreen.tsx` `confirmRun` / rows | After Confirm run, plan vanishes and row rests — **the Run screen shows no run**; no in-flight state anywhere | Per-row status chip `Running · started 1:43 PM` + *View progress* link, persists until review; clear on refusal. **Decided 2026-12-26: Run stays launchpad+monitor — chip + elapsed + Stop (F72 folds in)** | fixed |
| F71 | P1 | 6, 4 | `runRows`; rows 1–2 / 3–4 in screenshot | Task and child render byte-identical (18px indent only); `key={row.target}` collides; one `plan` state opens on both rows; SR hears duplicate items | Key by `task.id` + child identity; visible `Task`/`Child · acme/web#9` labels; scope plan to row key. **Decided 2026-12-26: keep both rows with labels (not folded)** | fixed |
| F72 | P1 | 3 | Absent control after `confirmRun` | No stop/cancel for a started run — from the screen that started it | Confirm-gated *Stop run* on in-flight row, or persistent *Open run log / View progress* | fixed |
| F73 | P1 | 2 | `action.ts` `startedText` toast | Third occurrence of engine-leaking `202 started — <command> (run log: …)` — **same root as F22 + F44; one fix closes all three** | Per decided F22: plain message + destination ("Watch it on Review"), command/log in disclosure | fixed |
| F74 | P2 | 1 | `preview` + `.btn:disabled` | Sync dry-run feedback = opacity 0.6 only; no spinner/live region until response | Per-row `Simulating plan…` + `aria-busy` | fixed |
| F75 | P2 | 8 | Row buttons (screenshot x≈744–931) | *Preview run* (read) and *Triage* (mutate) visually identical; no primary | Preview as ghost-primary accent; Triage stays secondary | fixed |
| F76 | P2 | 6 | `runRows` rendering | Rows omit `column`/`progress`/`parkReasons` — must recall Board to choose safely | Muted state chip per row (`Ready` / `Parked: needs triage` / `2/3 children`), park reasons as tooltip | fixed |
| F77 | P2 | 10, 2 | Lede + Triage button | "triage is one confirm away" explains mechanism, not meaning; results destination unmentioned | Per-button help (`Triage: check labels and readiness before implement`); lede names destination ("Confirmed runs land in Review") | fixed |
| F78 | P3 | 4 | Plan *Dismiss* vs triage *Cancel* | Same abandon-verb, two names, 200px apart | One verb for both | fixed |
| F79 | P3 | 7 | Whole screen | No batch preview/confirm, no filter — N tasks = 2N clicks | Enter/Space → Preview on focused row; card-level *Preview all ready* | fixed |
| F80 | P3 | 8, 1 | Empty region below y≈470 | Monitoring screen answers none of "what's queued / ran / how long" | Footer strip `2 ready · 1 running · last run 1:40 PM` or recent-runs list (data exists in payload) | fixed |
| F81 | P3 | 9 | `action.ts` catch path | Network failure = `Action request failed — <msg>`, no retry | Plain language + *Retry* re-invoking last action | fixed |

Agreements: `.output` hex already in F51 · default `.btn` border 1.45:1 deepens F53 · `.btn` size in F67 pattern · disabled 4.24 in F54 pattern · overlay found only page-level F69/F55. **Riley flag: plan/toast lost on navigation — same class as F43 (state unmounts).**

Strengths to preserve: two-step dry-run → confirm gating · inline dismissible confirms · refusals that teach (`Backlog: N` + Open review queue link).

---

## Screen 6 — Review · score 26/40 (Acceptable) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`
Evidence: screenshot + live page both show the **empty** queue; populated-row observations are source-derived.

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F82 | P1 | 2, 4 | `ReviewScreen.tsx:67-68, 92-96, 72` | Two adjacent accent controls named "Review": link (opens GitHub) vs button (burns an omp run); confirm says "Run review" | Link → "Open pull request" + external icon; button + confirm → "Run review"; name actor in lede. **Decided 2026-12-26: verb split** | fixed |
| F83 | P1 | 1, 5 | `ReviewScreen.tsx:51, 60` | `board === null` (initial + failed fetch) renders **false** "The review queue is empty." | null → loading skeleton; error-with-no-data → surface failure, never "empty" | fixed |
| F84 | P1 | 1, 5 | `ReviewScreen.tsx:46-49, 92-96` | Post-202 row byte-identical; duplicate-run window until ≤5s poll; outcome never shown here | Hold row in "Review started — see Run" keyed by target; disable verb; surface outcome inline | fixed |
| F85 | P1 | 10, 6 | `ReviewScreen.tsx:60` | Empty state: bare sentence, no mechanism, no Board link | "Nothing awaiting review. Children arrive here when a task opens a draft PR. → Board" | fixed |
| F86 | P2 | 6 | `ReviewScreen.tsx:62-69` | Rows lack parent task, PR age, gate status — product's unique evidence absent | Secondary line `← parent · opened 2d · gates ●` from board data; parent links to drawer. **Decided 2026-12-26: full evidence line (anti-GitHub argument for this screen)** | fixed |
| F87 | P2 | 3, 4 | `ReviewScreen.tsx:70-86` | Confirm swap destroys focus; prompt `<span>` unannounced; no Esc | Focus Confirm on open; `role="alertdialog"`/live region; Esc cancels; restore focus | fixed |
| F88 | P2 | 3 | `ReviewScreen.tsx:67` | `rel="noreferrer"` without `target="_blank"` — same-tab GitHub exit unmounts SPA, Back lands on Board | `target="_blank" rel="noreferrer"` | fixed |
| F89 | P2 | 4 | Review lede vs `Toast.tsx:18` + `actions.go:473` | "review queue" = local screen here, GitHub label list in toast link | Toast link → "Open GitHub review list"; reserve "review queue" for this screen | fixed |
| F90 | P2 | 7 | Screen-wide | No keyboard model, no batch: N items = 2N clicks | `j/k/o/r` hints; "Run review for all (N)" posting sequentially with per-row progress | fixed |
| F91 | P2 | 2, 10 | `ReviewScreen.tsx:56, 96` | omp-runs/you-merge agency never stated | Lede names it: "…omp reviews the PR; you merge on GitHub" | fixed |
| F99 | P2 | 4/9 (2.5.8) | `.rowLink` (`Screen.module.css:179-183`), `.toastLink` (B computed) | Standalone links render ~18–19px tall — **fails WCAG 2.2 24px floor** (spacing exception not met) | padding/min-height ≥24px | fixed |
| F92 | P3 | 8 | `Screen.module.css:71-83, 152-161` | Outline `.btnPrimary` = same weight as adjacent link; flat 15/14px scale | Filled accent primary; link demoted; title 18–20px | fixed |
| F93 | P3 | 8 | Screenshot + card CSS | One sentence in a full-width card; ~85% dead canvas; card implies loading | Drop frame for empty state or fill with count + refresh + Board link | fixed |
| F94 | P3 | 1, 6 | `ReviewScreen.tsx:56` | Static lede; queue size never stated (the number the screen exists for) | Dynamic: "3 pull requests awaiting review." | fixed |
| F95 | P3 | 9 | `Toast.tsx` | No dismiss; stale 202 toast persists | Auto-dismiss ok-kind ~6s or close button; keep `role="alert"` | fixed |
| F96 | P3 | 6 | `ReviewScreen.tsx:21-27` | Child with unparseable `prUrl` silently dropped — count never reconciles | Count skipped + muted footer, or normalize URL server-side | fixed |
| F97 | P3 | 7 | `ReviewScreen.tsx:17-37` | Board iteration order; no sort/group | Stable sort by repo then PR number; `createdAt` for age sort | fixed |
| F98 | P3 | 10 | Screen-wide | What the `review` verb does/where verdict lands explained only post-click | One-line hint under lede or on confirm row | fixed |

Strengths to preserve: single confirm→POST→refusal→202 contract shared across screens · product's own vocabulary/palette · structural a11y basics (named section, heading order, aria-current beyond color).

---

## Screen 7 — Report · score 26/40 (Acceptable) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`
Evidence: screenshot = pre-run empty state (itself evidence for F103); populated-state rows are source-derived.

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F100 | P1 | 1, 5, 9 | `ReportScreen.tsx:10-12, 27-31` | Target switch shows **old target's report under the new name** until re-run — silent misattribution | Clear output on target change, or store per-target + header `Report for acme/api · run at HH:MM:SS` | fixed |
| F101 | P1 | 1, 7 | `ReportScreen.tsx:47-49` | Seconds-long run signalled only by disabled/opacity; no "Running…", no aria-busy, no completion announcement | Label swap + `role="status"` completion announcement | fixed |
| F102 | P1 | 3 | `ReportScreen.tsx:35-40` | No AbortController — hung request kills the button until full page refresh | AbortController ref; button → "Cancel" while sending | fixed |
| F103 | P1 | 3, 6, 7 | `ReportScreen.tsx:9`, `App.tsx:97-103` | Output ephemeral — tab away/reload wipes it; every revisit costs a click (screenshot proof) | Cache last report per target (module map / sessionStorage) + timestamp; render on mount; button = "Re-run". **Decided 2026-12-26: auto-run on mount + target change (F106 folds in)** | fixed |
| F104 | P1 | 1, 5 | `ReportScreen.tsx:33-46`; header `App.tsx:77-80` | No generation time — board poll clock masquerades as report freshness | Stamp `generated 14:41:02 · 38s ago`; stale >60s flagged + one-click re-run | fixed |
| F105 | P2 | 2, 4, 8 | `ReportScreen.tsx:46` + `.output` CSS | Raw `<pre>` CLI dump contradicts engine-invisible promise; structured `.rows`/`.checkBadge` vocabulary already exists | Parse three sections (queue/backlog/worktrees) into structured blocks; raw behind disclosure. **Decided 2026-12-26: structured primary + raw disclosure** | fixed |
| F106 | P2 | 7, 6 | `ReportScreen.tsx:43-44` | Read-only report must be manually run every entry/target switch | Auto-run on mount + target change; button = "Re-run" | fixed |
| F107 | P2 | 5, 1 | `ReportScreen.tsx:51` | Disabled with no reason; zero-target users get dead end + misleading "run one" copy | Inline `aria-describedby` hint ("Loading targets…" / "No targets configured — add one under New task") | fixed |
| F110 | P2 | 9 | `ReportScreen.tsx:35-40`, `action.ts:63-66` | After error, previous output stays unlabeled; network failure raw message | Dim/mark stale ("Showing previous report from 14:41 — re-run failed"); plain-language failures | fixed |
| F108 | P3 | 4 | `Screen.module.css:131` | `.output #f6f8fa` outside tokens | `--panel-alt` token (extends F51) | fixed |
| F109 | P3 | 10, 2 | Lede only | Target/report help absent | Hint under select + title tooltip contrasting report/run/review | fixed |
| F111 | P3 | 1 | `App.tsx:77-80` | Header clock re-announced every 5s — same root as board F3 | Announce transitions only; clock `aria-live="off"` | fixed |

Cross-links: F111 shares root with F3 · F108 extends F51 · `.select` 1.45:1 border is another F53 instance (no new ID) · `.checkBadge` 11px belongs to SystemScreen → run 8.

Strengths to preserve: honest single-action empty state · actionable refusal recovery (reason + backlog + review link) · no ceremony on a read-only verb (labelled select, focus outlines, aria-current).

---

## Screen 8 — System · score 21/40 (Acceptable, lowest of 8) · run 2026-12-26

Snapshot: written this run — see `.impeccable/critique/`
Evidence: screenshot = pre-run empty state; post-run claims source-derived (`sandbox/expected/doctor.txt`).

| ID | P | Heuristic(s) | Where | Problem | Fix | Status |
|----|---|--------------|-------|---------|-----|--------|
| F112 | **P0** | 9, 1 | `SystemScreen.tsx` `runChecks()`, `internal/board/actions.go:329-336`, `internal/cli/doctor.go` | `doctor` exit 1 (any failed check) → HTTP 500, **stdout diagnosis discarded**; FAIL rows + fix lines unreachable in production. Unit test mocks 200; sandbox never clicks. **`report` shares this root — verify Report screen too** | Sync path: non-zero exit **with non-empty stdout → 200 with that output** (500 only for "couldn't run"); render refusal output in UI; e2e against failing fixture. **Decided 2026-12-26: batch into fix wave (highest priority within it)** | fixed |
| F113 | P1 | 1, 9 | `SystemScreen.tsx:57-61` | Failed re-run keeps previous all-clear rows under an error toast — a plausible lie | Clear `view` or mark stale ("results from HH:MM — could not refresh"); stamp every result set | fixed |
| F114 | P1 | 5 | `SystemScreen.tsx:74-93` | Upgrade confirmed blind: no current/latest version, no effect statement; Cancel clickable mid-POST | Version beside button, preflight latest, name effect; disable both confirm buttons while sending | fixed |
| F115 | P1 | 1 | `SystemScreen.tsx:63-66` + `action.ts startedText` | Upgrade answers 202 then nothing — no completion/failure/version signal | Poll version after start; terminal state in-card ("Upgrade finished — vX.Y.Z" / failed + log link) | fixed |
| F116 | P1 | 6, 8, 7 | `SystemScreen.tsx:96-98` | First visit dead end: no auto-run of a read-only verb, no coverage hint | Auto-run on mount (pairs with F103 decision) or actionable hero ("Check PATH tools, policy files, workflow configs"). **Decided 2026-12-26: auto-run on mount, button = "Re-run"** | fixed |
| F117 | P1 | 1 | `App.tsx:108` + `SystemScreen.tsx:51` | Results unmount on tab switch — same class as F43/F103 | Lift to App state or sessionStorage with run timestamp | fixed |
| F118 | P2 | 2, 4 | Lede vs button vs CLI | "self-update action" / "Upgrade" / `upgrade` drift; "Environment" undersells coverage | Lede names nouns of the rows + the button; button → "Upgrade foundry" | fixed |
| F119 | P2 | 4, 8 | `Screen.module.css:57-82` | Primary is outline; plain hover *becomes* primary; Confirm == Cancel weight | Filled accent primary; neutral secondary hover; accent fill on Confirm | fixed |
| F120 | P2 | 8, 1 | `SystemScreen.tsx:106-112` + output/checks CSS | Verdict buried in raw `<pre>` below 21 flat rows at equal weight with config paths | Top verdict banner ("1 failed · 19 ok · 1 note"), grouped categories, paths in collapsed Details | fixed |
| F121 | P2 | 1 | `SystemScreen.tsx:76-80` | Multi-second run signalled by opacity only; results unannounced | "Running…" label; `aria-live="polite"` on results | fixed |
| F122 | P2 | 2 | Doctor rows (`omp`, `dagu`, `extension/index.ts`, `FOUNDRY_CHARTER`) | Raw engine names/config paths as primary reading — violates engine-invisible | Human check label first; raw identifier secondary; paths framed as the fix | fixed |
| F123 | P2 | 1, 6 | Whole screen | No version, targets, or last-check time — "System" shows no system state at rest | Header strip: version · N targets · last checks HH:MM | fixed |
| F124 | P3 | 10, 2 | No help affordances | Badge/note vocabulary undefined | Badge legend + tooltip/details for `note` rows; link doctor docs | fixed |
| F125 | P3 | 3 | Confirm row | Esc doesn't dismiss inline confirm | Keydown/Esc handler shared with drawer pattern | fixed |
| F126 | P3 | 7 | Screen-wide | No copy on `fix:` lines, no re-run shortcut | Copy icon per fix line; `R` shortcut while focused | fixed |
| F127 | P3 | 4 | `.btn` | ~31px targets, below 44px coarse-pointer guidance | `min-height: 36px` / 44px under `(pointer: coarse)` | fixed |
| F128 | P3 | 8 (B) | `Screen.module.css:217` `.checkBadge` | **11px — the status word (ok/FAIL) is the most important glance text and the smallest** (confirmed by B) | ≥12px (and ideally larger for the verdict) | fixed |

Strengths to preserve: inline confirm on Upgrade (shared vocabulary) · check-row pattern with text badges + attached fix lines · semantic scaffolding (headings, ul/li, aria-current, focus outlines).

---

## Series complete (8/8) — scores

| Screen | Score | P0 | P1 | P2 | P3 |
|--------|-------|----|----|----|----|
| Board | 25/40 | 0 | 6 | 7 | 6 |
| Task drawer | 27/40 | 0 | 4 | 7 | 6 |
| New task | 22/40 | 0 | 7 | 5 | 7 |
| Add-target dialog | 31/40 | 0 | 3 | 6 | 5 |
| Run | 25/40 | 0 | 4 | 4 | 4 |
| Review | 26/40 | 0 | 4 | 7 | 7 |
| Report | 26/40 | 0 | 5 | 4 | 3 |
| System | 21/40 | 1 | 5 | 6 | 5 |
| **Total** | — | **1** | **38** | **46** | **43** (128 findings) |

Cross-screen roots (fix once, close many): `action.ts startedText` (F22+F44+F73) · `App.tsx` live-region clock (F3+F111) · sync-verb exit-code contract (F112, likely Report too) · tokenless palette (F17+F35+F51+F65+F108+F128-adjacent) · ephemeral screen state (F43+F103+F117) · focus-destroying confirm swaps (F42+F87, F28 pattern).

---

## Fix-phase log

Append entries as fixes land: `YYYY-MM-DD · F-ID(s) · what changed · commit ref`.

**Fix wave queued 2026-12-26 (session ended after critique series; nothing fixed yet).** Order of attack: ① cross-screen roots — `action.ts startedText` (F22+F44+F73), sync exit-code contract F112 (+ Report verification), `App.tsx` clock (F3+F111), tokenless palette (F17+F35+F51+F65+F108), ephemeral state (F43+F103+F117), confirm-swap focus (F42+F87) ② all P1s per screen ③ P2s ④ P3s. All per-screen decisions already recorded inline above (2026-12-26).

2026-12-26 · F1–F128 · fix wave landed — 9 slices (cross-screen roots + all 8 screens), all 128 findings `fixed`; gates green: oxlint/oxfmt, 129 unit + 18 browser tests (chromium), `go vet`/`go test`/golangci-lint 0 issues, `openspec validate` valid, live DOM smoke (folder dialog F56–F63 verified against the running dashboard). · 52b2d9cd98

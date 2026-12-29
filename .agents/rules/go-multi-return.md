---
description: Go multi-value returns: ≤2 data values plus trailing error as plain returns; ≥3 data values or one cohesive concept → struct plus error; error never a struct field.
alwaysApply: true
---

# Go multi-value return shape

When writing Go in this repository:

- Plain multi-returns carry **at most two data values plus `error`**,
  consumed at the call site:
  `func f() (a T, err error)` / `func f() (a T, b U, err error)`.
- When the data values form **one concept** (a snapshot, a
  recovery/context bundle, a result record) or there are **three or
  more** of them, return a **struct plus `error`** instead.
- `error` never becomes a struct field — the trailing `err` with
  `if err != nil` stays the contract.

Applied example in this repo: `journal.Tail()` returns
`(Recovery, error)`, where `Recovery{Summary, Entries, Quarantined}`
is the one concept.

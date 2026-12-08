# Code Review Rubric

This document defines the canonical code review process and rubric for `markov-oracle`. Every pull request and submodule review MUST apply these standards consistently.

---

## Process: Submodule Scan & Execution Boundary (Before Reviewing)

1. **Confirm action boundary**: State whether the task is **review-only** (post findings with exact `file:line`) or **remediate** (implement fixes in an isolated worktree and open a PR — never commit directly on `main`).
2. **Pre-review submodule scan**: Peek into the files in scope first to surface domain- or tech-specific invariants (e.g., Cypher parameterization, SSRF dialer rules, numerical `NaN`/`Inf` checks, stdio framing). Record module-specific standards independently and only generalize into this global rubric after a pattern recurs across multiple modules.
3. **Verification command**: Always run `make check` (sets `CGO_LDFLAGS`/`DYLD_LIBRARY_PATH` for `librelate_ffi` and runs `gofmt`, `go vet`, `go test -count=1 ./...`).

---

## Code Review Rubric

### 1. Correctness, Determinism & Error Handling *(Critical)*
- [ ] **Correctness**: Logic bugs, nil derefs, boundary/math edge cases (`NaN`/`±Inf` where applicable).
- [ ] **No silent error swallowing**: Never silently discard errors (`_ = ...` or `if err == nil`) on state, persistence, mutation, or config-init paths.
- [ ] **Determinism & reproducibility**: Deterministic ordering with full `sort.Slice` tie-breakers (never rely on Go map iteration order), consistent line-ending/input normalization, reproducible outputs.
- [ ] **Bounded resources & explicit lifecycle**: Ensure caches/maps, buffers, pools, and external calls have sensible bounds, timeouts, and `Close()`/`defer` teardown; `context.Context` as first param (never stored in structs) with cancellation propagation.
- [ ] **Closed-vocabulary types**: Validate finite-set types/enums at boundaries and fail explicitly on unknown or missing states (never silently pass).

### 2. Security & Trust Boundaries *(Critical)*
- [ ] Untrusted input validation (parameterized queries / read-only guards, AST/sandbox policies, SSRF/redirect checks, payload size limits, path traversal).
- [ ] No secret/env leakage or unintended writes to read-only assets.

### 3. Prose-Readable Public Functions, Size & Design *(Warnings / Critical at Hard Limits)*
- [ ] **Prose readability**: Public functions SHOULD read like declarative domain prose — intent clear without diving into implementation details (push mechanics to leaf helpers/adapters).
- [ ] **Function size & cognitive complexity**:
  - Code smell threshold: **> 25 LOC** (accounting for Go error handling) — inspect whether leaf mechanics should be extracted.
  - Hard limit (**MUST** decompose): **> 75 LOC** or **cognitive complexity > 15** (exception: flat dispatch switches or pure data builders).
- [ ] **File size & cohesion**: Target **200–400 LOC** per file organized by responsibility; **> 500 LOC** triggers a split review (exceptions: generated files, table-driven `*_test.go`, or pure data/spec files where splitting doesn't improve clarity).
- [ ] **Single source of truth / cross-layer contract parity**: Shared defaults, DTOs, tool names, and helper contracts live in one canonical place — no copy-paste drift across layers.
- [ ] **Delete / simplify pass**: Dead code, unused interface methods, speculative flags/hooks, hardcoded data that belongs in config/graph.
- [ ] **Separation of concerns**: Keep domain core clean of ports/adapters mechanics.

### 4. Effective Go & Repo Standards *(Warnings)*
Reference: [Effective Go](https://go.dev/doc/effective_go) & Go Code Review Comments.
- [ ] **Control flow & formatting**: `gofmt -w -s`, early returns (keep happy path un-indented), omit redundant `else` after `return`, avoid naked returns in non-trivial functions.
- [ ] **Naming**: `MixedCaps`, 1–2 letter receiver names (no `this`/`self`), consistent initialisms (`ID`, `URL`, `URN`, `MFPT`), avoid package stutter, no `Get` prefix on getters, canonical `CONTEXT.md` terms (no avoided anti-terms).
- [ ] **Data & interfaces**: Useful zero values, prefer `var s []T` over `[]T{}` unless non-nil JSON is required, small consumer-side interfaces (accept interfaces, return concrete types).
- [ ] **Errors**: Never `panic` in library code, wrap with `%w`, check with `errors.Is`/`errors.As`, lowercase error strings with no trailing punctuation.
- [ ] **Doc comments**: Full sentences starting with symbol name, explain *why*, zero raw LaTeX backslashes.

### 5. Testing Standards *(Warnings / Suggestions)*
- [ ] **MUST** use uppercase RFC 2119 keywords (`MUST`, `MUST NOT`, `SHOULD`, etc.) in `testCase.name` for specable/contract behaviors.
- [ ] **MUST NOT** use RFC 2119 keywords for non-specable tests (iterated examples, internal helpers) or in `Test*` function names.
- [ ] Table-driven `type testCase struct` inside test functions, `t.Context()`, `testify/require` (fail-fast).
- [ ] Tests cover negative, boundary, and error-contract paths (not just happy path) and `make check` passes clean.

### 6. Working How-Tos / Runbooks *(when present)*
- [ ] Verify any runbooks or how-tos covering the module have working commands, flags, and paths matching current code.

---

## Required Review Output Format

- **Files Reviewed** (`path:lines`)
- **Submodule-Specific Standards Discovered** (from pre-review scan)
- **Critical (must fix)** — `file:line` + impact
- **Warnings (should fix)** — `file:line` + fix
- **Delete / Simplify** — dead code or over-abstractions to remove
- **Suggestions (nit)** — optional polish

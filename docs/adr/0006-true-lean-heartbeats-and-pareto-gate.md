# ADR 0006: True Per-Declaration Lean 4 Heartbeats, Full-Corpus Oracle & Strict Pareto Gate

- **Status:** Accepted
- **Date:** 2026-12-13
- **Issue:** #68 (`fix(leanbench): replace wall-clock heartbeat proxy with true per-declaration Lean 4 heartbeats and strict Pareto gate`)
- **Supersedes / Refines:** V1 `oracle.go` wall-clock heartbeat proxy (`elapsed.Milliseconds()`) and standalone Mathlib mirror evaluation for upstream `riemann-hypothesis` claims.

---

## 1. Progress Checkpoint

### Verified & Retained
- **Full-Corpus Fail-Closed Local Oracle (`rh-olean-cache`):** 14 GB named Docker/Podman volume containing SHA-256 verified `.olean` artifacts for Lean `v4.37.0-rc1`, Mathlib (`9,133` modules), `TauCeti` (`5,035` modules), and `riemann-hypothesis` (`821` modules), mounted read-only (`:ro`) under `--network none --read-only --cap-drop ALL`. Warm single-file verification runs in ~1.7–2.5s.
- **In-Place File Slicer (`internal/leandag/enrich.go`):** Replaces a target theorem inside its real upstream file while preserving `module`, `public import`, `open`, `namespace`, and `variable` scope.
- **Lean 4.37 Module Header Support (`internal/leanbench/docker/probe.go`):** Hoists `module` before `import Lean` and preserves `public import` directives.
- **Corpus DAG (`data/lean_dag.rl`):** 2,209 modules, 24,618 declarations, 19,231 proofs indexed with `proof_lines` and `in_degree`.
- **Scale 1–4 `Expr.size` Benchmarks:** All standalone suite `Expr.size` measurements (`core.json` 90.0%, `mathlib.json` 98.0%, `rh.json` 50.4%) were directly traversed from kernel `.thmInfo.value` and remain valid *for those standalone suites*.

### Retracted & Corrected
- Retracted the standalone-mirror `-58.7%` (`2,840 → 1,163`) claim for `New.zeros_on_line` (PR #18320) and the bogus `>12,000 → 1,690 (-85.9%)` "heartbeat" claim from `docs/de-hype-audit.md`, `docs/upstream-pr-proposal.md`, and upstream PRs #18318 & #18320.
- Updated upstream PRs #18318 and #18320 with direct Lean `v4.37.0-rc1` (`-D Elab.async=false`, `trace.profiler.useHeartbeats=true`) measurements:
  - **#18318 (`Colength.lean` / `New.ColengthDvd.of_dvd`):** `Expr.size` `2,513 → 1,939` (**−22.8%**), per-declaration heartbeats `186,893 → 201,130` raw (`187 → 201`, **+7.6%** — mixed trade-off, not a Pareto win).
  - **#18320 (`Main.lean` / `New.zeros_on_line`):** `Expr.size` `3,333 → 3,333` (**0.0%**), per-declaration heartbeats `112,723 → 113,342` raw (`113 → 113`, **+0.5%** — readability/style cleanup only).

---

## 2. Identification of the Miss

We published and nearly shipped upstream PR metrics that did **not** match reality on the actual `riemann-hypothesis` repository:
1. A standalone Mathlib mirror reported `−58.7%` `Expr.size` on `New.zeros_on_line`, whereas the real file had **`0.0%`** `Expr.size` change (`3,333 → 3,333`).
2. `ProofCheckResult.Heartbeats` reported **Docker container wall-clock milliseconds** (`int(elapsed.Milliseconds())`), turning cold-container vs. warm-container page-cache variance (`12,420 ms → 1,683 ms`) into a false `−85.9%` heartbeat reduction claim.
3. Even after switching to `IO.getNumHeartbeats`, Lean 4.37's default `Elab.async=true` executed theorem proof bodies on worker threads, leaving the main-thread file heartbeat counter blind to the target theorem's proof body.
4. `eval_runner.go` lacked a Pareto gate, allowing `Expr.size` reductions that regressed Lean elaboration heartbeats (`+7.6%` on `ColengthDvd.of_dvd`).

---

## 3. Five Whys Root Cause Analysis

### Chain A: Incomplete Environment
1. **Why** did our `New.zeros_on_line` reduction claim (`−58.7%`) turn out to be `0.0%` on the real upstream file?
   - Because we measured a hand-written standalone Mathlib mirror (`MeasureTest.lean`) with stub predicates instead of compiling `src/New/Main.lean`.
2. **Why** did we build a standalone mirror instead of compiling `src/New/Main.lean` locally?
   - Because our local Docker oracle (`v4.37.0-rc1-mathlib`) failed with `unknown module prefix 'TauCeti'` on every real `src/New/*` file.
3. **Why** did the Docker oracle lack `TauCeti` and `riemann-hypothesis` `.olean`s?
   - Because `Dockerfile.lean4` was originally scoped to official Mathlib4 cache only, and attempting to bake all 14 GB of Mathlib + `TauCeti` + `riemann-hypothesis` `.olean`s into a single image layer exceeded Podman VM disk space during overlay commit / buildx tarball export (2× disk copy).
4. **Why** did we proceed to draft upstream PRs and metrics before resolving the full-corpus local environment?
   - Because we treated standalone mirrors as an acceptable proxy for upstream compilation instead of enforcing a hard gate: *"no local full-corpus verification = no upstream metric claim."*
5. **Why** was there no hard gate separating proxy/mirror runs from upstream verification?
   - Because our experiment spec conflated **internal agent-loop benchmarks** (`core.json`, `mathlib.json`, `rh.json`) with **upstream refactoring verification**, without requiring the oracle to mount the exact target repository's `.olean` graph (`rh-olean-cache`).

**Systemic Fix (Chain A):** Mount the full 14 GB `.olean` corpus as a read-only named volume (`--olean-volume rh-olean-cache:/workspace/rh:ro`, zero layer-commit overhead) and splice candidate proofs in-place via `internal/leandag/enrich.go`. Never cite mirror numbers for upstream files.

---

### Chain B: Lack of Strong Definition of Heartbeats
1. **Why** did our docs claim a `−85.9%` (`>12,000 → 1,690`) Lean elaboration heartbeat reduction that was completely false?
   - Because `oracle.go` assigned `Heartbeats: int(elapsed.Milliseconds())`, so a cold Docker container run (`~12s`) followed by a warm page-cache run (`~1.7s`) looked like an 86% heartbeat drop.
2. **Why** was `Heartbeats` implemented as `int(elapsed.Milliseconds())` in `oracle.go`?
   - Because during rapid Phase 1 prototyping, `Heartbeats` was stubbed with an `"elapsed heartbeats proxy"` comment while only `Expr.size` and `axioms` were wired into `probe.go`.
3. **Why** did that stub survive through Scale 1–4 without anyone catching it?
   - Because `ProofCheckResult` used the domain name `Heartbeats` (indistinguishable in JSON output from real Lean heartbeats), no unit test asserted that `Heartbeats` came from Lean's profiler rather than wall-clock time, and `eval_runner.go` never gated on `Heartbeats`.
4. **Why** did our first fix (`IO.getNumHeartbeats` at end of file) *still* misreport `Colength.lean` (`9,352 → 9,353`) and `Main.lean` (`12,786 → 12,786`)?
   - Because we had not defined heartbeats at the **exact Lean 4.37 operational semantics level**: Lean 4.37 elaborates theorem bodies asynchronously (`Elab.async=true`) on worker threads, and `IO.getNumHeartbeats` at EOF sums the entire file on the main thread rather than the target declaration's synchronous elaboration.
5. **Why** did we lack a strong operational definition of heartbeats in the first place?
   - Because our V1 experiment spec wrote *"heartbeats"* as an informal prose requirement without specifying the exact Lean 4 mechanism (`-D Elab.async=false`, `set_option trace.profiler.useHeartbeats true`, per-declaration `[Elab.command]` trace node, and `raw / 1000` vs raw units) or separating `WallClockMs` as its own typed field.

**Systemic Fix (Chain B):**
- Split `ProofCheckResult` and `ComplexityResult` into distinct typed fields: `Heartbeats int` (`raw / 1000`), `RawHeartbeats int` (strictly Lean's deterministic per-declaration heartbeat count — never conflated with wall-clock ms), and `WallClockMs int` (container wall-clock runtime tracked separately).
- Scope `set_option Elab.async false in` **locally** on the target declaration (inside `InjectDeclarationProfiler`) alongside `set_option trace.profiler true in` / `set_option trace.profiler.useHeartbeats true in` / `set_option trace.profiler.threshold 0 in`.
  - **Why `Elab.async false` is required:** Lean 4.37 dispatches theorem proof bodies to async worker threads by default, causing `[Elab.command]` to report only the theorem header (~90k raw heartbeats) and completely miss proof-body work.
  - **Why local instead of global `-D Elab.async=false`:** Setting `-D Elab.async=false` globally forces every unrelated declaration in a 500–800 line `OneLift` file to elaborate single-threaded, causing multi-minute timeouts (`TwistedValueHeights.lean` > 360s). Scoping it locally to the target declaration keeps the rest of the file parallel while capturing exact synchronous proof-body heartbeats for the target.

---

## 4. V2 Metrics & Strict Pareto Decision Contract

1. **Zero Wall-Clock Conflation:** `Heartbeats` MUST come exclusively from Lean 4's deterministic heartbeat counter (`-D Elab.async=false`). `WallClockMs` is recorded separately for operational latency tracking only.
2. **Per-Declaration Attribution:** When the target declaration is located in the candidate source, `Heartbeats` MUST measure that declaration's `[Elab.command]` elaboration + kernel check, not unrelated declarations in the file.
3. **Strict Pareto Acceptance Gate (`IsParetoImprovement`):**
   A candidate proof is accepted as an improvement **iff**:
   - `Verified == true` (`HasSorry == false`, `StandardAxiomsOnly == true`, exact type signature match),
   - `ExprSize_after <= ExprSize_before`,
   - `Heartbeats_after <= Heartbeats_before` (when baseline heartbeats > 0), AND
   - At least one of `ExprSize` or `Heartbeats` strictly improves (and for upstream PR submission, improves by `>= 10%`).
4. **Heavy Real-Target Filter:** Upstream `riemann-hypothesis` benchmarks MUST target real declarations with `proof_lines >= 25` and baseline per-declaration heartbeats `>= 5,000` (e.g., `src/New/OneLift/` and heavy hubs) — never 1-line lemmas (`< 200` heartbeats).

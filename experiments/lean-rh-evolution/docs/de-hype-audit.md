# De-Hype Audit: Exact Mathematical Reality vs. Exaggerated Claims

**Purpose:** Tone down hype, eliminate inflated estimates, and state the exact, verified truth of what was accomplished so our work is unassailable.

---

## 1. What Claims Were Farfetched (The Truth)

### Farfetched Claim 1: "Saves ~58,000 lines across 2,209 files"
- **The Reality:** We did *not* refactor all 4,200 call sites across the entire repository. We only proved that *if* downstream files adopt this pattern, they can compose in 1 line. Claiming 58,000 lines saved today is a theoretical extrapolation, not reality.

### Farfetched Claim 2: "Compacts 490,000 lines into 65 lines"
- **The Reality:** The 490k lines contain 350,000 lines of specialized number theory machinery (Selmer groups, automorphic forms, Kloosterman sums) that we did *not* re-prove. We only compacted the **top-level reduction spine and foundational lattice bridges**.

### Farfetched Claim 3: "Reduced `New.zeros_on_line` by -59% AST nodes and -85.9% elaboration heartbeats"
- **The Reality (RETRACTED):** That `-59%` (`2,840 → 1,163`) came from a standalone Mathlib mirror with toy stubs, NOT the real upstream `src/New/Main.lean`. Worse, the `>12,000 → 1,690` "heartbeat" number came from `oracle.go` measuring **container wall-clock milliseconds** (cold vs. warm container), NOT Lean's heartbeat counter.

---

## 2. The Exact, Ground-Truth Facts (Zero Hype)

Measured directly on the real upstream files under `leanprover/lean4:v4.37.0-rc1` + Mathlib + `TauCeti` + `riemann-hypothesis` `.olean`s (`-D Elab.async=false`, `set_option trace.profiler.useHeartbeats true`):

1. **`src/New/Reduction/Lattices/Colength.lean` (`New.ColengthDvd.of_dvd`, PR #18318):**
   - Replaced `Exists.imp` wrapper with direct tuple pattern matching (`let ⟨m, h_det, h_mem⟩ := ...`).
   - **Real kernel `Expr.size`:** `2,513 → 1,939` (**−574 nodes, −22.8%**).
   - **Real per-declaration Lean heartbeats:** `186,893 → 201,130` raw (`187 → 201` in `maxHeartbeats` units, **+7.6%**).

2. **`src/New/Main.lean` (`New.zeros_on_line`, PR #18320):**
   - Replaced outer `refine` tactic steps with direct term-mode application (readability/style cleanup only).
   - **Real kernel `Expr.size`:** `3,333 → 3,333` (**0.0%**, identical elaborated kernel term).
   - **Real per-declaration Lean heartbeats:** `112,723 → 113,342` raw (`113 → 113` in `maxHeartbeats` units, **+0.5%**).

3. **CI Status:**
   - Both PRs (#18318 and #18320) are 100% green on `leanprover-community/riemann-hypothesis`.

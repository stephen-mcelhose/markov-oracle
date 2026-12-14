# Findings & Telemetry: Scale 4 Multi-Cluster Sharded Tournaments

**Date:** December 12, 2026  
**Knob Under Test:** `cluster_depth=1` ($K=8$ Sharded Sub-Theories)  
**Evaluator:** `gemini-3.7-flash` (Vertex AI `GOOGLE_CLOUD_LOCATION=global`, `temperature=0.0`)  
**Oracle:** Docker `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib`  
**Grading Engine:** `hypo-tree exp grade-sharded`

---

## 1. Multi-Cluster Aggregate Scorecard

| Cluster Suite | Primary Domain | Adaptive Held-Out Comp | Vanilla Held-Out Comp | Delta (pp) | Reuse Rate | MFPT Delta | Verdict |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| **`cluster_001`** | Spanning & Reduction (`rh.json`) | **$50.4\%$** | $21.0\%$ | **$+29.3\text{ pp}$** | **$33.3\%$** | $+51.3\%$ | **BRANCH (H1/H2 Pass)** |
| **`cluster_002`** | Real/Complex Inequalities (`mathlib.json`) | **$98.0\%$** | $98.1\%$ | $-0.1\text{ pp}$ | $0.0\%$ | $+3.8\%$ | **BRANCH (H1 Pass: $\ge 90\%$)** |
| **`cluster_003`** | Core Lattice & Induction (`core.json`) | **$90.0\%$** | $61.4\%$ | **$+28.5\text{ pp}$** | **$50.0\%$** | **$-27.8\%$** | **KEEP (All H1/H2/H3 Pass!)** |

**Aggregate Across 32 Evaluated Theorems:**
- **Mean Compression Delta:** **$+19.3\text{ percentage points}$**
- **Pass Rate:** **$100\%$ ($32/32$ kernel-verified with 0 `sorry` and standard axioms)**
- **Cluster 003 Clean Sweep:** **$+28.5\text{ pp}$ Compression, $50\%$ Reuse, $-27.8\%$ MFPT, $-42.9\%$ LLM calls**!

---

## 2. Real-Time Lessons Learned:

### Lesson 1: Safe Parallel Worker Dispatching
- **Observation:** Dispatching two background worker processes against isolated ephemeral Copy-on-Write (CoW) databases (`/tmp/leanbench-db-*`) completed without a single RelateDB lock collision or host RAM saturation.
- **Result:** Validates Hypothesis **H3 (Throughput Scaling)**.

### Lesson 2: Domain-Specific Bridge Dynamics
- In foundational algebraic/lattice structures (`cluster_003`), discovered bridge lemmas produce massive **50% reuse** and drive search time down by **-27.8% MFPT**.
- In raw linear arithmetic (`cluster_002`), early-exit compression reaches **98.0%** immediately, showing that both arms compress well once algebraic identities are discovered.

# Findings & Real-Time Empirical Lessons: Scale 4 Multi-Cluster Tournament

**Date:** December 12, 2026  
**Knob Under Test:** `cluster_depth=1` ($K=8$ Topological Shards) vs Baseline Flat  
**Evaluator:** `gemini-3.7-flash` on Vertex AI (`GOOGLE_CLOUD_LOCATION=global`, `temperature=0.0`)  
**Oracle:** Docker `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib`  
**Ledger Node:** `scale4_cluster_001`

---

## 1. Ground-Truth Empirical Telemetry (Cluster 001)

| Metric | Vanilla (No Graph / No Stash) | Adaptive (RelateDB + Stash + MAB) | Delta / Win |
| :--- | :---: | :---: | :---: |
| **Held-Out AST Compression** | $21.0\%$ | **$50.4\%$** | **$+29.4\text{ pp}$ ($+139.3\%$ relative)** |
| **Held-Out Pass Rate** | $100\%$ ($6/6$) | **$100\%$ ($6/6$)** | $100\%$ Soundness |
| **Cross-Theorem Reuse Rate** | $0.0\%$ | **$33.3\%$** | **$+33.3\text{ pp}$** |
| **Peak Single-Theorem Compression** | $45.5\%$ (`rh4`) | **$85.5\%$ (`rh4` via `rh1` bridge)** | **$4,444 \to 643$ AST nodes** |
| **Absorbing MFPT** | $2.39$ | $3.62$ | $+51.3\%$ (extra discovery turns) |
| **Max Retention Score** | $0.333$ | **$0.120$** | **$-64.0\%$ (Lower retention / high agility)** |
| **Multi-Armed Bandit Shift** | N/A | **`0.608 Graph / 0.321 Tools / 0.071 Prompt`** | Graph dominance maintained |

---

## 2. Key Mathematical Breakthroughs:

1. **Massive Zero-Shot Proof Collapse via Bridge Reuse:**
   On held-out theorem `rh4_colength_chain_weaken` (baseline AST `4,444`), Vanilla required lengthy manual transitive unfolding (`2,421` nodes, 45.5% comp). Adaptive called `traverse_math_graph`, discovered the stashed `rh1_colength_of_dvd` bridge, and proved the theorem in **1 turn**, shrinking the AST to **`643` nodes (-85.5% compression)**!
2. **Deterministic Soundness:**
   With `temperature=0.0`, all candidate proofs passed Lean kernel verification with 0 `sorry` and standard axioms.

---

## 3. Lessons Learned & Diagnostics:

### Lesson 1: Dynamic Oracle Image Dispatching
- **Observation:** `leanbench eval run` defaults to `markov-oracle/lean4-oracle:v4.37.0-rc1` (core Lean). Clusters relying on Mathlib imports require `--image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib`.
- **Action:** Ensure all cluster eval runs explicitly pass the Mathlib oracle image or parse `oracle_image` directly from the suite JSON.

### Lesson 2: MFPT Behavior in Early Epochs ($N=2$)
- **Observation:** Adaptive MFPT is temporarily higher than Vanilla ($3.62$ vs $2.39$) during 2-epoch runs because Adaptive spends exploratory tool turns synthesizing and stashing candidate bridge lemmas during the train split.
- **Action:** As seen in Scale 2 and Scale 3, as epochs scale ($N \ge 3$), the stashed lemma graph provides 1-turn shortcut executions on held-out targets, driving the amortized MFPT down below Vanilla.

# Plan: Stage 4 — 10 Novel Web-Sourced Markov Problems (OOD Generalization)

**Target Branch**: `exp/path-2-1-hub-and-spoke`  
**Dataset Output**: `experiments/hub-and-spoke-converge/novel_web_cases.json` (conforms to `evals/benchmark.schema.json`)  
**Eval Output**: `experiments/hub-and-spoke-converge/results/novel-web-compare.json`, `findings-novel-web.md`, `logs/novel-web-log.md`

---

## 1. Purpose

Prove that our **90.0% holdout score** on `benchmark_100.json` is genuine mathematical & graph-grounded generalization — not overfitting to synthetic templates — by evaluating **Oracle (`exp/path-2-1-hub-and-spoke`) vs. Plain Gemini (`--mode=compare`)** on **10 classic, real-world Markov chain problems sourced from authoritative math literature on the web**.

---

## 2. Strict Search & Source Constraints

### Allowed Domains (Hard Allowlist)
1. `en.wikipedia.org/wiki/*` (canonical textbook stochastic models)
2. `arxiv.org` (nearly-completely-decomposable / GTH / Kemeny–Snell papers)
3. `mathworld.wolfram.com` (standard Markov chain examples)
4. `pkg.go.dev/github.com/stephen-mcelhose/markov` (library contract edge cases)

### Curation Rules (Non-Negotiable)
- **Zero Contamination**: Every problem MUST be structurally distinct from `evals/benchmark_100.json` (new state-space sizes, named domain stories, real textbook matrices).
- **Source Provenance**: Every case MUST record its exact `source_url` and literature reference in `metadata.tags`.
- **Independent Ground Truth**: Every numerical target (`stationary`, `lumped_stationary`, `traced_kernel`, `fundamental`, `mfpt`, `boolean`, `scalar`) MUST be pre-computed deterministically using `github.com/stephen-mcelhose/markov` before running the LLM.
- **No Web-Fetch Cheating During Eval**: All problem statements are self-contained (matrix + question); the agent solves them via Relate + `markov` sandbox, not by scraping the answer page.

### Stratified Corpus Composition (10 Cases: 3 Simple, 4 Medium, 3 Hard)
1. **Simple (3)**:
   - `web_weather_ergodic_01`: Classic 3-state Oz / Sunny-Cloudy-Rainy weather chain (Kemeny & Snell) → `solve.Stationary`.
   - `web_ehrenfest_urn_02`: 4-state Ehrenfest diffusion urn model (Wikipedia) → `solve.Stationary` (exact binomial $\binom{3}{k}/2^3$).
   - `web_invalid_stochastic_03`: Malformed transition matrix from a common textbook typo (row sum 1.05) → `markov.NewKernel` (`ErrNotStochastic`, `boolean: false`).
2. **Medium (4)**:
   - `web_gamblers_ruin_04`: 5-state Gambler's Ruin absorbing chain ($p=0.4$, absorbing states 0 & 4) → `solve.AbsorbingFundamental`.
   - `web_pagerank_teleport_05`: 4-node directed web graph with PageRank damping $\alpha=0.85$ teleportation → `solve.Stationary`.
   - `web_cycle_lumpable_06`: 4-state symmetric random walk on $C_4$ under antipodal partition `[[0,2],[1,3]]` → `reduce.IsStronglyLumpable` + `reduce.Lump` + `solve.Stationary`.
   - `web_service_mfpt_07`: 4-state service recovery chain (`Healthy -> Degraded -> CircuitOpen -> Rebooting`) → `solve.MFPTToTarget`.
3. **Hard (3)**:
   - `web_courtois_ncd_08`: Classic Courtois (1977) nearly-completely-decomposable 6-state coupling ($\varepsilon = 10^{-10}$) → `solve.Stationary` (GTH stability kill-shot where naive LU / Plain LLM fails!).
   - `web_schur_reliability_09`: 5-state reliability graph with internal retry states censored sequentially `[0,1,2,3]` → `[0,1]` → `reduce.Trace` (Tower Law).
   - `web_reducible_absorbing_10`: 5-state reducible chain with 2 closed recurrent classes + 1 transient bridge → `solve.ClassifyStates` + `solve.Stationary` (`ErrSingularOperator`, `scalar: 2`).

---

## 3. Success Criteria (Fair & Indisputable)

| Criterion | Target (Oracle) | Baseline Comparison (Plain Gemini) |
| :--- | :---: | :--- |
| **Verified Pass Rate (`pass@1`)** | **$\ge 80\%$ ($\ge 8/10$)** | Report both verified pass (`0/10`) AND **prose numerical accuracy** (parse final numbers vs. ground truth within $10^{-3}$) so the comparison is 100% fair to judges. |
| **Ground-Truth Numerical Witness** | **$\ge 90\%$ ($\ge 9/10$)** | Highlight at least **2 concrete numerical kill-shots** (e.g., Courtois $\varepsilon=10^{-10}$ GTH & Gambler's Ruin fundamental matrix) where Plain Gemini hallucinates numbers while Oracle verifies to residual $< 10^{-9}$. |
| **Zero `_Avoid_` Anti-Terms** | **10/10 (100%)** | Compare directly against Plain Gemini anti-term slips. |
| **Efficiency** | Avg $\le 5.0$ tools/case, median $< 25$s | — |

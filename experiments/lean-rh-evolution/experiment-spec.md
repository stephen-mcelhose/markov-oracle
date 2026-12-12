# Pre-Registered Experiment Spec — Track B (Issue #48): Lean 4 Proof Simplification via Maturity-Based Adaptive Evolution

**Status:** PRE-REGISTERED (Committed prior to any Vertex AI / LLM calls)  
**Target Model:** `gemini-3.7-flash` (`Backend: genai.BackendVertexAI`, `GOOGLE_CLOUD_LOCATION=global`, 45s per-turn / 120s per-theorem timeouts)  
**Isolated RelateDB:** `experiments/lean-rh-evolution/data/lean_dag.rl`  
**Isolated Lean Kernel Oracle:** `markov-oracle/lean4-oracle:v4.37.0-rc1` (`--network none`, `--read-only`, `--cap-drop ALL`, non-root `lean`, zero host `$HOME`/`.env`/ADC mounts)  
**Pinned Primary Corpus:** `leanprover-community/riemann-hypothesis` (`5854bac5896b4c4d96326b3ad500ef4932b40071`, Lean `v4.37.0-rc1`)

---

## 1. Core Falsifiable Hypothesis

Under a fixed compute and epoch budget $B$ ($T = 5$ evolutionary epochs, max 16 tool-calling turns per theorem, 120s per-theorem wall timeout), **Maturity-Based Adaptive Evolution** (`gemini-3.7-flash` + 6-tool Lean toolbelt + isolated `lean_dag.rl` + `internal/opsbench.StrategyWeights` + Schur trace-chain routing) outperforms **Vanilla `gemini-3.7-flash`** (same model, same Lean kernel check tool, same turn/token budget, no adaptive toolbelt/graph evolution or stashed lemma memory) by **$\ge 20\%$** on at least two of the following three primary metrics on the **Held-Out** split without regressing on the third:

1. **Kernel Proof-Term Compression ($\Delta\text{ExprSize}$):** Relative reduction in kernel `Expr.size` (verified `0 sorry`, `#print axioms ⊆ {propext, Quot.sound, Classical.choice}`).
2. **Cross-Theorem Lemma Reuse:** Fraction of held-out theorems whose kernel-verified `[:USES_IN_PROOF]` set imports at least one `origin = "agent_stashed"` lemma discovered during an earlier theorem/epoch.
3. **MFPT to Kernel-Verified `QED` (`solve.MFPTToTarget`):** Relative reduction in Mean First-Passage Time from session start to `lean_check_proof(verified=true)`.

### Anti-`aesop`-Gaming Gate
- Raw tactic line count reduction **MUST NOT** count as compression if kernel `Expr.size` increases (`ExprSize_after > ExprSize_before`) or if `heartbeats` increases by $> 25\%$.
- Every candidate proof MUST pass `lean_check_proof` with `verified: true`, `has_sorry: false`, and `standard_axioms_only: true`.

---

## 2. Stratified Calibration Matrix (Train vs. Held-Out)

Six theorems total: **3 Mathlib curriculum theorems** (Bottom-Up phase) + **3 bloated RH sub-lemmas** selected from Phase 0's collision-free `hotspots_phase0.json` (Top-Down phase).

| ID | Split | Track / Tier | Target Declaration / Theorem | Source / Baseline |
| :--- | :--- | :--- | :--- | :--- |
| `C1` | **Train** | Mathlib — Easy Algebra | `Finset.sum_mul_distrib` / ring identity simplification | Mathlib4 (`31ce06ea`) |
| `C2` | **Train** | Mathlib — Medium Analysis | `Real.tendsto_inv_atTop_zero` / filter bound compression | Mathlib4 (`31ce06ea`) |
| `C3` | **Held-Out** | Mathlib — Hard Hilbert/Spectral | `InnerProductSpace.norm_add_sq_real` / spectral norm lemma | Mathlib4 (`31ce06ea`) |
| `R1` | **Train** | RH — Bloated `Lib/` Sub-Lemma | `toPoly_weylEval` (`Lib/GLn/SchurModule/WeylKernel.lean:368`) | 19 lines, 13 tactics, in-deg 12 |
| `R2` | **Train** | RH — Bloated `Lib/` Sub-Lemma | `New.isCuspKernel_typeKernel` (`Lib/Adelic/AutomorphicForms/RealConvolution.lean:158`) | 33 lines, 18 tactics, in-deg 8 |
| `R3` | **Held-Out** | RH — Bloated `New/` Sub-Lemma | `New.Filling.hasSum_amplitudeSum_of_cutoff` (`New/Spanning/Unfolding/AmplitudeSums.lean:725`) | 67 lines, 32 tactics, in-deg 5 |

---

## 3. Operational Maturity Gate & Adaptive Weight Schedule

### MVP Qualification Gate (from `internal/selfimprove/backbone.go`)
- $p_{\text{pass}} \ge 0.70$ (kernel-verified, `sorry`-free, standard axioms only),
- $\max_{e \in \text{error spokes}} \text{Retention}(e) < 0.85$ (no Lean elaborator/import trap),
- `TraceMFPT > 3.0` (enforced by `lean_traverse_dag(depth=1)` and `TouchedURNs <= 6`).

### Strategy Weights (`internal/opsbench.StrategyWeights`, $\eta = 0.5$)
- **Pre-MVP:** `0.70 ImproveTools` / `0.15 ImproveGraph` / `0.15 ImprovePrompt` (PhaseSwitch).
- **Post-MVP:** `0.45 ImproveTools` / `0.45 ImproveGraph` / `0.10 ImprovePrompt` (PhaseSwitch).
- **Multiplicative Update:** Updated after each epoch from realized held-out composite reward combining $\Delta p_{\text{pass}}$, kernel `Expr.size` compression, cross-theorem reuse, and $-\Delta\text{MFPT}$.

---

## 4. Matched-Effort Arms & Budget

| Parameter | Arm A (Vanilla `gemini-3.7-flash`) | Arm B (Adaptive Maturity Controller) |
| :--- | :---: | :---: |
| Model & Location | `gemini-3.7-flash` (`global`) | `gemini-3.7-flash` (`global`) |
| Epochs ($T$) | 5 | 5 |
| Max Turns / Theorem | 16 | 16 |
| Per-Turn / Per-Theorem Timeout | 45s / 120s | 45s / 120s |
| Max Vertex AI Calls (Upper Bound) | $5 \times 6 \times 16 = 480$ | $5 \times 6 \times 16 = 480$ |
| Tools Available | `lean_get_theorem`, `lean_check_proof`, `lean_measure_complexity` | Full 6-toolbelt + `lean_dag.rl` evolution + `StrategyWeights` |

---

## 5. Expected Ranges & Explicit Falsification Bar

- **H1 (Kernel Compression):** Arm B achieves $\ge 20\%$ larger median `Expr.size` reduction on Held-Out (`C3`, `R3`) than Arm A (95% bootstrap CI lower bound $> 0\%$). *Falsified if* $\Delta\text{ExprSize}_B - \Delta\text{ExprSize}_A < 5\%$ or kernel `Expr.size` inflates while tactic lines drop.
- **H2 (Cross-Theorem Reuse):** At least 1 of 2 Held-Out theorems (`C3`, `R3`) imports a kernel-verified `origin = "agent_stashed"` lemma created during Train epochs. *Falsified if* zero stashed lemmas are reused on Held-Out across all 5 epochs.
- **H3 (MFPT Reduction):** Arm B reduces Held-Out `FullMFPT` to kernel-verified `QED` by $\ge 20\%$ vs. Arm A with $\max \text{Retention}(\text{error}) < 0.85$. *Falsified if* `FullMFPT` increases or an error spoke traps $\ge 0.85$ retention.

### Verbatim Reporting Commitment
All outcomes—including null, negative, or disconfirmed hypotheses, exact Lean stderr traps, and 95% bootstrap CIs—will be recorded verbatim in `experiments/lean-rh-evolution/findings.md` without post-hoc threshold edits.

# Track B Execution Handoff — Issue #48: Maturity-Based Adaptive Agentic Evolutionary Strategies Learn Math via Lean 4

**Base Branch (Protected):** `exp/adaptive-evolution` (`76dded5`)  
**Issue:** `#48` (`https://github.com/stephen-mcelhose/markov-oracle/issues/48`)  
**Protocol Skill:** `~/.pi/agent/skills/eval-experiment/SKILL.md` *(MUST follow pre-registration & verbatim reporting rules)*  
**Target Model:** `google-vertex/gemini-3.7-flash` (**REQUIRES `GOOGLE_CLOUD_LOCATION=global`** — `us-central1` returns HTTP 404!)

---

## 1. Mission & Falsifiable Hypothesis

- **Core Bet**: Given the right initial toolbelt, high-level strategy, and Lean 4 kernel verifier, `gemini-3.7-flash` + **Maturity-Based Adaptive Evolution** (switching between *Toolbelt Improvement*, *RelateDB Lemma-Graph Optimization*, and *Phase Switching* between bottom-up curriculum and top-down RH proof decomposition) can **simplify and modularize massive Lean 4 proofs through deep structural insight**.
- **Falsifiable Operational Claim**: Under a fixed compute/epoch budget $B$, the adaptive system outperforms vanilla `gemini-3.7-flash` by **$\ge 20\%$** on:
  1. **Kernel proof-term compression** (NOT raw tactic line count — prevents `aesop`/`simp_all` gaming),
  2. **Cross-theorem lemma reuse** (stashed verified lemmas imported to reduce hops on *held-out* theorems), and
  3. **MFPT to kernel-verified `QED`** (`solve.MFPTToTarget`).

---

## 2. Verified Upstream Datasets (Live-Checked via GitHub API)

Do **NOT** try to prove RH from scratch. Use these **kernel-verified** Lean 4 corpora as your dataset:

| Repo | Size | Lean Toolchain | Purpose in Track B |
| :--- | :---: | :---: | :--- |
| **`lsernau/grh-lean`** | **11.8 MB** *(fast clone!)* | `v4.35.0` | **Start here.** Contains `grh/` (~300k LOC readable) AND `grh-compact/` (~76k LOC compact) — gives you an existing compression benchmark (`300k -> 76k`)! |
| **`leanprover-community/riemann-hypothesis`** | 1.29 GB *(use `--depth 1`)* | `leanprover/lean4:v4.37.0-rc1` | **Primary target.** `src/Lib/` (498 background files) + `src/New/` (307 RH proof files), `INDEX.md`, `CONTENTS.md`, `GUIDE.md`, `Challenge.lean`, `comparator/` (verifies exact axioms `{propext, Quot.sound, Classical.choice}`). `original` branch = raw 17M-line Nov 2026 Alpöge proof. |
| **`AlexKontorovich/PrimeNumberTheoremAnd`** | 10.1 MB | `leanprover/lean4:v4.36.0` | Mid-tier analytic number theory curriculum & held-out theorems. |
| **`leanprover-community/mathlib4`** | 530 MB | pinned by above | Bottom-up curriculum tiers: `Algebra -> Linear Algebra -> Real/Complex Analysis -> Hilbert Spaces & Spectral/Operator Theory` *(use Spectral/Operator Theory instead of raw Quantum Physics — Mathlib4 has deep coverage there)*. |

---

## 3. Verified Local Environment & Exact Setup Commands

Checked live on this machine (`/Users/stephen.mcelhose.ext/repos/`):
- **Already installed**: `go` (`/opt/homebrew/bin/go`), `cargo`, `gh`, and RelateDB FFI (`/Users/stephen.mcelhose.ext/repos/relate/target/release/librelate_ffi.dylib`).
- **NOT yet installed**: `elan`, `lean`, `lake`.

### Step 0: Install `elan` & Clone Fast Starting Corpus
```bash
# 1. Install elan (Lean version manager) — note: uses host SSL_CERT_FILE if behind corporate proxy
curl https://elan.lean-lang.org/elan-init.sh -sSf | sh -s -- -y --default-toolchain none
export PATH="$HOME/.elan/bin:$PATH"

# 2. Clone lsernau/grh-lean (11.8 MB) OR shallow clone leanprover-community/riemann-hypothesis
git clone --depth 1 https://github.com/leanprover-community/riemann-hypothesis.git /Users/stephen.mcelhose.ext/repos/riemann-hypothesis
cd /Users/stephen.mcelhose.ext/repos/riemann-hypothesis

# 3. CRITICAL: Fetch prebuilt olean caches BEFORE editing ANY .lean file (saves 2+ hours!)
lake exe cache get
lake build src/Statements.lean
```

### Always Build/Test `markov-oracle` With:
```bash
make check RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release
```

### Vertex AI Auth (`gemini-3.7-flash`)
- Project ID is loaded from the repo root `.env` (`GOOGLE_CLOUD_PROJECT`, gitignored — never hardcode, print, or commit).
- **MUST set `GOOGLE_CLOUD_LOCATION=global`** (probed live: `global -> HTTP 200`, `us-central1 -> HTTP 404`).
- Use `google.golang.org/genai` (`Backend: genai.BackendVertexAI`, already in `go.mod` v1.80.0 — see `cmd/opsbench/main.go` for a working zero-dependency Vertex AI tool-calling loop with per-turn 45s timeouts!).

---

## 4. Architecture to Build (`internal/leanbench/` + `cmd/leanbench/`)

Branch off `exp/adaptive-evolution` into a new worktree (`git worktree add -b track-b/lean-rh-phase0 .worktrees/track-b-lean-rh-phase0 exp/adaptive-evolution`).

### Phase 0 — Streaming Proof-DAG Ingest into Isolated RelateDB (Zero LLM Cost)
Stream `.lean` files from `riemann-hypothesis/src/` (or `grh-lean/grh/`) into `experiments/lean-rh-evolution/data/lean_dag.rl` (never touch `data/markov.rl` or `data/provenance.rl`):
- **Nodes**: `:Module`, `:Theorem`, `:Lemma`, `:Definition` (props: `urn`, `file`, `line_start`, `line_count`, `signature`, `tier`).
- **Edges**: `[:IN_MODULE]`, `[:USES]` (extracted from proof body identifier references + `import` graph), `[:SEE_ALSO]` (learned by `internal/selfimprove`).
- **Profile hotspots**: Rank subgraphs by `(line_count × in_degree)` to find bloated, high-reuse lemmas — **these are your compression targets**.

### Phase 1 — Minimal 6-Tool Lean 4 Toolbelt (Reusing `internal/selfimprove` + `internal/opsbench/bandit.go`)
1. `lean_get_theorem(urn)` — returns exact Lean signature, file slice, and direct `[:USES]` dependencies.
2. `lean_traverse_dag(urn, depth)` — queries `lean_dag.rl` (enforce `depth=1` so graph optimization has real routing headroom, `TraceMFPT >= 3.0`!).
3. `lean_check_proof(file, theorem, candidate_code)` — runs `lake env lean` on an isolated scratch file importing the module, checks **0 errors, 0 `sorry`**, and runs `#print axioms` (must be subset of `{propext, Quot.sound, Classical.choice}`).
4. `lean_measure_complexity(file, theorem)` — extracts **kernel proof-term size** (e.g., via Lean metaprogramming `Expr.size` or `.olean` / heartbeat count) + tactic count *(anti-`aesop`-gaming gate!)*.
5. `lean_search_memory(query)` — searches stashed verified lemmas in `lean_dag.rl`.
6. `lean_stash_lemma(name, code, proves_urn)` — verifies via kernel and persists a newly discovered reusable abstraction into `lean_dag.rl` as a **schema-bearing hub** (MUST store exact Lean type signature + usage example inline — never pointer-only!).

### Phase 2 — Pre-Register Calibration Spec (`experiments/lean-rh-evolution/experiment-spec.md`)
**MUST commit `experiment-spec.md` BEFORE running any LLM trials**:
- **Calibration Set**: 3 Mathlib curriculum theorems (`1 Easy Algebra`, `1 Medium Analysis`, `1 Hard Hilbert/Spectral`) + **3 bloated `src/Lib/` or `src/New/` RH sub-lemmas** (split into Train vs. Held-Out).
- **MVP Gate** (from `internal/selfimprove/backbone.go`):
  - $p_{\text{pass}} \ge 0.70$ (kernel-verified, `sorry`-free),
  - $\max_{e \in \text{error spokes}} \text{Retention}(e) < 0.85$ (no Lean elaborator/import error trap),
  - `TraceMFPT > 3.0`.
- **Adaptive Phase Switch & Weights** (reuse `internal/opsbench.StrategyWeights`):
  - **Pre-MVP**: `0.70 ImproveTools / 0.15 ImproveGraph / 0.15 PhaseSwitch`
  - **Post-MVP**: `0.45 ImproveTools / 0.45 ImproveGraph / 0.10 PhaseSwitch`, updated multiplicatively on held-out `(Δp_pass, proof_term_compression, cross_theorem_reuse, -ΔMFPT)`.

### Phase 3 — Multi-Epoch Execution ($T \ge 5$ Epochs) & Verbatim Findings
- Compare **Adaptive Maturity Controller** vs. **Vanilla `gemini-3.7-flash`** on the exact same token/turn budget.
- Record **all results verbatim** (including null/disconfirmed outcomes, exact `lean` stderr traps, and 95% bootstrap CIs) in `experiments/lean-rh-evolution/findings.md`.

---

## 5. Hard-Won Pitfalls (Do NOT Repeat These Mistakes)

1. **Never build pointer-only lemma hubs** (#31 Phase B): Flash models bypass child nodes and hallucinate signatures. Every stashed lemma node in `lean_dag.rl` MUST carry its exact Lean type signature inline (**schema-bearing contraction**).
2. **Never run `solve.MFPTDelta` on 100+ raw entity URNs per trajectory** (#36): Cap `TouchedURNs` recorded per `lean_traverse_dag` call to `<= 6` durable theorem/lemma URNs or `computeEntitySuggestions` will stall in $O(V^5)$.
3. **Always enforce per-turn HTTP timeouts (`45s`) & per-theorem timeouts (`120s`)** on Vertex AI calls (see `cmd/opsbench/main.go`).
4. **Never let `lake build` recompile Mathlib from scratch**: Always run `lake exe cache get` before modifying any `.lean` file, and run `lean_check_proof` on isolated scratch files importing prebuilt modules.
5. **Never trust raw tactic line count**: `aesop`/`simp_all` can compress 30 lines to 1 while *increasing* kernel proof-term size and teaching zero reusable lemmas. Always gate on **kernel `Expr.size` / heartbeats + cross-theorem reuse**.
6. **Keep `main` untouched**: Open PRs targeting **`exp/adaptive-evolution`**.

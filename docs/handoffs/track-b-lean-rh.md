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

## 2. Verified Upstream Datasets & Security Review (Read-Only API Audit)

Do **NOT** blindly run `lake exe cache get`, `scripts/*.py`, or `lake build` on your host machine.

### Provenance & Supply-Chain Audit
| Repo | Owner / License | Trust Tier | External Exec / Cache Surface |
| :--- | :--- | :---: | :--- |
| **`leanprover-community/riemann-hypothesis`** | Official `leanprover-community` org, Apache-2.0 | High (org) / **Medium (3rd-party cache)** | Pulls `TauCetiProject/TauCeti` (`1fb0789b`), `mathlib-initiative/literature-links` (`330833d6`), and downloads binary `.olean` caches from `rh-cache.taucetiproject.org` / `cache.taucetiproject.org` via `scripts/*.py`. `CACHE.md` explicitly warns the cache does not verify anything. |
| **`lsernau/grh-lean`** | Individual user (Anthropic PBC copyright), Apache-2.0, 11.8 MB | Medium | Contains `grh/` (~300k LOC) & `grh-compact/` (~76k LOC). Lean v4.35.0. |
| **`AlexKontorovich/PrimeNumberTheoremAnd`** | Individual user (active since Jan 2024), Apache-2.0, 10.1 MB | Medium-High | Standard Mathlib4 `lakefile.toml`, Lean v4.36.0. |
| **`leanprover-community/mathlib4`** | Official `leanprover-community` org, Apache-2.0 | High | `lakefile.lean` executes Lean code at config time; `proofwidgets` pulls JS artifacts. |

### Mandatory Security Guardrails (Non-Negotiable)
1. **Phase 0 (Pure Text Ingestion — Zero Code Execution on Host)**:
   - Clone with `--depth 1` and treat `src/**/*.lean` as **untrusted UTF-8 text only**.
   - **NEVER** run `scripts/*.py`, `lakefile.toml`, or `lake exe cache get` on your host Mac.
   - Pin exact git commit SHAs before ingesting into `experiments/lean-rh-evolution/data/lean_dag.rl`.
2. **Phase 1–3 (Sandboxed Lean Kernel Execution)**:
   - **Lean 4 compilation executes arbitrary metaprogramming** (`#eval`, elaborators, `IO.Process`).
   - Run `elan` / `lean` / `lake` **STRICTLY inside an isolated, non-root Docker container** with:
     - **NO** host `$HOME` or `~/.config/gcloud` ADC credentials mounted inside the Lean container,
     - **Network disabled** (`--network none`) during `lean` compilation & proof checking (enable network only during an explicit, audited image-build layer for `mathlib` cache),
     - Read-only mount of the pinned corpus + isolated scratch dir for candidate proofs.
   - Prefer **`lake exe mathlib/cache get`** (official Mathlib cache only) over third-party `taucetiproject.org` `.olean` caches, and verify `#print axioms` (`{propext, Quot.sound, Classical.choice}`).

---

## 3. Verified Local Environment & Exact Setup Commands

Checked live on this machine (`/Users/stephen.mcelhose.ext/repos/`):
- **Already installed**: `go` (`/opt/homebrew/bin/go`), `cargo`, `gh`, and RelateDB FFI (`/Users/stephen.mcelhose.ext/repos/relate/target/release/librelate_ffi.dylib`).
- **NOT yet installed**: `elan`, `lean`, `lake`.

### Step 0: Safe Data Pull (Text-Only on Host) & Sandboxed Lean Container
```bash
# 1. Text-only shallow clone for Phase 0 DAG streaming (DO NOT execute scripts/ or lake on host)
git clone --depth 1 https://github.com/lsernau/grh-lean.git /Users/stephen.mcelhose.ext/repos/grh-lean
# (or shallow clone leanprover-community/riemann-hypothesis for src/Lib + src/New)

# 2. For Phase 1-3 kernel verification, install elan + run lake INSIDE an isolated Docker container
# with NO ~/.config/gcloud mounted and --network none during proof checking.
# Inside container image build layer only:
#   curl https://elan.lean-lang.org/elan-init.sh -sSf | sh -s -- -y --default-toolchain none
#   lake exe mathlib/cache get   # official Mathlib cache only (skip 3rd-party taucetiproject.org S3)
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

### Phase 0 — Domain Verification & Streaming Proof-DAG Ingest (Zero LLM Cost)
> **Preliminary Research Notice:** The ontology in `experiments/lean-rh-evolution/CONTEXT.md` is a **preliminary working draft** from a read-only spike. Before writing RelateDB DDL, the executing agent **MUST** inspect the primary source documents (`grh-lean` / `riemann-hypothesis` `.lean` files, `GUIDE.md`, `CONTENTS.md`, Lean 4 `ConstantInfo` docs, and `docs/research/*.md`) to verify and refine every node/edge definition.

Stream `.lean` files from `riemann-hypothesis/src/` (or `grh-lean/grh/`) into `experiments/lean-rh-evolution/data/lean_dag.rl` (never touch `data/markov.rl` or `data/provenance.rl`):
- **Nodes (Preliminary — verify against source)**: `:Module`, `:Declaration` (single label with `kernel_kind` + `surface_kind`, `visibility`, `exposed`, `is_prop`, inline `signature`), `:Proof` (deductive kernel proof object distinct from empirical *Evidence*, carrying `proof_term_size`, `heartbeats`), `:Axiom`, `:Attribute`.
- **Edges (Preliminary — verify against source)**: `[:IMPORTS]` (`public`/`private`), `[:DEFINED_IN]`, `[:HAS_PROOF]`, `[:MENTIONS_IN_TYPE]` *(invariant)*, `[:USES_IN_PROOF]` *(mutable provenance DAG)*, `[:DEPENDS_ON_AXIOM]`, `[:HAS_ATTRIBUTE]`, `[:SEE_ALSO]` *(optimizer-learned)*.
- **Profile hotspots**: Rank subgraphs by `(proof_size × in_degree)` to find bloated, high-reuse declarations — **these are your compression targets**.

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

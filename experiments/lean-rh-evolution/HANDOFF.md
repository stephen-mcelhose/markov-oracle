# Handoff (mode=operational-two-plane, score=4)

**Original Goal (Re-Centered):** Execute **Track B (Issue #48)** — *Maturity-Based Adaptive Agentic Evolutionary Strategies learn math via Lean 4* (*"Finding the Closest Math"*): prove that persistent RelateDB proof-DAG memory + isolated Lean 4 kernel lemma stashing jointly minimizes held-out kernel `Expr.size` (Corpus MDL) and reasoning distance (`FullMFPT`, `MaxRetention < 0.85`) with genuine cross-theorem reuse (`UsedConstants`).

---

## Control Plane (Runtime / Infra)
- **Container Runtime:** Podman machine (`podman-machine-default`, Docker API shim live at `/var/run/docker.sock`, 67 GB free, 7.7 GB RAM).
- **Built Isolated Oracle Images (non-root `lean` uid 10001, `--network none --read-only --cap-drop ALL`):**
  - Core: `markov-oracle/lean4-oracle:v4.37.0-rc1`
  - Mathlib4: `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib` (9,133 official Mathlib4 `.olean`s, baked `/workspace/oracle/.lean_path`, ~1s/check, zero third-party S3 caches).
- **Vertex AI:** `gemini-3.7-flash`, `BackendVertexAI`, `GOOGLE_CLOUD_LOCATION=global` (`us-central1` 404s); pass `--env-file /Users/stephen.mcelhose.ext/repos/markov-oracle/.env` (never print, echo, hardcode, or commit `.env` values).
- **Golden Master RelateDB (Read-Only):** `experiments/lean-rh-evolution/data/lean_dag.rl` (73 MB, gitignored; 2,209 `:Module`, 24,618 `:Declaration`, 19,231 `:Proof`; freshly re-ingested clean Golden Master). `leanbench eval run` now automatically clones it into an ephemeral Copy-on-Write (CoW) `/tmp/leanbench-db-run_*` directory per run.
- **Pinned External Corpora (Host Text-Only, Outside Repo):**
  - `/Users/stephen.mcelhose.ext/repos/riemann-hypothesis` (`5854bac5896b`, Lean `v4.37.0-rc1`)
  - `/Users/stephen.mcelhose.ext/repos/grh-lean` (`72fead102f66`, Lean `v4.35.0`)
  - `/Users/stephen.mcelhose.ext/repos/PrimeNumberTheoremAnd` (`471f10c8164d`, Lean `v4.36.0`)
- **Completed Empirical Results (All Raw JSONs Committed in `results/`):**
  - **Scale 1 (`core`, Iter 3 `results/phase3_iter3_run.json` — `KEEP`):** Held-Out `Expr.size` compression **70.0%** vs 52.3% Vanilla (+34.0% rel; `R3`: `2,712 -> 173`, -93.6%), **50.0%** reuse, `FullMFPT` **3.42** vs 4.05 (-15.4%), `MaxRet = 0.43`, **-20%** Held-Out LLM calls (`24` vs `30`).
  - **Scale 2 (`mathlib`, Run 1 `results/scale2_mathlib_run.json` — Executed, Needs Verbatim Grading in `findings.md`):**
    - Held-Out `FullMFPT` **2.15** vs 2.88 Vanilla (**-25.3%**), `MaxRet` **0.043** vs 0.30, **-39.3%** Held-Out LLM calls (`17` vs `28`), **33.3%** Held-Out reuse (5/5 `M5` epochs).
    - **Diagnostic Catch:** Held-Out Mean Compression was **56.9%** vs 62.7% Vanilla (`[35.9%, 77.2%]` vs `[42.2%, 81.0%]`) because on `M4` (4/5 epochs) and `M6` (5/5 epochs) the Adaptive agent stopped at its first strictly-smaller `nlinarith`-derived proof (~67k nodes) instead of pushing down to targeted Mathlib lemmas (~1.5k nodes) or reusing `M2`'s bridge lemma on `M4`.

## Code Plane (Git / Files)
- **Active Worktree:** `/Users/stephen.mcelhose.ext/repos/markov-oracle/.worktrees/track-b-lean-rh-exec` (branch `track-b/lean-rh-exec`, synced with `origin`).
- **Active PR:** https://github.com/stephen-mcelhose/markov-oracle/pull/50 (`track-b/lean-rh-exec` -> `exp/adaptive-evolution`, Refs #48; supersedes closed PR #49). `main` untouched.
- **Follow-On Tooling Issue (Sidebar Complete):** https://github.com/stephen-mcelhose/markov-oracle/issues/51 (operator runbooks for `hypo-tree`, `leanbench`, `leandag-ingest` using `~/.pi/agent/skills/runbook-writer/SKILL.md`).
- **Read First on Resume (Inside `experiments/lean-rh-evolution/`):**
  - `OVERVIEW.md`, `README.md`, `AGENTS.md`, `findings.md`
  - `docs/{hypothesis,architecture,evals,hypothesis-tree,glossary}.md`
  - `experiment-spec-scale2.md` & `results/scale2_mathlib_run.json`
- **Key Go Packages:** `cmd/leanbench/`, `cmd/leandag-ingest/`, `cmd/hypo-tree/`, `internal/leandag/`, `internal/leanbench/`, `internal/hypotree/`.

## Hard Invariants & Verification Gate
- **Fail-Closed Isolation:** NEVER run `elan`, `lake`, `lean`, or upstream `scripts/*.py` on the host Mac. All Lean execution runs inside non-root Docker `--network none --read-only --cap-drop ALL` with zero host credential mounts.
- **Secrets Hygiene:** NEVER print, echo, hardcode, or commit `.env` values or GCP project IDs; grep `git diff --cached` before every commit.
- **Single-Knob Pre-Registration:** Commit `experiment-spec-*.md` BEFORE any Vertex AI calls; preserve all raw `results/*.json`; record verbatim metrics + honest `CONFIRMED`/`DISCONFIRMED` scorecard + Lessons Learned in `findings.md`.
- **Quality Gate (Required Every Checkpoint):**
  ```bash
  cd /Users/stephen.mcelhose.ext/repos/markov-oracle/.worktrees/track-b-lean-rh-exec
  make check RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release
  ```

## Immediate Next Steps (Resume Lean Experiment Track B)
1. **Inspect & Grade Scale 2 Run 1 (`results/scale2_mathlib_run.json`) Verbatim (Zero LLM Cost):**
   - Inspect the exact `stashed_lemmas` and `M4`/`M5`/`M6` `best_code` in `results/scale2_mathlib_run.json` to confirm *why* `M4` stopped at ~67k nodes (early-exit on first `best < baseline` without checking whether `nlinarith` was actually eliminated, or `M2` stashed lemma signature mismatch).
   - Update `experiments/lean-rh-evolution/findings.md` with the verbatim Scale 2 Scorecard graded honestly against `experiment-spec-scale2.md` (H1 compression missed `< 90%`, H2 reuse `33.3%` vs `>= 50%` target, H3 MFPT & retention **CONFIRMED** `-25.3%` MFPT / `-39.3%` LLM calls / `MaxRet 0.043`) + structured **Lessons Learned**.
2. **Run Static-vs-Kernel DAG Reconciliation (Zero LLM Cost):**
   - Run `leanbench oracle reconcile` on at least 1 Mathlib4 module (e.g. `Mathlib.Algebra.Order.Group.Abs`) using `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib` to verify kernel-exact `Environment.constants` reconciliation end-to-end.
3. **GATE (STOP for User GO/NO-GO before Vertex AI Spend):**
   - Propose and pre-register **Scale 2 Iter 2** (`experiment-spec-scale2-iter2.md`) turning **one** causal knob from Step 1 (e.g., minimum compression threshold or banning `linarith`/`nlinarith` in candidate proofs / improving `M2` bridge lemma reuse on `M4`), pass `make check` + `leanbench eval dry-run`, and ask the user for `GO` before running Vertex AI.

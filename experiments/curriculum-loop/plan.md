# Experiment 1: Curriculum Loop + Out-of-Distribution Web Generalization

**Branch / Worktree**: `exp/path-1-curriculum-loop` (`.worktrees/exp/path-1-curriculum-loop`)  
**Status**: Active Experiment Plan  
**Reference**: `.agents/issues/0007-arbor-multi-path-experimentation.md`, `.agents/plans/arbor-experiment-paths.md`

---

## 1. Hypothesis & Goal

Continuing the current 3-step neuro-symbolic protocol (`traverse_math_graph` → `check_invariants` → `run_markov_go`) across **staged curriculum passes** (**Simple → Medium → Hard → multi-tier resample**) with guarded Relate `[:SEE_ALSO]` updates will:
1. Compound empirical trajectory coverage in Relate without altering the core protocol (establishing a clean control baseline).
2. Reach a **satisfactory verified pass rate** on unseen holdout cases.
3. Generalize beyond the synthetic `benchmark_100.json` corpus when tested on **novel, real-world Markov chain questions sourced from the web** (via allowlisted math references).

---

## 2. Research Contract (Bounds)

- **Mutable Surface**:
  - Relate knowledge graph (`data/markov.rl` via `--apply-cypher`)
  - Provenance ledger (`data/provenance.jsonl` / `data/provenance.rl`)
  - Experiment logs & reports under `experiments/curriculum-loop/results/`
  - Novel web-sourced eval set: `experiments/curriculum-loop/novel_web_cases.json`
- **Immutable Surface**:
  - `evals/benchmark_100.json`, `internal/eval/`, `internal/verify/`, `internal/sandbox/policy.go`
  - Core agent protocol (`internal/adkagent/`, `internal/tools/`) — keep fixed so this path remains a clean control arm.
- **Holdout Firewall**: `split=holdout` (20 cases) is NEVER used for tuning; only evaluated at Stage 0 (baseline) and after curriculum convergence.
- **Budgets**:
  - Per-case timeout: `75s` (simple), `90s` (medium), `120s` (hard / novel web).
  - Max 5 Relate `[:SEE_ALSO]` mutations per curriculum pass (`--min-trajectories=10`).

---

## 3. Environment Setup (Inside Worktree)

```sh
cd /Users/stephen.mcelhose.ext/repos/markov-oracle/.worktrees/exp/path-1-curriculum-loop
export RELATE_LIB_ABS="$(cd ../../../../relate/target/debug && pwd)"
export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}"
export CGO_LDFLAGS="-L${RELATE_LIB_ABS}"
mkdir -p experiments/curriculum-loop/results
```

Back up clean graph & rotate provenance before Stage 0:
```sh
cp data/markov.rl data/markov.rl.pre-exp1.bak
rm -f data/provenance.jsonl
```

---

## 4. Execution Stages

### Stage 0: Frozen Holdout Baseline (Before Any Curriculum Mutation)
Measure starting performance across all 20 unseen holdout cases (10 simple, 6 medium, 4 hard):
```sh
./bin/markov-oracle train-and-improve \
  --mode=oracle --optimize-for=all --split=holdout \
  --case-timeout=90s \
  --out=experiments/curriculum-loop/results/stage0-holdout-before.json
```

### Stage 1: Curriculum Pass 1 — Simple Tier (Train, 12 Cases)
```sh
./bin/markov-oracle train-and-improve \
  --mode=oracle --optimize-for=simple --split=train \
  --limit=12 --min-trajectories=10 --apply-cypher \
  --case-timeout=75s \
  --out=experiments/curriculum-loop/results/stage1-simple.json
```

### Stage 2: Curriculum Pass 2 — Medium Tier (Train, 12 Cases)
```sh
./bin/markov-oracle train-and-improve \
  --mode=oracle --optimize-for=medium --split=train \
  --limit=12 --min-trajectories=10 --apply-cypher \
  --case-timeout=90s \
  --out=experiments/curriculum-loop/results/stage2-medium.json
```

### Stage 3: Curriculum Pass 3 — Hard Tier (Train, 10 Cases)
```sh
./bin/markov-oracle train-and-improve \
  --mode=oracle --optimize-for=hard --split=train \
  --limit=10 --min-trajectories=10 --apply-cypher \
  --case-timeout=120s \
  --out=experiments/curriculum-loop/results/stage3-hard.json
```

### Stage 4: Stratified Resample Across All Tiers (Loop Until Satisfactory Score)
Resample across all 3 tiers (`simple` + `medium` + `hard` train) and re-evaluate unseen `holdout`:
```sh
# Resample pass (repeat up to 2 cycles if holdout < target):
./bin/markov-oracle train-and-improve \
  --mode=oracle --optimize-for=all --split=train \
  --limit=15 --min-trajectories=10 --apply-cypher --eval-holdout \
  --case-timeout=90s \
  --out=experiments/curriculum-loop/results/stage4-resample-r1.json
```

Export learned Relate topology after convergence:
```sh
./bin/markov-oracle export-graph > experiments/curriculum-loop/results/learned-topology.mmd
```

**Satisfactory Score Gate (Before Stage 5)**:
- Unseen holdout `pass@1` $\ge 75\%$ overall (Simple $\ge 80\%$, Medium $\ge 75\%$, Hard $\ge 50\%$).
- Zero `_Avoid_` anti-term leaks across all runs.
- `make check` 100% green.
- If a resample cycle regresses holdout `pass@1`, restore `data/markov.rl.pre-exp1.bak`, record the failure insight, and stop looping.

---

## 5. Stage 5: Out-of-Distribution Novel Web Markov Questions

Once the Satisfactory Score Gate is met, test real-world generalization on **10 novel Markov chain problems** sourced from authoritative, allowlisted web references (never seen in `benchmark_100.json`):

### Allowed Web Sources
- `en.wikipedia.org/wiki/Markov_chain`, `Absorbing_Markov_chain`, `PageRank`, `Ehrenfest_model`, `Gambler's_ruin`
- `arxiv.org` (GTH / nearly-completely-decomposable chains, Kemeny–Snell lumpability papers)
- `mathworld.wolfram.com` (Markov chain examples)
- `pkg.go.dev/github.com/stephen-mcelhose/markov`

### Procedure
1. Curate 10 novel problems (3 simple, 4 medium, 3 hard — e.g., Ehrenfest urn stationary distribution, Gambler's ruin absorbing fundamental matrix, Courtois nearly-completely-decomposable 8-state system, weather/PageRank teleportation kernel, lumpable symmetric random walk on a cycle) into `experiments/curriculum-loop/novel_web_cases.json` (conforming to `evals/benchmark.schema.json`, with source URLs in `metadata.tags`).
2. Run side-by-side `--mode=compare` (Oracle vs. Plain Gemini) against `novel_web_cases.json`:
   ```sh
   ./bin/markov-oracle train-and-improve \
     --mode=compare --dataset=experiments/curriculum-loop/novel_web_cases.json \
     --optimize-for=all --split=all --case-timeout=120s \
     --out=experiments/curriculum-loop/results/stage5-novel-web-compare.json
   ```
3. Record exact Oracle vs. Plain Gemini pass rate, witness residuals, anti-term cleanliness, and any newly discovered failure modes for Path 2 (`workflow-evolution`) and Path 3 (`goal-explore`).

---

## 6. Success Metrics & Reporting

Track in `experiments/curriculum-loop/results/summary.md`:
- Stage-by-stage `train` and `holdout` `pass@1`, `witness_match_ok`, `avg_tools`, `baseline_mfpt`, and `applied_shortcuts`.
- Before vs. After holdout delta (`stage0` vs. `stage4`).
- Out-of-distribution `stage5-novel-web-compare.json` Oracle vs. Plain Gemini scorecard.

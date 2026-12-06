# Runbook: Running Benchmarks, Side-by-Side Comparisons & Trace-Guided Graph Optimization (`train-and-improve`)

This runbook guides you through running Markov-Oracle's automated evaluation suite, comparing proof-carrying neuro-symbolic execution against Plain Gemini, measuring Mean First-Passage Time (MFPT), and applying Offline Trace-Guided Graph Refinement to Relate.

---

## 1. Goal & Mental Model

### How Trace-Guided Graph Optimization Works
Markov-Oracle evaluates every benchmark prompt against a strict rubric (**tool order**, **required symbols**, **sandbox `verified: true`**, **ground-truth numerical witness match**, and **zero `_Avoid_` anti-term violations**), records each session into Relate provenance, and uses `markov/solve.MFPTToTarget` to recommend graph improvements.

```mermaid
flowchart LR
    DS["Benchmark Dataset<br/>(evals/benchmark_100.json or<br/>novel_web_cases.json)"] --> RUN["markov-oracle train-and-improve"]
    RUN --> ORACLE["Neuro-Symbolic Oracle<br/>(Relate Graph + Go Sandbox)"]
    RUN --> BASE["Plain Gemini Baseline<br/>(--mode=compare, no tools)"]
    ORACLE --> GRADE["Deterministic Rubric Grader<br/>(order, symbols, verified, witness, anti-terms)"]
    BASE --> GRADE
    GRADE --> REPORT["JSON Scorecard + MFPT Report<br/>(--out=data/report.json)"]
    ORACLE -->|"--provenance-db"| PROV[("data/provenance.rl")]
    PROV -->|"N >= 3 guard"| OPT["Offline Trace-Guided Graph Refinement<br/>(MFPTDelta / --apply-cypher)"]
```

### Datasets Available in This Repo
- **`evals/benchmark_100.json`**: 100 structured problems (50% Simple, 30% Medium, 20% Hard), partitioned into `train` (80 cases) and a frozen unseen `holdout` split (20 cases: 10S / 6M / 4H).
- **`experiments/hub-and-spoke-converge/novel_web_cases.json`**: 10 out-of-distribution textbook/literature problems (Oz Weather, Ehrenfest Urn, Gambler's Ruin, PageRank, Courtois NCD $\varepsilon = 10^{-10}$, etc.).

---

## 2. Preconditions & Setup

Before running benchmarks, verify:

1. **Binaries are built and Relate C-ABI library path is exported**:
   ```bash
   export RELATE_LIB_ABS="$(pwd)/../relate/target/release"
   export CGO_LDFLAGS="-L${RELATE_LIB_ABS}"
   export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}" # macOS (use LD_LIBRARY_PATH on Linux)
   make build
   ```
   *Expected*: `./bin/markov-oracle` builds with zero errors.

2. **Gemini credentials are configured in `.env`**:
   ```bash
   ls -la .env
   ```
   *Expected*: `.env` exists and sets either `GOOGLE_API_KEY` (Google AI Studio) or `GOOGLE_CLOUD_PROJECT` + `GOOGLE_CLOUD_LOCATION` (Vertex AI).

3. **No open Relate write locks**:
   Ensure no interactive `relate -d data/markov.rl` shell is open in another terminal.

---

## 3. Step-by-Step Evaluation & Optimization

### Step 1: Run a Fast Smoke Eval (2 Simple Holdout Cases)

**Purpose**: Verify your credentials, sandbox Go execution, and rubric grader end-to-end in ~20–30 seconds before running a full suite.

**Command**:
```bash
./bin/markov-oracle train-and-improve \
  --optimize-for=simple \
  --split=holdout \
  --limit=2 \
  --mode=oracle
```

**Expected Output**:
```text
[train-and-improve] iteration 1/1 (2 cases, mode=oracle, difficulty=simple, split=holdout)
  [train-iter1 1/2] simple_... pass=true tools=3 dur=...s
  [train-iter1 2/2] simple_... pass=true tools=3 dur=...s

=== Oracle Scorecard ===
Eval Scorecard: 2/2 passed (100.0%)
```

**What this means**:
- `pass=true` confirms all rubric gates passed: tool call order, canonical symbol usage, sandbox `verified=true`, ground-truth numerical witness match, and zero forbidden anti-terms.

---

### Step 2: Run the Courtois NCD Kill-Shot Side-by-Side (Oracle vs. Plain Gemini)

**Purpose**: Reproduce the signature proof-carrying verification demo on the 6-state Courtois nearly-completely-decomposable chain ($\varepsilon = 10^{-10}$) directly from the CLI.

**Command**:
```bash
./bin/markov-oracle \
  "Compute the stationary distribution of the 6-state Courtois nearly-completely-decomposable chain [[0.6,0.3,0.1,0,0,0],[0.2,0.5,0.3,0,0,0],[0.1,0.4,0.5-1e-10,1e-10,0,0],[0,0,2e-10,0.4-2e-10,0.4,0.2],[0,0,0,0.3,0.5,0.2],[0,0,0,0.1,0.3,0.6]] using solve.Stationary and verify with run_markov_go."
```

**Expected Output**:
```text
The stationary distribution of the 6-state Courtois nearly-completely-decomposable chain is:

`[0.1780821917808219, 0.2602739726027397, 0.19178082191780818, 0.09589041095890409, 0.1506849315068493, 0.1232876712328767]`

This result has been verified by checking the `urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point` invariant against a numerical witness, which passed with a maximum residual of `1.3877787807814457e-17` (tolerance `1e-12`).
```

**What this means**:
- The agent discovers `solve.Stationary` via `(:TopicRouter: Stationary & GTH)`, reads the `tol < eps` `(:Fact)` pitfall, runs GTH in the sandbox, and proves the fixed-point residual to $< 10^{-16}$.
- Plain Gemini without tools hallucinates `[0.1910, 0.2455, 0.2048, 0.1024, 0.1463, 0.1097]` (~1.4% error on every state).

---

### Step 3: Run Full Side-by-Side Comparison (`--mode=compare`) on Novel Web Problems

**Purpose**: Evaluate both **Markov-Oracle** and **Plain Gemini** on the 10 out-of-distribution textbook problems and save a structured JSON report.

**Command**:
```bash
./bin/markov-oracle train-and-improve \
  --dataset=experiments/hub-and-spoke-converge/novel_web_cases.json \
  --split=all \
  --optimize-for=all \
  --mode=compare \
  --case-timeout=60s \
  --out=data/novel-web-eval-run.json
```

**Expected Output**:
- **Markov-Oracle**: ~**8/10 (80%)** full pass, **10/10 (100%)** `verified=true`, **9/10 (90%)** exact ground-truth witness, **0%** anti-term leaks.
- **Plain Gemini Baseline**: **0/10 (0.0%)** (`plain-LLM baseline has no verified witness execution`).

**Inspect the Saved Report with `jq`**:
```bash
jq '{
  cases_evaluated,
  oracle: {passed: .oracle_scorecard.passed, total: .oracle_scorecard.total, pass_rate: .oracle_scorecard.pass_rate},
  baseline: {passed: .baseline_scorecard.passed, total: .baseline_scorecard.total, pass_rate: .baseline_scorecard.pass_rate}
}' data/novel-web-eval-run.json
```

---

### Step 4: Run the Frozen 20-Case Unseen Holdout Benchmark

**Purpose**: Reproduce the headline **90.0% (18/20)** holdout pass rate and **100% (4/4)** Hard tier score on `evals/benchmark_100.json`.

**Command**:
```bash
./bin/markov-oracle train-and-improve \
  --dataset=evals/benchmark_100.json \
  --split=holdout \
  --optimize-for=all \
  --mode=oracle \
  --case-timeout=60s \
  --out=data/holdout-eval-run.json
```

**Expected Output**:
- Overall pass rate around **90.0% (18/20)** (Hard tier **4/4**, ground-truth witness accuracy **20/20**, anti-term clean **20/20**).
- Note: Because LLM sampling has minor nondeterminism, individual runs may vary by $\pm 1$ case on prose keyword checks while numerical witness verification remains deterministic.

---

### Step 5: Persist Provenance & Apply Offline Trace-Guided Graph Refinement (`--apply-cypher`)

**Purpose**: Run a training slice and persist live tool-call trajectories to a Relate provenance database. Through Offline Trace-Guided Graph Refinement, we analyze session logs in `data/provenance.rl` via `solve.MFPTToTarget` / `MFPTDelta` to prune bottleneck edges and apply guarded `[:SEE_ALSO]` shortcuts (only when trajectory support $N \ge 3$).

> **Tip:** Point `--db` and `--provenance-db` to temporary copies (e.g. `/tmp/markov_exp.rl`) so you don't mutate the committed baseline `data/markov.rl`.

**Command**:
```bash
cp data/markov.rl /tmp/markov_exp.rl

./bin/markov-oracle -db /tmp/markov_exp.rl train-and-improve \
  --optimize-for=medium \
  --split=train \
  --limit=5 \
  --provenance-db=/tmp/provenance_exp.rl \
  --apply-cypher \
  --out=/tmp/train-report.json
```

**Inspect MFPT & Optimization Suggestions with `jq`**:
```bash
jq '{
  applied_shortcuts,
  baseline_mfpt: .optimization.baseline_mfpt,
  suggestions: .optimization.suggestions
}' /tmp/train-report.json
```

**What this means**:
- The optimizer refuses to mutate the graph if fewer than `min-trajectories` ($N = 3$) supporting runs exist, guarding against premature optimization.
- Hub-spam `prune` filters out generic `-> markov.NewKernel` edges so only genuine cross-operator shortcuts survive.

---

### Step 6: Export Updated Topology as a Readable Mermaid Diagram

**Purpose**: Visualize the resulting Hub-and-Spoke routers, any newly learned `[:SEE_ALSO]` shortcuts, and recorded provenance sessions.

**Command**:
```bash
./bin/markov-oracle -db /tmp/markov_exp.rl export-graph \
  --markdown \
  --max-sessions=5 \
  --provenance-db=/tmp/provenance_exp.rl > /tmp/topology.md
```

Open `/tmp/topology.md` in Markdown Preview (`Cmd + Shift + V`) to inspect the rendered diagram.

---

## 4. Troubleshooting & Common Errors

| Symptom | Cause | Solution |
| :--- | :--- | :--- |
| `dyld: Library not loaded: @rpath/librelate_ffi.dylib` | `DYLD_LIBRARY_PATH` (macOS) or `LD_LIBRARY_PATH` (Linux) is not exported in your shell. | Run `export RELATE_LIB_ABS="$(pwd)/../relate/target/release"` and `export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}"` before invoking `./bin/markov-oracle`. |
| `initialize gemini model: missing GOOGLE_API_KEY or GOOGLE_CLOUD_PROJECT` | `.env` file is missing or credentials are not set. | Run `cp .env.example .env` and add your Gemini API key or Vertex AI project ID + location. |
| `context deadline exceeded` on Hard cases | Complex multi-step proofs occasionally exceed the default 45s per-case timeout under API latency. | Pass `--case-timeout=60s` or `--case-timeout=90s`. |
| `applied_shortcuts: 0` after `--apply-cypher` | Either fewer than `N = 3` trajectories supported a shortcut, or all candidates were pruned as generic `-> markov.NewKernel` hub spam. | Run more training cases (`--limit=10` or full `--split=train`) or inspect `.optimization.suggestions` in the JSON report to see why candidates were filtered. |

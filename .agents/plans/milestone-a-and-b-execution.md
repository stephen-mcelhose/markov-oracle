# Markov-Oracle: Milestone A & B Execution Plan (v2)

Standalone, evidence-driven guide for executing **Phase 0 (Pilot Unblock)**, **Milestone A (Value Proof: Oracle vs. Plain LLM)**, and **Milestone B (Data-Driven Self-Improvement Proof on Holdout)**.

---

## 0. Lessons from Initial Pilot (`data/eval-compare-pilot.json`)

The 10-case medium pilot (`med_gth_01..10`) scored **0/10** on Oracle — not from math errors, but from four fixable harness/prompt bottlenecks:
1. **API & sandbox misconceptions**: LLM attempted `log`/`os` imports, guessed `markov.NewKernel` arity, treated `markov.Distribution` (slice `[]float64`) as an interface, and falsely believed `gonum.org/v1/gonum/mat` was disallowed.
2. **Retry budget exhaustion**: Models burned 3–4 `run_markov_go` attempts on boilerplate before hitting the 4-attempt guardrail right as code became valid.
3. **Timeout underestimation**: Successful multi-tool turns + `go run` take **35–60s**; 30s timeouts cause false aborts.
4. **Provenance contamination**: Failed pilot runs polluted `data/provenance.jsonl`, producing `support_count: 1` graph suggestions while `run:error -> run:verified` (`MFPTDelta = -21.19`) was the true bottleneck.

**Rule**: Do not proceed to Milestone B (`--apply-cypher`) until Milestone A passes its Go/No-Go gate.

---

## 1. Prerequisites & Environment Setup

Run from repository root:
```sh
cd /Users/stephen.mcelhose.ext/repos/markov-oracle
export RELATE_LIB_ABS="$(cd ../relate/target/debug && pwd)"
export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}"
export CGO_LDFLAGS="-L${RELATE_LIB_ABS}"
```

Verify credentials (`.env` or shell):
- `GOOGLE_API_KEY` **or** (`GOOGLE_CLOUD_PROJECT` + `GOOGLE_CLOUD_LOCATION`).

Rebuild binaries and verify tests before any live run:
```sh
make check && make build
```

---

## 2. Phase 0: Pre-Flight Unblock (Before Milestone A)

Verify these four conditions are met before spending live eval quota:
1. **Prompt / tool-doc ergonomics (`internal/adkagent/agent.go`, `internal/adkagent/tools.go`)**:
   - Explicitly list allowed imports (`gonum.org/v1/gonum/mat`, `github.com/stephen-mcelhose/markov/...`, `encoding/json`, `fmt`, `math`, `sort`, `strings`) and explicitly forbid `log`/`os`.
   - Document canonical snippet idioms: `markov.NewKernel(mat.NewDense(...), nil)`, `markov.Distribution` is `[]float64` (not an interface), and `WitnessPayload` expects `[][]float64` for matrices.
2. **Clean baseline artifacts**:
   - Back up `data/markov.rl` before any mutation: `cp data/markov.rl data/markov.rl.bak`.
   - Rotate or clear stale failed traces from `data/provenance.jsonl` before Milestone B training (`mv data/provenance.jsonl data/provenance.pilot.jsonl.bak`).
3. **Single-case sanity check (1 simple + 1 medium)**:
   ```sh
   ./bin/markov-oracle train-and-improve \
     --mode=oracle --optimize-for=simple --split=train \
     --limit=1 --fail-fast --case-timeout=75s \
     --out=data/phase0-smoke-simple.json

   ./bin/markov-oracle train-and-improve \
     --mode=oracle --optimize-for=medium --split=train \
     --limit=1 --fail-fast --case-timeout=90s \
     --out=data/phase0-smoke-medium.json
   ```

**Phase 0 Exit Gate**: Both 1-case smoke runs return `passed: 1/1`, `verified_ok: true`, `witness_match_ok: true`, with $\le 2$ `run_markov_go` calls.

---

## 3. Milestone A: Proving the Value Hypothesis (Oracle vs. Plain LLM)

**Hypothesis**: Grounding with RelateDB + proof-carrying Go execution eliminates numerical hallucinations, enforces canonical terminology (zero `_Avoid_` anti-terms), and verifies invariants — outperforming plain Gemini on both contract compliance and numerical accuracy.

> **Fairness Note (Judge Defense)**: Plain Gemini cannot pass `verified_ok` because it has no sandbox. Report **both** (a) end-to-end verified pass rate and (b) text-level metrics (`anti_terms_ok`, `substrings_ok`, and manual/parsed numerical accuracy on stationary vectors) so the comparison is indisputable.

```mermaid
flowchart TD
    Dataset["evals/benchmark_100.json (train split)"] --> Runner["markov-oracle train-and-improve --mode=compare"]
    Runner --> Oracle["Oracle: traverse -> check_invariants -> run_markov_go -> WitnessPayload"]
    Runner --> Baseline["Baseline: Plain Gemini (no tools, no sandbox)"]
    Oracle & Baseline --> Scorecard["Side-by-Side Scorecard (data/milestone-a-*.json)"]
```

### Execution Steps

#### Step 1: Simple Tier Comparison (5 Cases)
```sh
./bin/markov-oracle train-and-improve \
  --mode=compare \
  --optimize-for=simple \
  --split=train \
  --limit=5 \
  --max-failures=2 \
  --case-timeout=75s \
  --out=data/milestone-a-simple.json
```

#### Step 2: Medium Tier Comparison (GTH & Lumpability, 5 Cases)
```sh
./bin/markov-oracle train-and-improve \
  --mode=compare \
  --optimize-for=medium \
  --split=train \
  --limit=5 \
  --max-failures=2 \
  --case-timeout=90s \
  --out=data/milestone-a-medium.json
```

#### Step 3: Hard Tier Spot Check (Schur Trace / Tower Law, 3 Cases)
```sh
./bin/markov-oracle train-and-improve \
  --mode=compare \
  --optimize-for=hard \
  --split=train \
  --limit=3 \
  --max-failures=2 \
  --case-timeout=120s \
  --out=data/milestone-a-hard.json
```

#### Step 4: Inspect Diagnostic Breakdown
```sh
jq '{
  oracle: {
    passed: .oracle_scorecard.passed,
    total: .oracle_scorecard.total,
    pass_rate: .oracle_scorecard.pass_rate,
    verified_ok: ([.oracle_scorecard.grades[] | select(.verified_ok)] | length),
    witness_ok: ([.oracle_scorecard.grades[] | select(.witness_match_ok)] | length),
    anti_terms_ok: ([.oracle_scorecard.grades[] | select(.anti_terms_ok)] | length),
    avg_tool_calls: (([.oracle_scorecard.grades[] | (.tool_calls | length)] | add) / (.oracle_scorecard.total | if . == 0 then 1 else . end))
  },
  baseline: {
    passed: .baseline_scorecard.passed,
    total: .baseline_scorecard.total,
    pass_rate: .baseline_scorecard.pass_rate,
    anti_terms_ok: ([.baseline_scorecard.grades[] | select(.anti_terms_ok)] | length),
    substrings_ok: ([.baseline_scorecard.grades[] | select(.substrings_ok)] | length)
  }
}' data/milestone-a-medium.json
```

**Milestone A Exit Gate**:
- Simple Oracle pass rate $\ge 80\%$ ($\ge 4/5$).
- Medium Oracle pass rate $\ge 60\%$ ($\ge 3/5$).
- Zero anti-term leaks across Oracle runs.
- If `run:error` still dominates failures, fix prompt/tool ergonomics first before Milestone B.

---

## 4. Milestone B: Data-Driven Self-Improvement (Before vs. After Holdout)

**Hypothesis**: Modeling verified tool trajectories as absorbing Markov chains (`solve.MFPTToTarget` / `solve.MFPTDelta`) identifies high-leverage `[:SEE_ALSO]` Relate shortcuts that **reduce actual tool hops or improve pass rate on the unseen `holdout` split**.

```mermaid
flowchart LR
    Clean["Clean Provenance Ledger"] --> Train["Train Split (N >= 15 cases)"]
    Train --> Analyze["4-Strategy Analyzer (tool / prompt / workflow / graph)"]
    Analyze -->|"N >= 10, low variance, support >= 2"| Mutate["Apply [:SEE_ALSO] to data/markov.rl"]
    Mutate --> Holdout["Unseen Holdout Split: Before vs. After Delta"]
```

### Execution Steps

#### Step 1: Isolate Clean State & Backup Graph
```sh
cp data/markov.rl data/markov.rl.pre-milestone-b.bak
rm -f data/provenance.jsonl
```

#### Step 2: Run Guarded Training + Mutation + Holdout A/B Evaluation
```sh
./bin/markov-oracle train-and-improve \
  --mode=oracle \
  --optimize-for=all \
  --split=train \
  --limit=15 \
  --min-trajectories=10 \
  --apply-cypher \
  --eval-holdout \
  --case-timeout=90s \
  --out=data/milestone-b-training.json
```

#### Step 3: Verify Empirical Holdout Delta & Dominant Strategy
```sh
jq '{
  cases_evaluated,
  applied_shortcuts,
  baseline_mfpt: .optimization.baseline_mfpt,
  premature_opt_protected: .optimization.premature_opt_protected,
  top_suggestions: [.optimization.suggestions[:3][] | {from: .from_entity, to: .to_entity, support: .support_count, delta: .mfpt_delta}],
  holdout_before: (.holdout_before | {passed, total, pass_rate}),
  holdout_after: (.holdout_after | {passed, total, pass_rate}),
  holdout_pass_rate_delta,
  holdout_avg_tools_delta
}' data/milestone-b-training.json
```

#### Step 4: Export Learned Relate Topology as Mermaid
```sh
./bin/markov-oracle export-graph > docs/learned-topology.mmd
```
Confirm `docs/learned-topology.mmd` renders both learned `[:SEE_ALSO]` edges and `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` provenance links.

#### Step 5: Rollback / Preserve Learned Edges
- If holdout regresses (`holdout_pass_rate_delta < 0`), restore backup:
  ```sh
  cp data/markov.rl.pre-milestone-b.bak data/markov.rl
  ```
- **Warning**: Do not run `make ingest` after Milestone B without exporting learned `[:SEE_ALSO]` edges first — `make ingest` overwrites `data/markov.rl`.

**Milestone B Exit Gate**:
- `applied_shortcuts >= 1` with `premature_opt_protected == false`.
- `holdout_pass_rate_delta >= 0` (no regression) and measurable improvement in `holdout_avg_tools_delta < 0` or `holdout_pass_rate_delta > 0`.
- `docs/learned-topology.mmd` non-empty and valid Mermaid.

---

## 5. Operational Flags & Recommended Values

| Flag | Purpose | Default | Recommended Value |
| :--- | :--- | :--- | :--- |
| `--fail-fast` | Abort on first failure | `false` | `true` (Phase 0 smoke only) |
| `--max-failures=N` | Abort batch after `N` failures | `0` | `2` (Milestone A) |
| `--case-timeout` | Per-case deadline | `45s` | `75s` (simple), `90s` (medium/B), `120s` (hard) |
| `--limit=N` | Cap evaluated cases | `0` (all) | `1` (Phase 0), `5` (A), `15` (B) |
| `--min-trajectories=N` | Premature-opt guard | `10` | `10` (Milestone B) |
| `--apply-cypher` | Persist top-K `[:SEE_ALSO]` edges | `false` | `true` (Milestone B only) |
| `--eval-holdout` | Run before/after holdout A/B | `false` | `true` (Milestone B only) |

---

## 6. Final Quality Gate Checklist

```sh
# 1. Formatting, vet, and full test suite:
make check

# 2. Benchmark dataset invariants (50 simple, 30 medium, 20 hard; 80 train, 20 holdout):
go test -v -count=1 -run TestEval_Benchmark100 ./internal/eval/...

# 3. Guardrails & strategy scoring:
go test -v -count=1 ./internal/selfimprove/...
```

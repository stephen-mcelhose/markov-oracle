# Runbook: Managing Experiment Tracks with `hypo-tree`

## Goal
Scaffold an isolated experiment track, pre-register single-knob hypothesis specifications, verify fail-closed baselines, execute dry-runs, audit telemetry for operational anomalies using `exp diagnose`, grade outcomes against pre-registered falsification bars using `exp grade`, compare runs with `exp diff`, and backpropagate findings into `docs/hypothesis-tree.md`.

---

## Preconditions
Complete every check before Step 1.

1. **Go 1.24+ Toolchain:** Verify Go is installed and on your PATH.
   ```bash
   go version
   ```
   **Expected output:** `go version go1.24` (or higher).

2. **Repository Root / Worktree:** Ensure you are in the repository root or an isolated task worktree.
   ```bash
   git rev-parse --show-toplevel
   ```
   **Expected output:** `/Users/stephen.mcelhose.ext/repos/markov-oracle` (or `.worktrees/<branch>`).

3. **Zero CGO Dependencies for `hypo-tree`:** `hypo-tree` is a pure Go binary requiring no CGO libraries or Docker daemons for its core governance commands (`init`, `pre-register`, `diagnose`, `grade`, `diff`, `backpropagate`).

---

## Steps

### Step 1: Scaffold a New Experiment Track (`init`)
**Why:** Sets up standard directory geometry (`docs/`, `suites/`, `results/`, `data/`, `OVERVIEW.md`, `README.md`) in one command.

```bash
go run ./cmd/hypo-tree exp init lean-rh-demo --domain lean4 --dry-run
```

**Expected output:**
```json
{
  "track_dir": "experiments/lean-rh-demo",
  "slug": "lean-rh-demo",
  "domain": "lean4",
  "dry_run": true,
  "planned_files": [
    "experiments/lean-rh-demo/OVERVIEW.md",
    "experiments/lean-rh-demo/README.md",
    "experiments/lean-rh-demo/AGENTS.md",
    "experiments/lean-rh-demo/CONTEXT.md",
    "experiments/lean-rh-demo/SOURCES.md",
    "experiments/lean-rh-demo/findings.md",
    "experiments/lean-rh-demo/docs/hypothesis-tree.md",
    "experiments/lean-rh-demo/docs/glossary.md",
    "experiments/lean-rh-demo/docs/evals.md",
    "experiments/lean-rh-demo/docs/architecture.md",
    "experiments/lean-rh-demo/docs/hypothesis.md"
  ]
}
```

**What this means:** Remove `--dry-run` when creating a real track; keep `--dry-run` to inspect planned files.

---

### Step 2: Pre-Register a Single-Knob Hypothesis (`pre-register`)
**Why:** Enforces scientific rigor by committing the hypothesis, single variable turned ($\Delta \theta$), controlled invariants, and explicit falsification bar *before* any compute or LLM spend.

```bash
go run ./cmd/hypo-tree exp pre-register \
  --exp experiments/lean-rh-evolution \
  --node demo-node \
  --knob "min_early_exit_compression=0.85" \
  --hold "suite=mathlib" \
  --hold "model=gemini-3.7-flash" \
  --hold "discovery_policy=inline_first" \
  --hypothesis "Gating early exit eliminates decision-tactic bloat." \
  --falsification "heldout_mean_compression < 0.90 || max_retention >= 0.85" \
  --dry-run
```

**Expected output:**
```json
{
  "spec_path": "experiments/lean-rh-evolution/experiment-spec-demo-node.md",
  "node_id": "demo-node",
  "dry_run": true,
  "content": "# Pre-Registered Experiment Spec — Node demo-node\n\n**Status:** Pre-Registered (Locked prior to paid LLM or compute execution)..."
}
```

**What this means:** Remove `--dry-run` to write `experiment-spec-<node>.md`. Commit this file to Git before running the benchmark.

---

### Step 3: Run Zero-Spend Pre-Flight Dry Run (`dry-run`)
**Why:** Validates that track paths, spec files, suites, and database files exist prior to executing live trials.

```bash
go run ./cmd/hypo-tree exp dry-run \
  --exp experiments/lean-rh-evolution \
  --spec experiments/lean-rh-evolution/experiment-spec-scale2-iter2.md \
  --suite experiments/lean-rh-evolution/suites/mathlib.json
```

**Expected output:**
```json
{
  "status": "dry_run_ready",
  "exp_dir": "experiments/lean-rh-evolution",
  "spec_exists": true,
  "suite_valid": true,
  "db_exists": false,
  "llm_calls_made": 0
}
```

**What this means:** `llm_calls_made: 0` confirms no tokens were spent. Proceed to execution once all prerequisites are `true`.

---

### Step 4: Diagnose Completed Telemetry for Operational Anomalies (`diagnose`)
**Why:** Scans 60+ raw trial JSON objects in milliseconds to detect early-exit satisfaction traps (e.g. `linarith` local optima), search exhaustion, or unused stashed lemmas without writing ad-hoc scripts.

```bash
go run ./cmd/hypo-tree exp diagnose experiments/lean-rh-evolution/results/scale2_iter2_run.json
```

**Expected output:**
```json
{
  "total_trials": 60,
  "stashed_count": 4,
  "findings": [
    {
      "kind": "unused_stash",
      "severity": "INFO",
      "description": "Stashed lemma \"add_nonneg_four\" was never reused across any held-out trial.",
      "remediation": "Verify signature compatibility or check if held-out theorems target a disjoint sub-theory."
    }
  ],
  "pass_rate": 1,
  "summary": "60 trials audited across 5 epochs; 3 findings detected (0 early-exit traps, 3 unused stashes)."
}
```

**What this means:** If `early_exit_plateau` findings appear (e.g. in uncalibrated runs), apply `--min-early-exit-compression 0.85` in `leanbench`. If `search_exhaustion` appears, check theorem hints and signature types.

---

### Step 5: Grade Telemetry Against Falsification Bars (`grade`)
**Why:** Computes exact bootstrap CIs, relative percentage deltas, evaluates H1/H2/H3 falsification rules, and generates a formatted Markdown scorecard ready for `findings.md`.

```bash
go run ./cmd/hypo-tree exp grade experiments/lean-rh-evolution/results/scale2_iter2_run.json --node scale2-iter2
```

**Expected output:**
```json
{
  "node_id": "scale2-iter2",
  "overall_verdict": "BRANCH",
  "falsified": false,
  "checks": [
    {
      "id": "H1",
      "description": "Held-Out Expr.size Compression",
      "threshold": ">= 90.0% OR > Vanilla",
      "observed": "Adaptive 98.2% vs Vanilla 97.8% (+0.4 pp)",
      "passed": true,
      "verdict": "KEEP"
    },
    {
      "id": "H2",
      "description": "Held-Out Bridge Lemma Reuse",
      "threshold": ">= 50.0% (falsify < 33.0%)",
      "observed": "Adaptive 20.0% vs Vanilla 0.0%",
      "passed": false,
      "verdict": "BRANCH"
    },
    {
      "id": "H3",
      "description": "Reasoning Distance & Retention",
      "threshold": "Adaptive FullMFPT < Vanilla AND MaxRet < 0.85",
      "observed": "Adaptive MFPT 4.67 vs Vanilla 4.27 (+9.5%), MaxRet 0.500",
      "passed": false,
      "verdict": "BRANCH"
    }
  ],
  "markdown_scorecard": "### Grade Scorecard — Node scale2-iter2 (Verdict: BRANCH)\n\n| Hypothesis | Target Bar | Observed Result (Held-Out) | Verdict |\n| :--- | :--- | :--- | :---: |\n| **H1 (Held-Out Expr.size Compression)** | >= 90.0% OR > Vanilla | Adaptive 98.2% vs Vanilla 97.8% (+0.4 pp) | **CONFIRMED** |\n| **H2 (Held-Out Bridge Lemma Reuse)** | >= 50.0% (falsify < 33.0%) | Adaptive 20.0% vs Vanilla 0.0% | PARTIALLY CONFIRMED |\n| **H3 (Reasoning Distance & Retention)** | Adaptive FullMFPT < Vanilla AND MaxRet < 0.85 | Adaptive MFPT 4.67 vs Vanilla 4.27 (+9.5%), MaxRet 0.500 | PARTIALLY CONFIRMED |\n"
}
```

**What this means:** Copy the rendered `markdown_scorecard` directly into `experiments/<slug>/findings.md`.

---

### Step 6: Compare Two Iterations Side-by-Side (`diff`)
**Why:** Computes exact deltas across PassRate, Compression, Reuse, MFPT, MaxRetention, and stashed lemma diffs between an ancestor and child run.

```bash
go run ./cmd/hypo-tree exp diff \
  experiments/lean-rh-evolution/results/scale2_mathlib_run.json \
  experiments/lean-rh-evolution/results/scale2_iter2_run.json
```

**Expected output:**
```json
{
  "run_a_path": "experiments/lean-rh-evolution/results/scale2_mathlib_run.json",
  "run_b_path": "experiments/lean-rh-evolution/results/scale2_iter2_run.json",
  "arm": "adaptive",
  "split": "heldout",
  "pass_rate_delta": 0,
  "compression_delta_pp": 41.26973049009177,
  "reuse_delta_pp": -13.333333333333332,
  "mfpt_delta": 2.5185310032785106,
  "max_retention_delta": 0.4565217391304349,
  "llm_calls_delta": 38,
  "stashed_added": [
    "scaled_sum_comm_le"
  ],
  "stashed_removed": [
    "real_scaled_sum_le"
  ]
}
```

**What this means:** `compression_delta_pp: +41.3 pp` confirms that Scale 2 Iter 2 eliminated the decision-tactic bloat plateau.

---

### Step 7: Backpropagate Outcome into the Hypothesis Tree (`backpropagate`)
**Why:** Appends a traceable, permanent ledger row to `<exp>/docs/hypothesis-tree.md`.

```bash
go run ./cmd/hypo-tree exp backpropagate \
  --exp experiments/lean-rh-evolution \
  --node scale2-iter2 \
  --spec experiment-spec-scale2-iter2.md \
  --knob "min_early_exit_compression=0.85" \
  --result experiments/lean-rh-evolution/results/scale2_iter2_run.json \
  --verdict KEEP \
  --lesson "98.2% compression defeating decision-tactic bloat" \
  --dry-run
```

**Expected output:**
```json
{
  "tree_path": "experiments/lean-rh-evolution/docs/hypothesis-tree.md",
  "ledger_row": "| **scale2-iter2** | `304355d` | `experiment-spec-scale2-iter2.md` | `min_early_exit_compression=0.85` | Gating early exit eliminates decision-tactic bloat on M4/M6 | Pass: **100.0%**<br>Comp: **98.2%**<br>Reuse: **20.0%**<br>MFPT: **4.67**<br>MaxRet: **0.500** | `KEEP` |",
  "verdict": "KEEP",
  "dry_run": true,
  "updated": false
}
```

**What this means:** Remove `--dry-run` to append the row to `docs/hypothesis-tree.md`.

---

### Step 8: Export Interactive D3 Force-Directed Graph or Vector Diagram (`export-graph`)
**Why:** Renders the mathematical overlay topology showing how discovered bridge lemmas attach to target theorems.

```bash
# 1. Interactive D3.js Force-Directed HTML (standalone in browser):
go run ./cmd/hypo-tree exp export-graph \
  experiments/lean-rh-evolution/results/scale3_rh_run.json \
  --format html \
  --out /tmp/scale3_overlay.html && open /tmp/scale3_overlay.html

# 2. Markdown Mermaid Flowchart (for PR descriptions & docs):
go run ./cmd/hypo-tree exp export-graph \
  experiments/lean-rh-evolution/results/scale3_rh_run.json \
  --format mermaid

# 3. Graphviz DOT Digraph (for vector SVG rendering):
go run ./cmd/hypo-tree exp export-graph \
  experiments/lean-rh-evolution/results/scale3_rh_run.json \
  --format dot

# 4. Standard D3 Force JSON {nodes, links} (for custom web UIs):
go run ./cmd/hypo-tree exp export-graph \
  experiments/lean-rh-evolution/results/scale3_rh_run.json \
  --format d3-json
```

**Expected output:**
```json
{
  "bytes_total": 12749,
  "format": "html",
  "out_path": "/tmp/scale3_overlay.html",
  "status": "exported"
}
```

**What this means:** Open `/tmp/scale3_overlay.html` in your browser to interactively drag nodes, zoom, pan, and hover over Lean signatures and reuse statistics.

---

## Troubleshooting

| Symptom / Error Signal | Cause | Recovery Command |
| :--- | :--- | :--- |
| `hypo-tree exp: missing required flag: --exp` | Target experiment track directory not specified. | Pass `--exp experiments/<slug>` (e.g. `--exp experiments/lean-rh-evolution`). |
| `hypotree/grade: missing held-out summary` | Run JSON does not contain `heldout` or `held_out` split summaries. | Check that `leanbench eval run` completed all epochs and emitted a valid `summaries` array. |
| `hypotree/diagnose: unmarshal telemetry: unexpected end of JSON` | The run artifact was truncated due to a premature process termination or timeout. | Re-run benchmark with sufficient timeout (e.g. `--timeout 1200` in bash) or `--epochs 3`. |
| `ledger row already exists for node` | Attempted to backpropagate the same node ID twice. | Use a distinct node ID (e.g. `scale2-iter2`) or edit `docs/hypothesis-tree.md` directly. |

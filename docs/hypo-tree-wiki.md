# `hypo-tree` Wiki & Domain Glossary

**Root Command:** `hypo-tree` (`cmd/hypo-tree/`)  
**Core Domain Package:** `internal/hypotree/` (zero infrastructure imports)  
**Primary Subcommand:** `hypo-tree exp` (alias: `hypo-tree experiment`)

`hypo-tree` is a domain-agnostic Cobra CLI for running disciplined, single-knob autonomous research experiments across a persistent **Guided Hypothesis Tree**. It cleanly separates **MVP governance primitives** (built-in, zero external dependencies) from **pluggable domain extension points** (Lean 4 Docker kernel oracle, Go test runners, ML evaluators, and Golden Master merge adapters).

---

## 1. MVP Features vs. Extension Points Matrix

| Subcommand / Interface | Status | MVP Implementation (Ships Today) | Extension Point (Pluggable Adapter) |
| :--- | :---: | :--- | :--- |
| `hypo-tree exp init <slug>` | **MVP** | Scaffolds `experiments/<slug>/` (`OVERVIEW.md`, `README.md`, `AGENTS.md`, `findings.md`, `docs/*`, `suites/`, `results/`); supports `--dry-run` and overwrite protection. | Custom domain template packs (e.g., Isabelle, Rust, Python ML). |
| `hypo-tree exp pre-register` | **MVP** | Renders & locks `experiment-spec-<node>.md` with `--knob`, `--hold`, `--hypothesis`, and `--falsification`; supports `--dry-run`. | Automated Git commit/tag hook & CI spec-presence check. |
| `hypo-tree exp check-baselines` | **MVP + Ext** | `StaticSuiteChecker`: validates JSON schema, unique IDs, non-empty `baseline_code`, and balanced `train`/`heldout` splits. | `hypotree.BaselineChecker`: plug in `Lean4DockerOracle`, `go test -race`, or ML incident evaluator. |
| `hypo-tree exp dry-run` | **MVP** | Pre-flight check of track dir, spec, suite manifest, and Golden Master DB (`llm_calls_made: 0`). | Provider auth/quota probe (Vertex AI, Docker daemon preflight). |
| `hypo-tree exp run` | **MVP + Ext** | Validates pre-flight, clones Golden Master into ephemeral CoW DB (`CloneCoWDB`), emits `--dry-run` execution plan. | `hypotree.ExperimentRunner`: plug in `LeanBenchRunner` (`cmd/leanbench`), `OpsBenchRunner`, or HTTP executor. |
| `hypo-tree exp backpropagate` | **MVP** | Parses verbatim run JSON, formats held-out metrics (`PassRate`, `Compression`, `Reuse`, `MFPT`, `MaxRetention`, `Calls`), appends row to `docs/hypothesis-tree.md`. | Automated falsification predicate evaluator + parent-tree rollup. |
| `hypo-tree exp diff <a> <b>` | **MVP** | Computes exact metric deltas (`b - a`) and added/removed stashed artifact sets for any arm/split. | Statistical significance test (paired bootstrap p-value). |
| `hypo-tree exp promote <run>` | **MVP + Ext** | Evaluates numerical gate (`pass_rate >= 0.80`, `max_retention < 0.85`, `artifacts > 0`) and writes reviewable promotion manifest JSON. | `hypotree.OverlayPromoter`: merge verified artifacts into Golden Master RelateDB, Lean library files, or automated Git PR. |

---

## 2. Command Reference & Examples

```bash
# 1. Scaffold a new experiment track (preview first with --dry-run)
hypo-tree exp init lean-rh-scale3 \
  --domain lean4 \
  --parent experiments/lean-rh-evolution \
  --oracle docker \
  --oracle-image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --dry-run

# 2. Pre-register a single-knob hypothesis node BEFORE paid compute/LLM spend
hypo-tree exp pre-register \
  --exp experiments/lean-rh-scale3 \
  --node iter1 \
  --knob "sub_theory=bruhat_cell" \
  --hold "discovery_policy=inline_first" \
  --hold "stash_budget=per_train_theorem" \
  --falsification "heldout_pass_rate < 0.80 || max_retention >= 0.85"

# 3. Validate declarative benchmark baselines (fail-closed, zero LLM spend)
hypo-tree exp check-baselines \
  --exp experiments/lean-rh-scale3 \
  --suite experiments/lean-rh-scale3/suites/bruhat.json

# 4. Pre-flight dry-run
hypo-tree exp dry-run \
  --exp experiments/lean-rh-scale3 \
  --spec experiments/lean-rh-scale3/experiment-spec-iter1.md \
  --suite experiments/lean-rh-scale3/suites/bruhat.json

# 5. Diff two real run telemetry JSONs (e.g. Scale 1 Iter 2 vs Iter 3)
hypo-tree exp diff \
  experiments/lean-rh-evolution/results/phase3_iter2_run.json \
  experiments/lean-rh-evolution/results/phase3_iter3_run.json

# 6. Evaluate promotion gate on a winning run
hypo-tree exp promote \
  experiments/lean-rh-evolution/results/phase3_iter3_run.json \
  --dry-run

# 7. Backpropagate realized results and verdict into docs/hypothesis-tree.md
hypo-tree exp backpropagate \
  --exp experiments/lean-rh-evolution \
  --node iter3 \
  --knob "stash_budget=per_train_theorem" \
  --result experiments/lean-rh-evolution/results/phase3_iter3_run.json \
  --verdict KEEP \
  --lesson "Per-theorem budget restored 50% held-out reuse and +34% rel compression" \
  --dry-run
```

---

## 3. Domain-Hierarchical Glossary (Leaves Sorted Lexicographically)

### 3.1 Hypothesis Tree & Experiment Governance

* **Backpropagation (`exp backpropagate`):** `[MVP]` Writing realized telemetry metrics, causal lessons learned, and a merge verdict (`KEEP`, `PRUNE`, `BRANCH`) from a completed run JSON back into the track's `docs/hypothesis-tree.md` ledger.
* **Experiment Track (`<slug>`):** `[MVP]` A persistent, self-contained directory (`experiments/<slug>/`) representing a branch of the research tree that spans multiple numbered hypothesis iterations (e.g. `lean-rh-evolution`, `go-alloc-opt`). A `<slug>` is a track family name, not a single ephemeral hypothesis.
* **Falsification Predicate (`--falsification`):** `[MVP]` An explicit, pre-registered boolean condition evaluated on held-out telemetry (e.g. `pass_rate < 0.80 || max_retention >= 0.85`) that strictly disconfirms a node and triggers `PRUNE`.
* **Guided Hypothesis Tree:** `[MVP]` A persistent tree linking a root research goal to child experiment tracks and numbered hypothesis nodes, recording exact knobs turned, raw evidence JSONs, causal insights, and verdicts.
* **Node (`--node`):** `[MVP]` A single pre-registered iteration inside an experiment track (e.g. `iter1`, `iter3`, `scale2`) that tests one isolated knob change against its ancestor node.
* **Pre-Registration (`exp pre-register`):** `[MVP]` Committing `experiment-spec-<node>.md` *before* executing any paid LLM or compute run, locking the hypothesis, single knob, controlled invariants, and falsification predicate.
* **Single-Knob Cadence (`--knob` / `--hold`):** `[MVP]` The discipline of varying exactly one independent parameter (`Δθ`) per iteration while holding all other variables constant, ensuring causal attribution of metric shifts.
* **Verdict (`KEEP` | `PRUNE` | `BRANCH`):** `[MVP]` The post-run decision for a node: `KEEP` promotes parameters as the new baseline; `PRUNE` discards a falsified or regressive knob; `BRANCH` splits follow-on exploration.

### 3.2 Isolation, Suites & Baselines

* **Baseline Gate (`exp check-baselines`):** `[MVP + Ext]` A fail-closed sanity check confirming every baseline task in a suite is valid before spending tokens or compute to improve it. Never optimize a broken baseline.
* **Copy-on-Write Overlay (`--cow-db` / `CloneCoWDB`):** `[MVP]` An ephemeral per-run clone of the Golden Master database (`hypo-tree-cow-*`) that absorbs all in-run mutations and is cleaned up on exit, guaranteeing zero cross-experiment contamination.
* **Declarative Suite Manifest (`suites/*.json`):** `[MVP]` A domain-agnostic JSON file (`SuiteManifest`) defining stratified `train` and `heldout` benchmark items and their baseline artifacts, decoupling benchmark definitions from compiled Go code.
* **Dry-Run (`--dry-run` / `exp dry-run`):** `[MVP]` A zero-mutation, zero-LLM-spend validation mode supported across state-modifying commands (`init`, `pre-register`, `run`, `backpropagate`, `promote`).
* **Golden Master:** `[MVP]` The immutable, read-only background dataset or graph database cloned via Copy-on-Write at the start of each run.
* **Overlay Promotion (`exp promote`):** `[MVP + Ext]` Gated transfer of verified, winning stashed artifacts from an experiment overlay into a promotion manifest (`[MVP]`) or upstream Golden Master / Git PR (`[Ext]`).

### 3.3 Pluggable Extension Points (`internal/hypotree/ports.go`)

* **`BaselineChecker`:** `[Extension Point]` Port interface for live domain baseline verification (e.g. Lean 4 Docker kernel oracle checking `0 sorry` + `Expr.size`, `go test -race`, or ML incident scorer). Defaults to `StaticSuiteChecker` in MVP.
* **`ExperimentRunner`:** `[Extension Point]` Port interface for executing multi-epoch evaluations against a domain harness (e.g. `cmd/leanbench`, `cmd/opsbench`, or HTTP benchmark runner) inside a CoW overlay.
* **`OverlayPromoter`:** `[Extension Point]` Port interface for applying an approved `PromotionPlan` to an upstream RelateDB Golden Master, Lean library module, or automated GitHub PR.

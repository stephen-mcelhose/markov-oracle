# Feature Spec: `markov-oracle exp` — Autonomous Experiment Generator & Hypothesis-Tree Coordinator

**Issue:** Autonomous Experiment Scaffolding & Hypothesis-Tree Refinement (HTR) CLI  
**Tool Name:** `markov-oracle exp` (integrated Cobra subcommand tree under `cmd/markov-oracle` and standalone skill `.pi/agent/skills/experiment-driven-dev`)  
**Design Pattern:** Arbor Hypothesis-Tree Refinement (HTR, arXiv:2606.11926) + Clean Ports & Adapters + Gated Multi-Arm Bandit.

---

## 1. What Inputs Does the Experiment Generator Need?

To spawn a new, mathematically grounded, reproducible experiment branch without human ambiguity, the generator requires **5 core inputs**:

| Input | Description | Example |
| :--- | :--- | :--- |
| **1. Parent Hypothesis / Goal** | The overarching research thesis or ancestor node in the tree. | `"Discover optimal abstraction basis to shrink Lean 4 RH proof complexity"` |
| **2. Prior Evidence & Lineage** | Path to the active Hypothesis Tree ledger + ancestor run JSONs. | `experiments/lean-rh-evolution/docs/hypothesis-tree.md` + `results/scale2_mathlib_run.json` |
| **3. The Single Knob ($\Delta \theta$)** | The exact isolated parameter being varied from the parent node. | `--knob "sub_theory=adelic_bruhat" --hold "discovery=inline_first,stash_budget=per_train"` |
| **4. Benchmark Suite Manifest** | Declarative JSON/YAML file defining Train & Held-Out theorems + bloated baselines. | `experiments/lean-rh-evolution/suites/scale3_bruhat.json` |
| **5. Oracle & Domain Boundary** | Target execution engine, container image, and RelateDB schema. | `--oracle docker --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib --db data/lean_dag.rl` |

---

## 2. CLI Tool Map: `markov-oracle exp`

```text
markov-oracle exp
├── init <slug>              # Scaffolds isolated experiment directory with full Arbor template
├── pre-register             # Generates & commits pre-registered experiment-spec.md with falsification bars
├── check-baselines          # Fail-closed kernel validation of all baseline proofs before LLM spend
├── dry-run                  # Verifies DB, container oracle, Vertex AI config, and weights without LLM calls
├── run                      # Dispatches multi-epoch evaluation inside an isolated CoW ephemeral DB
├── backpropagate            # Ingests run JSON, computes CIs & MFPT, and updates findings.md + tree ledger
├── diff <run_a> <run_b>     # Compares stashed lemma topology, AST compression, and MFPT between two runs
└── promote <run.json>       # Gated promotion of winning stashed lemmas into the upstream Golden Master
```

---

## 3. Subcommand Specifications

### 3.1 `markov-oracle exp init <slug>`
Scaffolds a complete, self-contained experiment node with boilerplate templates:
```bash
markov-oracle exp init adelic-bruhat-refactor \
  --parent "experiments/lean-rh-evolution" \
  --domain lean4 \
  --oracle-image "markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib"
```
**Artifacts Generated:**
- `experiments/<slug>/OVERVIEW.md` (Executive summary & project scope)
- `experiments/<slug>/README.md` (Runbook & system map)
- `experiments/<slug>/AGENTS.md` (Execution contract & invariants)
- `experiments/<slug>/findings.md` (Longitudinal tables)
- `experiments/<slug>/docs/{architecture,hypothesis,evals,hypothesis-tree,glossary}.md`
- `experiments/<slug>/suites/` (Empty benchmark suite folder)
- `experiments/<slug>/results/` (Telemetry storage)

### 3.2 `markov-oracle exp pre-register`
Interactively or declaratively drafts and commits the single-knob pre-registration spec:
```bash
markov-oracle exp pre-register \
  --exp experiments/adelic-bruhat-refactor \
  --iter 1 \
  --knob "sub_theory=bruhat_cell" \
  --suite experiments/adelic-bruhat-refactor/suites/bruhat.json \
  --falsification "heldout_pass_rate < 0.80 || heldout_reuse < 0.33 || max_retention >= 0.85"
```

### 3.3 `markov-oracle exp check-baselines`
Runs all candidate baselines through the non-root Docker oracle without making any LLM calls:
```bash
markov-oracle exp check-baselines \
  --suite experiments/adelic-bruhat-refactor/suites/bruhat.json \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib
```

### 3.4 `markov-oracle exp run`
Executes the multi-epoch evaluation with automatic Copy-on-Write (CoW) RelateDB cloning:
```bash
markov-oracle exp run \
  --exp experiments/adelic-bruhat-refactor \
  --spec experiments/adelic-bruhat-refactor/experiment-spec-iter1.md \
  --epochs 5 \
  --model gemini-3.7-flash \
  --location global \
  --out experiments/adelic-bruhat-refactor/results/iter1_run.json
```

### 3.5 `markov-oracle exp backpropagate`
Parses the output telemetry JSON, calculates 95% percentile bootstrap CIs, decomposes the Markov transition matrix ($P \to Q, R$), checks the falsification bar, and updates `findings.md` and `docs/hypothesis-tree.md`:
```bash
markov-oracle exp backpropagate \
  --exp experiments/adelic-bruhat-refactor \
  --result experiments/adelic-bruhat-refactor/results/iter1_run.json \
  --verdict KEEP
```

---

## 4. Declarative Benchmark Suite Schema (`suites/*.json`)

To eliminate hardcoded Go benchmark structs, suites are defined in pure declarative JSON:

```json
{
  "suite_name": "adelic_bruhat_scale3",
  "domain": "lean4",
  "oracle_image": "markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib",
  "theorems": [
    {
      "id": "B1",
      "split": "train",
      "track": "bruhat_big_cell",
      "tier": "medium",
      "theorem_name": "New.Filling.coe_weylElem_mul",
      "signature": "theorem coe_weylElem_mul (hσ : σ ∈ floorGroup 𝔰.ϱ) : ...",
      "baseline_code": "import Lib.DiscreteSeries.Bruhat.BigCell\n\ntheorem coe_weylElem_mul ... := by ...",
      "related_dag_urn": "urn:lean:decl:New.Filling.coe_weylElem_mul",
      "hint": "Factor the block-matrix product into a clean reusable helper."
    }
  ]
}
```

---

## 5. Definition of Done (DoD)

1. `markov-oracle exp init` scaffolds all 10 required experiment artifacts with valid relative markdown cross-references.
2. `markov-oracle exp run` executes in isolated CoW DB mode with zero cross-experiment state leakage.
3. `markov-oracle exp backpropagate` generates verbatim findings tables, 95% bootstrap CIs, and updates the Guided Hypothesis Tree ledger.
4. `make check` passes cleanly with 100% unit test coverage for suite loading and CoW cloning.

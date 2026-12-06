# Experiment 2.1 (Hub-and-Spoke Converge) — Structured Run Log Dump

## `holdout-simple.json`
- **Scope**: `mode=oracle` | `optimize_for=simple` | `split=holdout` | `cases=10`
- **Scorecard**: `9/10 (90.0%)`
- **Optimizer**: `trajectories=10` | `baseline_mfpt=4.7218` | `entropy=1.5741` | `dominant=suggest_tool`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `simple_stochasticity_05` | PASS | 5 | True | True | True | True | True | True | 18.9 |  |
| `simple_stochasticity_10` | PASS | 4 | True | True | True | True | True | True | 16.3 |  |
| `simple_stochasticity_15` | PASS | 4 | True | True | True | True | True | True | 12.2 |  |
| `simple_stationary_05` | PASS | 5 | True | True | True | True | True | True | 19.0 |  |
| `simple_stationary_10` | PASS | 4 | True | True | True | True | True | True | 12.9 |  |
| `simple_stationary_15` | PASS | 3 | True | True | True | True | True | True | 10.8 |  |
| `simple_stationary_20` | PASS | 4 | True | True | True | True | True | True | 17.4 |  |
| `simple_contract_05` | PASS | 2 | True | True | True | True | True | True | 3.9 |  |
| `simple_contract_10` | FAIL | 1 | True | False | True | True | True | True | 2.6 |  |
| `simple_contract_15` | PASS | 1 | True | True | True | True | True | True | 3.1 |  |

**Top Ranked Strategies:**
1. `[suggest_tool]` **Provide Matrix Construction & Go Scaffolding Helper Tool** (`score=0.52`, target=`tool:construct_markov_kernel`) — Eliminates compilation and matrix flattening failures observed in 4/10 session(s) (40%)
2. `[suggest_prompt]` **Clarify Sandbox Import Allowlist in Instructions** (`score=0.14`, target=`prompt:allowed_imports`) — Prevents disallowed import retries observed in 1/10 session(s)
3. `[suggest_prompt]` **Include Canonical markov/solve Code Skeleton in System Prompt** (`score=0.12`, target=`prompt:code_skeleton`) — Prevents API signature and syntax errors observed in 1/10 session(s)
4. `[suggest_workflow]` **Workflow Shift: Prioritize run:incomplete Transitions** (`score=0.07`, target=`workflow:run:incomplete`) — solve.MFPTDelta(delta=0.25) = -0.8278 steps
5. `[suggest_workflow]` **Workflow Shift: Prioritize traverse:symbol_detail Transitions** (`score=0.07`, target=`workflow:traverse:symbol_detail`) — solve.MFPTDelta(delta=0.25) = -0.8584 steps

---

## `holdout-medium.json`
- **Scope**: `mode=oracle` | `optimize_for=medium` | `split=holdout` | `cases=6`
- **Scorecard**: `5/6 (83.3%)`
- **Optimizer**: `trajectories=16` | `baseline_mfpt=5.0158` | `entropy=1.5777` | `dominant=suggest_tool`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `med_gth_05` | PASS | 4 | True | True | True | True | True | True | 41.1 |  |
| `med_lumpability_02` | PASS | 9 | True | True | True | True | True | True | 21.4 |  |
| `med_lumpability_07` | PASS | 4 | True | True | True | True | True | True | 13.5 |  |
| `med_mfpt_04` | PASS | 3 | True | True | True | True | True | True | 10.2 |  |
| `med_fundamental_03` | PASS | 4 | True | True | True | True | True | True | 25.5 |  |
| `med_classes_04` | FAIL | 4 | True | True | False | True | True | True | 15.2 |  |

**Top Ranked Strategies:**
1. `[suggest_tool]` **Provide Matrix Construction & Go Scaffolding Helper Tool** (`score=0.65`, target=`tool:construct_markov_kernel`) — Eliminates compilation and matrix flattening failures observed in 8/16 session(s) (50%)
2. `[suggest_prompt]` **Clarify Sandbox Import Allowlist in Instructions** (`score=0.09`, target=`prompt:allowed_imports`) — Prevents disallowed import retries observed in 1/16 session(s)
3. `[suggest_workflow]` **Workflow Shift: Prioritize run:executed Transitions** (`score=0.09`, target=`workflow:run:executed`) — solve.MFPTDelta(delta=0.25) = -1.1690 steps
4. `[suggest_prompt]` **Include Canonical markov/solve Code Skeleton in System Prompt** (`score=0.08`, target=`prompt:code_skeleton`) — Prevents API signature and syntax errors observed in 1/16 session(s)
5. `[suggest_workflow]` **Workflow Shift: Prioritize run:incomplete Transitions** (`score=0.08`, target=`workflow:run:incomplete`) — solve.MFPTDelta(delta=0.25) = -1.0561 steps

---

## `holdout-hard.json`
- **Scope**: `mode=oracle` | `optimize_for=hard` | `split=holdout` | `cases=4`
- **Scorecard**: `4/4 (100.0%)`
- **Optimizer**: `trajectories=20` | `baseline_mfpt=5.0388` | `entropy=1.7222` | `dominant=suggest_tool`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `hard_schur_trace_05` | PASS | 5 | True | True | True | True | True | True | 43.6 |  |
| `hard_kemeny_snell_04` | PASS | 3 | True | True | True | True | True | True | 21.0 |  |
| `hard_reducible_04` | PASS | 8 | True | True | True | True | True | True | 34.5 |  |
| `hard_sensitivity_04` | PASS | 5 | True | True | True | True | True | True | 17.9 |  |

**Top Ranked Strategies:**
1. `[suggest_tool]` **Provide Matrix Construction & Go Scaffolding Helper Tool** (`score=0.72`, target=`tool:construct_markov_kernel`) — Eliminates compilation and matrix flattening failures observed in 11/20 session(s) (55%)
2. `[suggest_graph]` **Relate Graph Shortcut: sym:reduce.IsStronglyLumpable -> sym:solve.Stationary** (`score=0.55`, target=`graph:SEE_ALSO(sym:reduce.IsStronglyLumpable->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 0.3274 steps (3.2%)
3. `[suggest_prompt]` **Clarify Sandbox Import Allowlist in Instructions** (`score=0.14`, target=`prompt:allowed_imports`) — Prevents disallowed import retries observed in 2/20 session(s)
4. `[suggest_prompt]` **Include Canonical markov/solve Code Skeleton in System Prompt** (`score=0.12`, target=`prompt:code_skeleton`) — Prevents API signature and syntax errors observed in 2/20 session(s)
5. `[suggest_tool]` **Provide Batch Symbol Neighborhood Traversal Tool** (`score=0.11`, target=`tool:batch_traverse_symbols`) — Reduces multi-hop query round-trips observed in 2/20 session(s) (10%)

---

# Experiment 2 (Path 2: Workflow Evolution) — Structured Run Log Dump

## `holdout-simple.json`
- **Scope**: `mode=oracle` | `optimize_for=simple` | `split=holdout` | `cases=10`
- **Scorecard**: `7/10 (70.0%)`
- **Optimizer**: `trajectories=10` | `baseline_mfpt=4.2506` | `entropy=1.4497` | `dominant=suggest_graph` | `applied_shortcuts=0`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `simple_stochasticity_05` | FAIL | 5 | True | True | True | True | True | False | 28.7 |  |
| `simple_stochasticity_10` | PASS | 4 | True | True | True | True | True | True | 18.5 |  |
| `simple_stochasticity_15` | PASS | 4 | True | True | True | True | True | True | 17.7 |  |
| `simple_stationary_05` | PASS | 3 | True | True | True | True | True | True | 11.7 |  |
| `simple_stationary_10` | PASS | 3 | True | True | True | True | True | True | 11.1 |  |
| `simple_stationary_15` | PASS | 3 | True | True | True | True | True | True | 16.5 |  |
| `simple_stationary_20` | PASS | 3 | True | True | True | True | True | True | 14.3 |  |
| `simple_contract_05` | FAIL | 1 | True | True | True | True | True | False | 2.7 |  |
| `simple_contract_10` | FAIL | 1 | True | False | True | True | True | True | 2.2 |  |
| `simple_contract_15` | PASS | 1 | True | True | True | True | True | True | 3.5 |  |

**Top Ranked Strategies:**
1. `[suggest_graph]` **Relate Graph Shortcut: sym:solve.AbsorbingFundamental -> sym:solve.Stationary** (`score=0.66`, target=`graph:SEE_ALSO(sym:solve.AbsorbingFundamental->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 0.7264 steps (10.4%)
2. `[suggest_tool]` **Provide Matrix Construction & Go Scaffolding Helper Tool** (`score=0.39`, target=`tool:construct_markov_kernel`) — Eliminates compilation and matrix flattening failures observed in 3/10 session(s) (30%)
3. `[suggest_workflow]` **Workflow Shift: Prioritize run:incomplete Transitions** (`score=0.07`, target=`workflow:run:incomplete`) — solve.MFPTDelta(delta=0.25) = -0.7459 steps
4. `[suggest_workflow]` **Workflow Shift: Prioritize traverse:symbol_detail Transitions** (`score=0.06`, target=`workflow:traverse:symbol_detail`) — solve.MFPTDelta(delta=0.25) = -0.6567 steps
5. `[suggest_workflow]` **Workflow Shift: Prioritize run:incomplete Transitions** (`score=0.05`, target=`workflow:run:incomplete`) — solve.MFPTDelta(delta=0.25) = -0.2695 steps

---

## `holdout-medium.json`
- **Scope**: `mode=oracle` | `optimize_for=medium` | `split=holdout` | `cases=6`
- **Scorecard**: `3/6 (50.0%)`
- **Optimizer**: `trajectories=16` | `baseline_mfpt=5.6870` | `entropy=1.7759` | `dominant=suggest_graph` | `applied_shortcuts=0`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `med_gth_05` | PASS | 3 | True | True | True | True | True | True | 12.0 |  |
| `med_lumpability_02` | PASS | 3 | True | True | True | True | True | True | 14.4 |  |
| `med_lumpability_07` | PASS | 4 | True | True | True | True | True | True | 11.7 |  |
| `med_mfpt_04` | FAIL | 3 | True | True | False | True | True | True | 10.8 |  |
| `med_fundamental_03` | FAIL | 6 | True | True | False | False | True | False | 73.5 | missing witness payload for fundamental check |
| `med_classes_04` | FAIL | 6 | True | True | False | False | True | True | 20.5 | missing witness payload for boolean check |

**Top Ranked Strategies:**
1. `[suggest_graph]` **Relate Graph Shortcut: sym:reduce.IsStronglyLumpable -> sym:solve.Stationary** (`score=0.78`, target=`graph:SEE_ALSO(sym:reduce.IsStronglyLumpable->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 2.5358 steps (18.5%)
2. `[suggest_graph]` **Relate Graph Shortcut: sym:reduce.Trace -> sym:solve.Stationary** (`score=0.76`, target=`graph:SEE_ALSO(sym:reduce.Trace->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 2.5357 steps (17.3%)
3. `[suggest_graph]` **Relate Graph Shortcut: sym:reduce.MustLump -> sym:solve.Stationary** (`score=0.75`, target=`graph:SEE_ALSO(sym:reduce.MustLump->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 2.4487 steps (16.9%)
4. `[suggest_graph]` **Relate Graph Shortcut: sym:solve.MFPTDelta -> sym:solve.Stationary** (`score=0.73`, target=`graph:SEE_ALSO(sym:solve.MFPTDelta->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 2.2493 steps (15.3%)
5. `[suggest_graph]` **Relate Graph Shortcut: sym:solve.MFPTToTarget -> sym:solve.Stationary** (`score=0.73`, target=`graph:SEE_ALSO(sym:solve.MFPTToTarget->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 2.2564 steps (15.4%)

---

## `holdout-hard.json`
- **Scope**: `mode=oracle` | `optimize_for=hard` | `split=holdout` | `cases=4`
- **Scorecard**: `2/4 (50.0%)`
- **Optimizer**: `trajectories=20` | `baseline_mfpt=6.3420` | `entropy=1.8488` | `dominant=suggest_graph` | `applied_shortcuts=0`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `hard_schur_trace_05` | PASS | 4 | True | True | True | True | True | True | 29.1 |  |
| `hard_kemeny_snell_04` | FAIL | 17 | True | True | False | False | True | True | 84.2 | missing witness payload for lumped_stationary check; missing witness payload for partition check |
| `hard_reducible_04` | FAIL | 4 | True | True | False | True | True | True | 16.6 |  |
| `hard_sensitivity_04` | PASS | 4 | True | True | True | True | True | True | 19.3 |  |

**Top Ranked Strategies:**
1. `[suggest_graph]` **Relate Graph Shortcut: sym:solve.MustStationary -> sym:solve.Stationary** (`score=0.69`, target=`graph:SEE_ALSO(sym:solve.MustStationary->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 1.5772 steps (12.6%)
2. `[suggest_graph]` **Relate Graph Shortcut: sym:infer.FromSequence -> sym:solve.Stationary** (`score=0.68`, target=`graph:SEE_ALSO(sym:infer.FromSequence->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 1.5374 steps (12.1%)
3. `[suggest_graph]` **Relate Graph Shortcut: sym:solve.MFPTDelta -> sym:solve.Stationary** (`score=0.68`, target=`graph:SEE_ALSO(sym:solve.MFPTDelta->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 1.5872 steps (12.2%)
4. `[suggest_graph]` **Relate Graph Shortcut: sym:solve.MFPTToTarget -> sym:solve.Stationary** (`score=0.68`, target=`graph:SEE_ALSO(sym:solve.MFPTToTarget->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 1.5432 steps (12.0%)
5. `[suggest_graph]` **Relate Graph Shortcut: sym:infer.MarkovOrderTest -> sym:solve.Stationary** (`score=0.67`, target=`graph:SEE_ALSO(sym:infer.MarkovOrderTest->sym:solve.Stationary)`) — solve.MFPTDelta reduces entity reasoning hops by 1.4228 steps (11.5%)

---

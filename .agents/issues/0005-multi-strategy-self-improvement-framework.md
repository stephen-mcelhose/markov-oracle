# Issue 0005: Multi-Strategy Self-Improvement Framework

**Status**: Implemented  
**Component**: `internal/selfimprove`, `cmd/markov-oracle/`  
**Created**: 2026-12-05  

## Problem Description

The initial self-improvement engine focused exclusively on proposing parameterized Cypher `[:SEE_ALSO]` shortcut edges in the Relate knowledge graph via `solve.MFPTDelta`.

However, in an empirical neuro-symbolic assistant, agent bottlenecks occur across multiple architectural layers:
1. **Tooling Gaps**: Repeated compilation, syntax, or formatting crashes in `run_markov_go` indicate the agent lacks domain-specific helper tools (e.g. matrix construction, delimiter formatting).
2. **Instruction/Prompt Slips**: Disallowed stdlib imports (e.g. `log`, `os`) or missing function parameters indicate prompt boundary ambiguity.
3. **Workflow Inefficiencies**: Suboptimal tool call sequencing (e.g. missing invariant checks or redundant lookups) can be optimized via transition mass shifts.
4. **Knowledge Topology**: Mathematical reasoning hops can be reduced via `[:SEE_ALSO]` shortcut edges in Relate.

## Architecture & Scoring Model

The self-improvement engine evaluates empirical session trajectories across 4 distinct strategies, all scored on a normalized scale $[0.0, 1.0]$:

### 1. `suggest_tool` (Tool Suggestion)
- **Trigger**: Detected error frequencies and retry loops in specific tool stages.
- **Formulation**:
  $$\text{Score} = \min\left(0.95, \frac{\text{Sessions with Stage Errors}}{N} \times 1.3\right)$$
- **Lifecycle**: High when execution friction is high; decays to 0 as tooling stabilizes.

### 2. `suggest_prompt` (Prompt Suggestion)
- **Trigger**: Detected import rejections, syntax errors, or delimiter slips.
- **Formulation**:
  $$\text{Score} = \min\left(0.92, \frac{\text{Sessions with Prompt Slips}}{N} \times 1.4\right)$$
- **Lifecycle**: High during early onboarding; decays to 0 as prompt instructions clarify boundaries.

### 3. `suggest_workflow` (Workflow Suggestion)
- **Trigger**: First-order MFPT perturbation on the tool-stage absorbing Markov transition kernel via `solve.MFPTDelta`.
- **Formulation**:
  $$\text{Score} = \min\left(0.45, \frac{|\Delta \text{MFPT}_{\text{workflow}}|}{\text{Baseline MFPT}_{\text{workflow}}} \times 0.4\right)$$
- **Lifecycle**: Bounded by the discrete 3–4 tool orchestration graph.

### 4. `suggest_graph` (Knowledge Graph Shortcut)
- **Trigger**: First-order MFPT perturbation on the canonical entity URN transition kernel in Relate DB.
- **Formulation**:
  $$\text{Score} = \min\left(0.98, 0.50 + \frac{|\Delta \text{MFPT}_{\text{entity}}|}{\text{Baseline MFPT}_{\text{entity}}} \times 1.5\right)$$
- **Working Assumption (Graph Dominance)**: As tooling and prompts stabilize (operational errors $\to 0$), tool and prompt scores decay, allowing **`suggest_graph` to naturally become the dominant continuous improvement driver**.

## Implemented Deliverables

- `internal/selfimprove/optimize.go`:
  - `ImprovementStrategy` enum (`suggest_tool`, `suggest_prompt`, `suggest_workflow`, `suggest_graph`).
  - `ScoredImprovement` struct (`Strategy`, `Title`, `Target`, `Score`, `ExpectedImpact`, `MFPTDelta`, `Rationale`, `Details`).
  - `detectToolSuggestions`, `detectPromptSuggestions`, `convertWorkflowToImprovements`, and `convertGraphToImprovements`.
  - `OptimizationReport.RankedImprovements`, `OptimizationReport.DominantStrategy`, and `OptimizationReport.StrategyBreakdown`.
- `internal/selfimprove/guardrails_test.go`:
  - `TestImprovementStrategies_FourWayScoringAndDominance`: Table-driven tests validating tool/prompt dominance under friction and graph dominance under mature verified trajectories.
- `cmd/markov-oracle/cli_modes.go`:
  - Formatted multi-strategy breakdown in CLI report output.

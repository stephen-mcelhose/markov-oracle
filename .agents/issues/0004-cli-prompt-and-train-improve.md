# Issue 0004: CLI Interface for Ad-Hoc Prompts and Training/Optimization Loop

**Status**: Open  
**Component**: `cmd/markov-oracle/`, `internal/selfimprove`, `cmd/tools/`  
**Created**: 2026-12-05  

## Problem Description
Users need CLI capabilities for:
1. Executing single ad-hoc prompts with session continuity:
   ```sh
   markov-oracle [--session=<id>] "<prompt>"
   ```
2. Running a self-improvement training loop over the benchmark question corpus:
   ```sh
   markov-oracle train-and-improve --optimize-for=[simple|medium|hard|all] [--iterations=N]
   ```

## Detailed Command Specifications

### 1. Ad-Hoc Single Prompt Execution
- **Syntax**: `markov-oracle [--session=<id>] "<prompt>"`
- **Behavior**:
  - Initializes LLM agent with knowledge graph and tools.
  - Appends to or creates session `<id>`.
  - Runs agent turn, streams response to stdout, and records tool-call provenance into the audit store.

### 2. `train-and-improve` Command
- **Syntax**:
  ```sh
  markov-oracle train-and-improve --optimize-for=[simple|medium|hard|all] [--dataset=evals/benchmark_100.json] [--apply-cypher]
  ```
- **Behavior**:
  - Filters benchmark cases by `--optimize-for` (e.g. only `hard` or `all`).
  - Sequentially executes cases against the agent, gathering trajectory traces.
  - Runs `selfimprove.AnalyzeTrajectories` over the multi-sample run.
  - Prints baseline MFPT, entropy rate, and ranked graph reorganization suggestions.
  - When `--apply-cypher` is passed, opens Relate in read-write mode and applies the top-K non-conflicting `[:SEE_ALSO]` and shortcut edges.

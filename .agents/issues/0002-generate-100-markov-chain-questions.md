# Issue 0002: Generate Benchmark Dataset of 100 Markov Chain Questions

**Status**: Open  
**Component**: `evals/`, `internal/eval`  
**Created**: 2026-12-05  

## Problem Description
To rigorously evaluate the agent and drive data-driven Markov trajectory optimization, we need a diverse, structured benchmark dataset of **100 Markov chain questions** categorized by difficulty and task complexity.

## Dataset Specifications

1. **Class Distribution**:
   - **50 Simple Questions (50%)**:
     - Single-operator lookups (e.g. checking whether a 2x2 matrix is row-stochastic).
     - Stationary distribution on 2-state / 3-state ergodic chains.
     - Basic precondition and sentinel error queries (`ErrNotStochastic`, `ErrDimensionMismatch`).
   - **30 Medium Questions (30%)**:
     - Grassmann–Taksar–Heyman (GTH) on nearly-disconnected 4-state to 6-state chains.
     - Lumpability checks with `reduce.IsStronglyLumpable` and `reduce.Lump`.
     - Mean First-Passage Time (MFPT) to target state and fundamental matrix calculations.
     - Periodicity, communicating classes, and absorbing chain fundamental matrices.
   - **20 Hard Questions (20%)**:
     - Schur complement censoring (`reduce.Trace`) and sequential Tower Law verifications.
     - Kemeny–Snell spatial quotienting and commute time proofs.
     - Multi-class reducible decomposition and singular operator handling.
     - Sensitivity analysis / perturbation bounds on ill-conditioned kernels.

2. **Multi-Step Requirement**:
   - At least **10% of questions within each class** (minimum 5 simple, 3 medium, 2 hard; overall >= 10) MUST be **multi-step reasoning chains** requiring sequential tool calls (e.g., discover operator $\to$ verify invariants $\to$ generate code with `WitnessPayload` $\to$ verify numerical output).

3. **Storage & Format**:
   - Store as `evals/benchmark_100.json` conforming to `LiveCase` schema with `difficulty`, `is_multi_step`, `required_symbols`, and `forbidden_anti_terms`.

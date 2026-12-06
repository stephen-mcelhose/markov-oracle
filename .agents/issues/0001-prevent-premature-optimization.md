# Issue: Prevent Premature Optimization in Self-Improvement Engine (`inspect_self_and_optimize`)

**Status**: Open  
**Component**: `internal/selfimprove`, `internal/provenance`, `internal/tools`  
**Created**: 2026-12-05  

## Problem Description

The self-improvement optimization engine (`inspect_self_and_optimize`) models agent tool-call sequences and symbol provenance as stochastic Markov chains and computes policy perturbations minimizing Mean First-Passage Time (MFPT) to the absorbing success state (`run:verified`).

However, without sample-size thresholds and statistical significance controls, there is a risk of **premature optimization**:
1. **Low Sample Variance**: Proposing graph topology changes (e.g., adding direct `[:SEE_ALSO]` edges or shortcut links) based on 1–2 outlier queries or transient user phrasing.
2. **Overfitting to Recent Trajectories**: Over-weighting specific problem domains at the expense of general-purpose mathematical graph traversal.
3. **Graph Bloat**: Unchecked shortcut additions degrading graph sparsity, increasing memory footprint, and introducing cyclic shortcut bias in Cypher discover traversals.

## Required Guardrails & Future Enhancements

1. **Minimum Trajectory Threshold (Sample Significance Gate)**:
   - Enforce a minimum threshold $N_{\min}$ (e.g. $\ge 10$ distinct completed sessions) before generating structural graph mutations.
   - Return diagnostic metrics with a warning (`insufficient_sample_size: true`) when sample count is below threshold.

2. **Statistical Confidence / Regularization**:
   - Apply Laplace / Dirichlet smoothing to empirical transition counts to avoid zero-probability artifacts.
   - Require confidence bounds ($\Delta \text{MFPT} > \text{threshold}$ and relative variance below tolerance).

3. **Graph Sparsity & Edge Budget**:
   - Limit proposed shortcut additions with an explicit budget per node and degree centrality constraints.
   - Propose edge pruning alongside edge additions when shortcut utility decays.

4. **Approval & Staging Workflow**:
   - Ensure proposed mutations remain advisory (generating Cypher mutation scripts) rather than auto-committing into immutable knowledge graph storage without validation.

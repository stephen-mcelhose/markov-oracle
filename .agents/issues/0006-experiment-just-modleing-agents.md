# Issue 0006: Contingency Pivot — "Bail, This Isn't Working" (Model Generic Agent Interactions Instead)

**Status**: Contingency / Fallback (On Hold)  
**Component**: `agent-orchestration`, `workflows`  
**Created**: 2026-12-05  

## Purpose: Emergency Pivot Plan

This issue is an explicit **contingency exit ramp**: if the neuro-symbolic Markov mathematics grounding engine, sandboxed Go execution, or Relate graph self-improvement loops prove too brittle, slow, or unworkable for the demo/hackathon, **bail on the math domain solver entirely**.

## Fallback Approach: Generic Agent Workflow Modeling

Instead of solving stochastic process problems with `github.com/stephen-mcelhose/markov`, pivot to modeling generic multi-agent coordination as a Markov process:
1. Model multiple Google ADK agents interacting with each other and their environment.
2. Track agent-to-agent message passing and state transitions as a discrete-time Markov chain.
3. Use causal tracing / catrace over typical workflow graphs:
   - [ADK Workflow Graphs](https://adk.dev/graphs/)
   - [ADK Workflow Agents](https://adk.dev/agents/workflow-agents/)

## Activation Condition

Activate this pivot ONLY if the core neuro-symbolic loop (`traverse_math_graph` $\to$ `check_invariants` $\to$ `run_markov_go`) hits an unrecoverable blocker. As long as Milestone A (80% verified on medium GTH cases) and Milestone B continue delivering empirical data, keep this issue on hold.

# Markov-Oracle Experiments Index

Structured, Arbor-inspired experimentation log comparing independent worktree paths against the same frozen 20-case unseen holdout split (`evals/benchmark_100.json`: 10 simple, 6 medium, 4 hard) plus 10 out-of-distribution web-sourced textbook problems.

- **Template**: [`TEMPLATE.md`](TEMPLATE.md)

| Path | Branch | Verdict | Frozen 20-Case Holdout | Hard Tier (4) | Baseline MFPT | Key Finding |
| :--- | :--- | :---: | :---: | :---: | :---: | :--- |
| **Path 1: Curriculum Loop** | `exp/path-1-curriculum-loop` | `PRUNE` | `13/20 (65%) → 12/20 (60%)` | `3/4 → 2/4` | `8.19 → 6.20` | Curriculum-only `[:SEE_ALSO]` hits ~65% ceiling due to `NewKernel` hub-star spam & Go boilerplate (`suggest_tool: 0.95`). |
| **Path 2: Workflow Evolution** | `exp/path-2-workflow-evolution` | `ITERATE` | `12/20 (60%)` | `2/4` | `6.34` (Simple `4.25`) | Relate `(:Fact)` nodes + `witness_helper.go` cut boilerplate/import errors to **0**, flipping **`suggest_graph` (`0.78`) to #1 dominant strategy**. |
| **Path 2.1: Hub-and-Spoke Converge** | `exp/path-2-1-hub-and-spoke` | **`MERGE`** | **`18/20 (90.0%)`** | **`4/4 (100%)`** | **`5.04 (-38.5%)`** | Relate `(:TopicRouter)` core hubs + hub-spam `prune` + deterministic verifiers smashed the 80% gate, plus **8/10 (100% verified, 90% witness)** on 10 novel web problems. |

## Detailed Artifacts
- [`hub-and-spoke-converge/findings.md`](hub-and-spoke-converge/findings.md) & [`logs/run-log.md`](hub-and-spoke-converge/logs/run-log.md)
- [`hub-and-spoke-converge/findings-novel-web.md`](hub-and-spoke-converge/findings-novel-web.md) & [`logs/novel-web-log.md`](hub-and-spoke-converge/logs/novel-web-log.md)
- [`hub-and-spoke-converge/novel_web_cases.json`](hub-and-spoke-converge/novel_web_cases.json)
- [`curriculum-loop/plan.md`](curriculum-loop/plan.md), [`workflow-evolution/plan.md`](workflow-evolution/plan.md), [`goal-explore/plan.md`](goal-explore/plan.md)

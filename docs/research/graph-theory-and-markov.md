# Graph Theory & Markov Chain Foundations

> **Connection Hook:** Underpins **backbone nodes as sinks**, `catrace` trajectory analysis, **Schur trace-chain decomposition** (`FullMFPT ≈ TraceMFPT × MeanSpokeDwell`), and sink saturation/contraction.

## Graph Theory
- **Graph Theory (Wikipedia index):** https://en.wikipedia.org/wiki/Graph_theory
- **Directed Acyclic Graph (DAG):** https://en.wikipedia.org/wiki/Directed_acyclic_graph
- **Strongly Connected Components (SCC) & Condensation Graph:** https://en.wikipedia.org/wiki/Strongly_connected_component
- **Sources & Sinks (Absorbing Vertices):** https://en.wikipedia.org/wiki/Sink_(graph_theory)
- **Edge / Graph Contraction & Quotient Graphs** (schema-bearing contraction of spokes into hubs): https://en.wikipedia.org/wiki/Edge_contraction
- **Centrality & Backbone Identification** (betweenness / PageRank / hub structure): https://en.wikipedia.org/wiki/Centrality

## Markov Chains & Algebraic Reduction
- **Absorbing Markov Chain:** https://en.wikipedia.org/wiki/Absorbing_Markov_chain
- **Fundamental Matrix & Mean First Passage Time (MFPT):** https://en.wikipedia.org/wiki/Markov_chain#Hitting_times
- **Schur Complement** (exact algebraic elimination of spoke states to isolate the trace-chain backbone): https://en.wikipedia.org/wiki/Schur_complement
- **Lumpability / State Aggregation in Markov Chains:** https://en.wikipedia.org/wiki/Markov_chain#Lumpability

## Open Links (To Fill In)
- Formalizing how a **Backbone Sink** in our skill/memory hierarchy corresponds to a low-retention absorbing node in `catrace` / `markov-oracle`, and when upward escape indicates a missing hub vs. noise.

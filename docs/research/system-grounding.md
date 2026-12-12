# System Grounding: Tying the Entire Autonomous Research Loop to the Upstream Lean Proof Target

```mermaid
flowchart TD
    subgraph UpstreamTarget["1. The Ground-Truth Mathematical Objective"]
        Target["Upstream riemann-hypothesis / Mathlib4<br/>(490k LOC -> Compact, Human-Readable, Kernel-Verified Proofs)"]
    end

    subgraph ToolingStack["2. The Markov-Oracle Tooling Stack (The Means, NOT the End)"]
        RelateDB["RelateDB Proof-DAG (lean_dag.rl)<br/>24,618 Declarations / 43k Proof Edges"]
        MAB["Multi-Armed Bandit Engine<br/>(Graph vs Tools vs Prompt Routing)"]
        DockerOracle["Fail-Closed Docker Lean 4 Kernel Sandbox<br/>(Zero Sorry / Standard Axioms)"]
        HypoTree["hypo-tree CLI Suite<br/>(grade-sharded, export-graph, cluster-corpus)"]
    end

    subgraph MathematicalOutput["3. The Deliverable Evolved Artifacts"]
        EvolvedFile["experiments/lean-rh-evolution/EvolvedProofs.lean<br/>(130 Lines, 100% Verified, -59% to -98% AST Size)"]
        PRSpine["refactor/compact-reduction-spine<br/>(Upstream PR to riemann-hypothesis)"]
        Compendium["docs/compressed-proofs-compendium.md<br/>(Human-Readable Mathematical Translation)"]
    end

    ToolingStack --> UpstreamTarget
    UpstreamTarget --> MathematicalOutput
```

---

## The Complete Loop Summary:

1. **The Tooling (The Engine):**
   - RelateDB, Docker Lean Oracles, Cobra CLI (`hypo-tree`), and Multi-Armed Bandits exist solely to **discover the topological shortcuts and bridge lemmas** hidden within massive mathematical codebases.

2. **The Destination (The Math):**
   - We point all diagnostics, benchmark suites, and metric evaluations directly to `github.com/leanprover-community/riemann-hypothesis` and Mathlib.

3. **The Proof (The Output):**
   - We don't just produce logs or metrics; we produce **real, compilable `.lean` files** (`EvolvedProofs.lean`, branch `refactor/compact-reduction-spine`) that human mathematicians can review, verify, and merge!


# Inspiration

Large Language Models are surprisingly fragile when writing scientific and mathematical software. If you ask an AI coding assistant to find the steady-state distribution of a nearly-disconnected Markov chain, it will almost always generate standard LU decomposition code—leading to catastrophic numerical cancellation and silently wrong answers. Vector RAG doesn't fix this because mathematical correctness isn't about keyword similarity; it's about strict preconditions, domain constraints, and algebraic invariants.
While building markov—a finite-state Markov chain solver and model-reduction library in Go—we designed an executable, W3C SHACL-validated JSON-LD knowledge graph (surface.jsonld) that maps every Go operator to its formal LaTeX definitions, domain preconditions (req), sentinel error contracts (err), literature citations (src), and algebraic theorems (⊢). We realized that loading this formal specification into Relate (Neo4j’s embedded graph database) would give an AI agent a local, sub-millisecond mathematical brain.

see: https://github.com/stephen-mcelhose/markov

# What It Does

Markov-Oracle is a neuro-symbolic math and coding assistant powered by an embedded Relate graph database and a "Bring Your Own Agent" workflow (built with Google ADK / LangChain).
When a user asks a novel question about stochastic processes—such as "How can I compress this 1,000-state transition matrix without losing steady-state accuracy?"—the agent doesn't guess:
1. Graph Traversal: It queries Relate to discover the exact mathematical operators (reduce.IsStronglyLumpable, reduce.Lump, solve.Stationary), walking the edges between operators, preconditions, and cited literature.
2. Constraint Verification: It traverses [:REQUIRES] and [:THROWS] relationships to ensure domain rules (like spectral radius bounds or unichain requirements) are respected before writing a single line of code.
3. Proof-Carrying Execution: It generates idiomatic Go code backed by the markov library, runs it in a local sandbox, and validates the numerical output against the graph’s [:PROVES] invariants.

# How We Built It

• Embedded Graph Layer (Relate): We parsed our Go AST-checked surface.jsonld schema and mathematical invariants into Relate, modeling Packages, Symbols, Preconditions, Invariants, Errors, and Citations as connected nodes.
• Agentic Workflow (Google ADK / LangChain): We built a modular, bring-your-own-agent toolset giving the LLM structured Cypher traversal tools (traverse_math_graph, check_invariants) alongside a Go code execution tool.
• Core Math Engine (markov): Built in Go on top of Gonum, implementing Grassmann–Taksar–Heyman (GTH) subtraction-free solvers, Schur complement censoring, and Kemeny–Snell spatial quotienting.

# Why Relate Makes This Possible

Mathematical reasoning requires multi-hop traversal across tightly coupled constraints—something flat text chunks cannot represent. Because Relate runs as an embedded graph database right alongside our Go runtime, the agent can traverse formal theorems, error contracts, and API signatures locally with zero network overhead, turning an LLM from a probabilistic text generator into a verifiable mathematical engine.

# Dependencies

- Relate
- Google ADK
- stephen-mcelhose/markov

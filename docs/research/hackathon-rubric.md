# Relate by Neo4j Hackathon: Judging Rubric & Submission Checklist

Source: [https://relate.devpost.com/](https://relate.devpost.com/)
Theme: **"Context, connected"** — *An open source, embedded database for AI agents*
Deadline: **Dec 11, 2026 @ 6:00pm PST**

---

## 1. Judging Criteria (100 Points)

| Criterion | Weight | What Judges Look For |
| :--- | :---: | :--- |
| **Relate and connected context** | **30 pts** | How effectively the project uses Relate's graph relationships to support its main use case, and how easily judges can run and explore the graph with Relate working as described. |
| **Functionality and completeness** | **25 pts** | How much of the project's core use case works end-to-end. |
| **Usefulness** | **20 pts** | How clearly the project addresses a real problem for an intended user, who benefits, and concrete proof of value. |
| **Documentation and reproducibility** | **15 pts** | How clearly the README explains the project and how easily judges can clone, run, and inspect the graph without asking questions. |
| **Creativity** | **10 pts** | How fresh or inventive the idea or its use of Relate is. |

Judges: Michael Hunger, Andreas ("ABK") Kollegger, William Lyon, Oskar Hane, Yaru Lin, Kate Smith, Jennifer Reif, Stephen Chin (Neo4j).

---

## 2. Mandatory Submission Checklist

- [ ] **Project description**: Use case and what connects to what.
- [ ] **Public GitHub repo** with setup/usage README.
- [ ] **GitHub topic tag `relate`** (required; missing tag risks incomplete status). Optional recommended tag: `relate-neo4j-hackathon`.
- [ ] **Persistent Relate store**: Single `.rl` file or directory committed in the repo so judges can inspect it directly (in-memory-only stores cannot be inspected).
- [ ] **Working code** with Relate actually running (prompt-only entries are disqualified).
- [ ] **Demo video**: 1–2 minutes (screen share or presentation).

---

## 3. Required README Sections

The Devpost template requires `README.md` to answer *"how are you using Relate, and why?"* directly with these sections:

```markdown
# Project name
One-line pitch.

## Use case
What problem it solves and which relationships matter.

## How it uses Relate
- Mode: in memory | directory | single file
- Why this mode:
- What the graph models:

## Setup and run
Prerequisites, install steps, and the commands to reach a first result.

## Where the data lives
Path to the persistent store in this repo.
```

---

## 4. `markov-oracle` Gap Analysis & Priority Actions

| Priority | Gap | Impact on Rubric | Concrete Action |
| :---: | :--- | :--- | :--- |
| **P0** | `data/markov.rl` is untracked; provenance written to JSONL instead of Relate | **Relate & connected context (30 pts)** + Mandatory checklist | Commit persistent `data/markov.rl` (with learned `[:SEE_ALSO]` edges) and wire `data/provenance.rl` so judges can run `relate` directly on both the math KG and `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` provenance graph. |
| **P0** | Local `replace` paths in `go.mod` (`../relate`, `../markov`, `../adk-go`) break `git clone` | **Documentation & reproducibility (15 pts)** | Pin remote module versions where possible, provide `scripts/setup.sh` or container build instructions, and provide zero-build `relate` CLI queries against `data/markov.rl`. |
| **P0** | `README.md` missing required Devpost template headings + GitHub `relate` topic | **Documentation (15 pts)** + Mandatory checklist | Add exact Devpost sections (`## Use case`, `## How it uses Relate`, `## Setup and run`, `## Where the data lives`) and add `relate` + `relate-neo4j-hackathon` repo topics. |
| **P1** | Native Relate `FULLTEXT`/`VECTOR` `SEARCH` not yet showcased | **Relate & connected context (30 pts)** + **Creativity (10 pts)** | Upgrade `traverse_math_graph(intent: "discover")` to use Relate `FULLTEXT INDEX` / `VECTOR INDEX` `SEARCH` + 1-hop graph expansion (`[:SEE_ALSO]`, `[:PROVES]`, `[:REQUIRES]`). |
| **P1** | Demo video & side-by-side numerical kill-shot | **Usefulness (20 pts)** + Mandatory checklist | Record 90–120s demo contrasting Plain Gemini failing on ill-conditioned GTH chain (`med_gth_01`, $\varepsilon=10^{-9}$) vs. Oracle verifying to residual $<10^{-12}$ in ~10s, plus live `relate` Cypher inspection & `docs/learned-topology.mmd`. |

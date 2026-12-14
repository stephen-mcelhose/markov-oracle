# Research Note: AIP Skill Graph Structure & Empirical Contrast

**References:**
- Blumenfeld, Z., & Webber, J. *AIP: A Graph Representation for Learning and Governing Agent Skills.* (`arXiv:2606.04781`)
- Reference skill inspected: `aip-skillbench/generated-skills/3d-scan-calc/aip-from-curated/mesh-analysis/SKILL.md` (`aip` spec `v0.3a3`, `procedure.schema.json`)
- Empirical pilot capture: `internal/provenance/testdata/skillbench/cells/` (`3d-scan-calc`, `google-vertex/gemini-2.5-flash`)

---

## 1. Anatomy of an AIP `SKILL.md`

An AIP skill replaces free-form procedural prose with a two-part, schema-governed specification:

1. **YAML Frontmatter (Discovery & Governance Contract)**
   - `name`: canonical skill identifier matching directory name (`mesh-analysis`).
   - `description`: dense semantic routing summary.
   - `metadata.aip.spec` / `metadata.aip.schemaId`: pinned protocol version and JSON Schema (`procedure.schema.json`).

2. **Fenced `yaml` Procedure Body (Typed Execution Graph)**
   - **Activation Guardrails**: `purpose`, `trigger_when[]`, `do_not_use_when[]`, `scope_and_approval` (explicit read/write/network blast radius).
   - **Operational Nodes (`steps[]`)**: each step declares:
     - `name`, `description` (including exact invocation idioms and failure-mode warnings such as ASCII-fallback zeroing material IDs).
     - `script`: optional deterministic backing script (`scripts/mesh_tool.py`) separating control flow from heavy lifting.
     - **Typed I/O Ports (`inputs[]`, `outputs[]`)**: named, typed artifacts (`stl_path: string` $\to$ `main_part_volume: float`, `main_part_material_id: integer` $\to$ `density: float`, `density_units: string`).
   - **Implicit & Explicit DAG Edges (`[:DEPENDS_ON]`)**: whenever step $B$'s `inputs` reference a port produced by step $A$'s `outputs` (or an explicit `depends_on` entry), the procedure induces a Directed Acyclic Graph without requiring brittle prose ordering.

---

## 2. Why This Matters Empirically (Observed in Pilot Capture)

In our live `3d-scan-calc` pilot (`google-vertex/gemini-2.5-flash`), both `human-curated` and `aip-from-curated` activated `mesh-analysis` on step 1, but their execution trajectories diverged sharply immediately afterward:

| Mode | Step 3–9 Behavior | Hidden Shell Errors | Hard Tool Errors |
| :--- | :--- | :---: | :---: |
| **`human-curated`** | Hand-crafted `python3 -c '''...'''` **6 consecutive times** to import `MeshAnalyzer` | **5** (`File "<string>"` + 3 `Traceback`s, all masked as ACP `status="completed"`) | **2** (`write_file` failures) |
| **`aip-from-curated`** | Invoked the AIP step's CLI shim (`python3 .../scripts/mesh_tool.py /root/scan_data.stl`) once | **0** | **0** |

The AIP step's explicit `script: scripts/mesh_tool.py` binding + concrete CLI shim + typed output contract (`main_part_volume`, `main_part_material_id`, `total_components`) collapsed a 6-step, 5-error inline-Python excursion into **1 deterministic, zero-error execution step**.

---

## 3. Mapping AIP Directly into RelateDB & Markov Analysis

Because AIP is already a typed graph, it projects cleanly into a dedicated RelateDB (`experiments/skillbench-log-analysis/data/skillbench.rl`) alongside empirical runtime trajectories (`internal/graph/skillbench.go`):

```text
(:Task {id: "urn:skillbench:task:..."})
   ├──[:USES_SKILL]──▶ (:Skill {id: "urn:skillbench:skill:mesh-analysis"})
   │                      └──[:HAS_STEP]──▶ (:SkillStep {id: "urn:skillbench:step:mesh-analysis/analyze-mesh"})
   │                                            └──[:DEPENDS_ON]──▶ (:SkillStep)
   ▲
   │[:EVALUATES]
(:Session {app: "skillbench", mode, model, reward, success})
   └──[:HAS_CALL]──▶ (:ToolCall {seq, tool, intent, status, duration_ms})
                        └──[:TOUCHED]──▶ (:Skill | :SkillStep | :Artifact)
```

### Analytical Payoff
1. **Static vs. Empirical Graph Alignment**: Compare the *prescribed* AIP DAG (`[:HAS_STEP]` / `[:DEPENDS_ON]`) against *observed* agent transitions (`[:HAS_CALL]` / `[:TOUCHED]`) in the same Cypher substrate.
2. **Schur Trace Collapse (`reduce.Trace`)**: Because `ToolCall.intent` separates skill/think hubs from raw `execute`/`edit` excursions, we can integrate out hidden retry loops and measure exact hub-level Mean First-Passage Time (`solve.MFPTToTarget`).
3. **Dual-Strategy Evolution Bridge**: Separating `(:Skill)`/`(:SkillStep)` (knowledge/procedure graph) from `(:ToolCall)` (tool graph) provides the exact schema needed to evaluate static, adaptive, and phase-scheduled (front-load tools vs. front-load KG) optimization strategies.

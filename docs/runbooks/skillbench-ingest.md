# Runbook: Ingesting SkillBench Logs into Provenance & RelateDB

Reproducible commands for parsing captured `aip-skillbench` trajectories (`trajectory/acp_trajectory.jsonl`, `result.json`, `verifier/reward.txt`), loading them into RelateDB, and running Markov MFPT / Entropy analysis.

---

## Section 1 — Parsing Captured ACP Trajectories (`internal/provenance`)

### Verified Pilot Fixture
A real 3-mode capture (`3d-scan-calc`, `google-vertex/gemini-2.5-flash`: `noskill`, `human-curated`, `aip-from-curated`) is checked in at:
```text
internal/provenance/testdata/skillbench/cells/
```

### Run Parser Verification Tests
```bash
go test -v -count=1 ./internal/provenance/...
```

Expected highlights:
- **Zero double-counting**: `human-curated` includes both `agent/acp_trajectory.jsonl` and `trajectory/acp_trajectory.jsonl`; `LoadSkillBenchRun` anchors strictly on `trajectory/acp_trajectory.jsonl` and returns exactly `3` trials (`23` total tool calls: `4` `noskill`, `14` `human-curated`, `5` `aip-from-curated`).
- **Soft shell-error detection (H2)**:
  - `DetectSoftErrors: false` -> `human-curated` shows `2` error calls (`write_file` hard failures only); `noskill` shows `0`.
  - `DetectSoftErrors: true` -> `human-curated` exposes `7` error calls (`5` hidden Python/shell tracebacks + `2` hard `write_file` failures); `noskill` exposes `1` hidden syntax error; `aip-from-curated` stays at `0` errors.
- **URN extraction**: `activate_skill` and `/skills/<name>` paths emit `urn:skillbench:skill:<name>`; file reads/writes/shell targets emit `urn:skillbench:file:<path>`.
- **JSONL round-trip**: all `23` `ToolCallRecord` entries persist and replay cleanly through `provenance.NewFileStore`.

---

## Section 2 — Isolated RelateDB Ingestion (`internal/graph`)

All SkillBench experiments use a **dedicated RelateDB file** isolated on this branch (`experiments/skillbench-log-analysis/data/skillbench.rl`), keeping `data/markov.rl` and `data/provenance.rl` completely untouched.

### Schema Loaded into `skillbench.rl`
- `(:Task {id, name, difficulty, category, subcategory, task_type, skill_type})`
- `(:Skill {id, name, mode, description})` + `(:SkillStep {id, name, seq, script, description})`
- `(:Task)-[:USES_SKILL]->(:Skill)-[:HAS_STEP]->(:SkillStep)` and dataflow/explicit `(:SkillStep)-[:DEPENDS_ON]->(:SkillStep)`
- `(:Session {id, app: 'skillbench', task, mode, model, agent, trial_index, reward, has_reward, success, partial, error, created_at})-[:EVALUATES]->(:Task)`
- `(:Session)-[:HAS_CALL]->(:ToolCall {id, seq, tool, intent, status, duration_ms, ts, error})-[:TOUCHED]->(:Skill | :SkillStep | :Artifact)`

### Run RelateDB Adapter Verification Tests
```bash
make check RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release
```

Verified invariants:
- `ApplySkillBenchSchema` is idempotent.
- Pilot fixture loads `3` `:Session`, `23` `:ToolCall`, `1` `:Skill` (`mesh-analysis`), and **zero dropped `[:TOUCHED]` edges**.
- `LoadSkillBenchTrials(db)` round-trips `Success`, `Reward`, `Mode`, `Calls`, and `TouchedURNs` losslessly while remaining compatible with `LoadTrajectories(db)`.

---

## Section 3 — CLI Ingestion & Offline Markov Analysis (`cmd/skillbench-ingest`)

### Build the Isolated Pilot RelateDB & Run Per-Mode MFPT Analysis
```bash
CGO_LDFLAGS="-L/Users/stephen.mcelhose.ext/repos/relate/target/release" \
DYLD_LIBRARY_PATH="/Users/stephen.mcelhose.ext/repos/relate/target/release" \
go run ./cmd/skillbench-ingest \
  --jobs ../aip-skillbench/runs/pilot-3d-scan-calc/cells \
  --taxonomy ../aip-skillbench/task-taxonomy.csv \
  --skills ../aip-skillbench/generated-skills \
  --db experiments/skillbench-log-analysis/data/skillbench.rl \
  --out experiments/skillbench-log-analysis/results/pilot_analysis.json
```

### Verify Hypothesis H2 (Raw ACP Status vs. Soft-Error Detection)
Run `--dry-run --soft-errors=false` vs `--dry-run --soft-errors=true` on the same cells directory and compare `BaselineMFPT`, `EntropyRateBits`, and `States` (`run_shell_command:error`).

# Runbook: Capturing Real `aip-skillbench` Execution Logs

Reproducible procedure for running bounded [`zach-blumenfeld/aip-skillbench`](https://github.com/zach-blumenfeld/aip-skillbench) cohorts locally and capturing structured ACP agent trajectories (`acp_trajectory.jsonl`), trial results (`result.json`), and verifier rewards (`verifier/reward.txt`) for ingestion into `markov-oracle` (RelateDB + `internal/selfimprove`).

---

## 1. Prerequisites

- **Docker / Podman** daemon running (`docker info --format 'MemTotal={{.MemTotal}} NCPU={{.NCPU}}'`).
- **`uv`** and **`python3`** installed on `$PATH`.
- **Solver credentials** (one of):
  - **Vertex AI ADC (recommended here)**: `~/.config/gcloud/application_default_credentials.json` + `.env` containing `GOOGLE_CLOUD_PROJECT` and `GOOGLE_CLOUD_LOCATION=us-central1` (model: `google-vertex/gemini-2.5-flash`, agent: `gemini`).
  - **API key**: `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, or `OPENAI_API_KEY` in `../aip-skillbench/.env`.

---

## 2. One-Time `aip-skillbench` Setup

```bash
git clone --recurse-submodules https://github.com/zach-blumenfeld/aip-skillbench.git ../aip-skillbench
cd ../aip-skillbench
uv sync
```

> **Note:** A nested submodule inside `vendor/skillsbench/tasks/simpo-code-reproduction` has no upstream URL in `.gitmodules` and exits with a warning; all 95 task directories and 24 pre-generated AIP skill packs under `generated-skills/` are present and usable.

### Local Environment Compatibility Notes (Corporate TLS Proxy + Podman + `gemini-cli`)
If running behind a TLS-inspecting proxy (e.g., Netskope) or on Podman/macOS with `@google/gemini-cli@latest`, three compatibility shims are applied in `../aip-skillbench/aip_skillbench/_benchflow_patch.py` and `run_matrix.py`:
1. **Host CA injection** (`SKILLBENCH_EXTRA_CA_CERT`): extracts proxy root certs from host `$SSL_CERT_FILE` into `/usr/local/share/ca-certificates/*.crt` and `/etc/npmrc` inside each container before `install_agent`.
2. **Gemini headless trust**: sets `GEMINI_CLI_TRUST_WORKSPACE=true` in `agent_env` (required by current `@google/gemini-cli`).
3. **Exec timeout floor & Vertex preflight**: clamps short 10s `docker compose exec` timeouts to 60s for macOS Podman stability, sets `DOCKER_BUILDKIT=0` to avoid buildkit socket resets, and lets `run-matrix` accept `GOOGLE_CLOUD_PROJECT` when using `google-vertex/` models.

---

## 3. Running a Bounded Pilot Capture

### Dry-Run Verification
```bash
bash scripts/run_skillbench_capture.sh \
  --task 3d-scan-calc \
  --model google-vertex/gemini-2.5-flash \
  --agent gemini \
  --modes noskill,human-curated,aip-from-curated \
  --trials 1 \
  --concurrency 1 \
  --out runs/pilot-3d-scan-calc \
  --dry-run
```

### Live Capture (~10 min for 3 modes × 1 trial on `3d-scan-calc`)
```bash
bash scripts/run_skillbench_capture.sh \
  --task 3d-scan-calc \
  --model google-vertex/gemini-2.5-flash \
  --agent gemini \
  --modes noskill,human-curated,aip-from-curated \
  --trials 1 \
  --concurrency 1 \
  --out runs/pilot-3d-scan-calc
```

Recommended fast tasks with lightweight Dockerfiles (10–18 lines, no `libreoffice`/`curl` in `Dockerfile`) and pre-generated `aip-from-curated` skills:
- `3d-scan-calc` (`hard`, `industrial-physical-systems`, 10-line Dockerfile)
- `travel-planning` (`medium`, `mathematics-or-formal-reasoning`, 15-line Dockerfile)
- `parallel-tfidf-search` (`medium`, `software-engineering`, 16-line Dockerfile)
- `civ6-adjacency-optimizer` (`medium`, `mathematics-or-formal-reasoning`, 17-line Dockerfile)
- `dialogue-parser` (`easy`, `software-engineering`, 18-line Dockerfile)

---

## 4. Captured Artifact Layout & Verification

Each campaign writes:
```text
../aip-skillbench/runs/<campaign>/
├── campaign.json
├── summary.jsonl                       # 1 JSON row per (task, model, mode, trial)
├── logs/<task>__<model>/<cell>.log
└── cells/<task>__<model>/<cell>/<timestamp>/<task>__<hex>/
    ├── config.json
    ├── result.json                     # n_tool_calls, timing, rewards, error, partial_trajectory
    ├── timing.json
    ├── prompts.json
    ├── trajectory/acp_trajectory.jsonl # AUTHORITATIVE per-event trajectory (present even on partial/error runs)
    ├── agent/acp_trajectory.jsonl      # Mirror (only present on completed runs)
    └── verifier/reward.txt             # Final numeric score (0.0..1.0)
```

### Verify Captured Logs
```bash
cat ../aip-skillbench/runs/pilot-3d-scan-calc/summary.jsonl
```

Inspect per-trial tool sequences:
```bash
python3 -c '
import glob, json, os
base = "../aip-skillbench/runs/pilot-3d-scan-calc/cells"
for path in sorted(glob.glob(base + "/**/trajectory/acp_trajectory.jsonl", recursive=True)):
    events = [json.loads(l) for l in open(path) if l.strip()]
    tools = [
        (e["tool_call_id"].split("__")[0], e.get("kind"), e.get("status"))
        for e in events if e.get("type") == "tool_call"
    ]
    print(os.path.relpath(path, base), f"events={len(events)} tools={len(tools)}", tools)
'
```

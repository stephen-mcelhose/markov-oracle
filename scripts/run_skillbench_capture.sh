#!/usr/bin/env bash
set -euo pipefail

# Reproducible capture wrapper for running a bounded zach-blumenfeld/aip-skillbench
# cohort and capturing structured ACP trajectory + verifier logs.
#
# Usage:
#   scripts/run_skillbench_capture.sh \
#     --task 3d-scan-calc \
#     --model google-vertex/gemini-2.5-flash \
#     --agent gemini \
#     --modes noskill,human-curated,aip-from-curated \
#     --trials 1 \
#     --concurrency 1 \
#     --out runs/pilot-3d-scan-calc

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
SKILLBENCH_DIR="${SKILLBENCH_DIR:-$(cd "${REPO_ROOT}/.." && pwd)/aip-skillbench}"
ENV_FILE="${ENV_FILE:-${REPO_ROOT}/.env}"

TASKS=()
MODEL="google-vertex/gemini-2.5-flash"
AGENT="gemini"
MODES="noskill,human-curated,aip-from-curated"
TRIALS=1
CONCURRENCY=1
OUT_DIR="runs/pilot-$(date +%Y-%m-%d__%H-%M-%S)"
DRY_RUN=false

usage() {
  cat <<'EOF'
Usage: scripts/run_skillbench_capture.sh [OPTIONS]

Run a bounded aip-skillbench cohort and capture structured trajectory logs.

Options:
  --task <name>          Task name (repeatable; default: 3d-scan-calc)
  --model <model>        Solver model (default: google-vertex/gemini-2.5-flash)
  --agent <agent>        Solver agent (default: gemini)
  --modes <csv>          Comma-separated modes (default: noskill,human-curated,aip-from-curated)
  --trials <n>           Trials per (task, model, mode) cell (default: 1)
  --concurrency <n>      Concurrent Docker sandboxes (default: 1)
  --out <dir>            Output campaign dir relative to aip-skillbench (default: runs/pilot-<ts>)
  --skillbench-dir <dir> Path to cloned aip-skillbench repo (default: ../aip-skillbench)
  --env-file <path>      Path to .env with GCP/API settings (default: <repo>/.env)
  --dry-run              Print resolved command without executing
  -h, --help             Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --task) TASKS+=("$2"); shift 2 ;;
    --model) MODEL="$2"; shift 2 ;;
    --agent) AGENT="$2"; shift 2 ;;
    --modes) MODES="$2"; shift 2 ;;
    --trials) TRIALS="$2"; shift 2 ;;
    --concurrency) CONCURRENCY="$2"; shift 2 ;;
    --out) OUT_DIR="$2"; shift 2 ;;
    --skillbench-dir) SKILLBENCH_DIR="$2"; shift 2 ;;
    --env-file) ENV_FILE="$2"; shift 2 ;;
    --dry-run) DRY_RUN=true; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "error: unknown flag: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [[ ${#TASKS[@]} -eq 0 ]]; then
  TASKS=("3d-scan-calc")
fi

if [[ ! -d "${SKILLBENCH_DIR}" ]]; then
  echo "error: aip-skillbench directory not found at ${SKILLBENCH_DIR}" >&2
  echo "hint: git clone --recurse-submodules https://github.com/zach-blumenfeld/aip-skillbench.git ${SKILLBENCH_DIR}" >&2
  exit 1
fi

CALLER_GCP_LOC="${GOOGLE_CLOUD_LOCATION:-}"
if [[ -f "${ENV_FILE}" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "${ENV_FILE}"
  set +a
fi
if [[ -n "${CALLER_GCP_LOC}" ]]; then
  export GOOGLE_CLOUD_LOCATION="${CALLER_GCP_LOC}"
fi

# Extract corporate proxy CA certs (if present in host SSL_CERT_FILE) so fresh
# Debian/Ubuntu containers trust outbound HTTPS during agent installation.
if [[ -z "${SKILLBENCH_EXTRA_CA_CERT:-}" && -n "${SSL_CERT_FILE:-}" && -f "${SSL_CERT_FILE}" ]]; then
  PROXY_CA_TMP="/tmp/skillbench-proxy-ca.pem"
  python3 - "${SSL_CERT_FILE}" "${PROXY_CA_TMP}" <<'PY'
import re, subprocess, sys
src, dst = sys.argv[1], sys.argv[2]
raw = open(src, encoding="utf-8", errors="ignore").read()
certs = re.findall(r"-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----", raw, re.S)
kept = []
for c in certs:
    out = subprocess.check_output(["openssl", "x509", "-noout", "-subject"], input=c.encode()).decode()
    if any(k in out.lower() for k in ("goskope", "netskope", "bayer", "zscaler", "corporate")):
        kept.append(c)
if kept:
    open(dst, "w", encoding="utf-8").write("\n".join(kept) + "\n")
    print(f"[capture] extracted {len(kept)} proxy CA cert(s) -> {dst}")
PY
  if [[ -f "${PROXY_CA_TMP}" ]]; then
    export SKILLBENCH_EXTRA_CA_CERT="${PROXY_CA_TMP}"
  fi
fi

CMD=(uv run aip-skillbench run-matrix)
for t in "${TASKS[@]}"; do
  CMD+=(--task "$t")
done
CMD+=(--model "${MODEL}" --agent "${AGENT}")

IFS=',' read -r -a MODE_ARR <<< "${MODES}"
for m in "${MODE_ARR[@]}"; do
  CMD+=(--mode "${m}")
done
CMD+=(--trials "${TRIALS}" --concurrency "${CONCURRENCY}" --out "${OUT_DIR}" --yes)

echo "[capture] skillbench_dir=${SKILLBENCH_DIR}"
echo "[capture] out=${OUT_DIR}"
echo "[capture] cmd: DOCKER_BUILDKIT=0 ${CMD[*]}"

if [[ "${DRY_RUN}" == "true" ]]; then
  exit 0
fi

cd "${SKILLBENCH_DIR}"
DOCKER_BUILDKIT=0 "${CMD[@]}"

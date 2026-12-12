# Pinned Upstream Lean 4 Corpora (Phase 0 — Text-Only Audit)

All upstream repositories were shallow-cloned (`--depth 1`) **outside** `markov-oracle` under `/Users/stephen.mcelhose.ext/repos/` and treated strictly as untrusted UTF-8 text during Phase 0. Zero `scripts/*.py`, `lakefile.*`, `lake build`, or `lake exe cache get` commands were executed on the host.

| Repository | Pinned Commit SHA | Lean Toolchain | `.lean` Files | Primary Role in Track B |
| :--- | :--- | :--- | ---: | :--- |
| `leanprover-community/riemann-hypothesis` | `5854bac5896b4c4d96326b3ad500ef4932b40071` | `leanprover/lean4:v4.37.0-rc1` | 820 (`src/`) | Primary proof-DAG corpus (`src/Lib/`, `src/New/`, `src/Statements.lean`, `src/Main.lean`) |
| `lsernau/grh-lean` | `72fead102f663d5c7a407964a13dc0cf9d977207` | `leanprover/lean4:v4.35.0` | 805 (`grh/`) + 796 (`grh-compact/`) | Secondary comparison corpus (`grh` vs. `grh-compact` compression reference) |
| `AlexKontorovich/PrimeNumberTheoremAnd` | `471f10c8164d59ed782680c5cd5d884e632e43c9` | `leanprover/lean4:v4.36.0` | 235 | Secondary analytic number theory reference corpus |

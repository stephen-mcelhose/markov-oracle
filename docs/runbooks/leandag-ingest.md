# Runbook: Ingesting Lean 4 Repositories into RelateDB (`leandag-ingest`)

## Goal
Parse raw Lean 4 source files across an external repository (e.g. `/Users/stephen.mcelhose.ext/repos/riemann-hypothesis`), validate dependency syntax and anchor reachability with `--validate-only`, and ingest the full declaration proof-DAG into an isolated, single-file RelateDB database (`experiments/lean-rh-evolution/data/lean_dag.rl`) to serve as an immutable Golden Master.

---

## Preconditions
Complete every check before Step 1.

1. **Relate C-FFI Shared Library:** Verify `librelate_ffi` is built and export dynamic linker flags.
   ```bash
   ls -lh /Users/stephen.mcelhose.ext/repos/relate/target/release/librelate_ffi.*
   ```
   **Expected output:** Shared library present (`.dylib` on macOS / `.so` on Linux). Set environment:
   ```bash
   export CGO_LDFLAGS="-L/Users/stephen.mcelhose.ext/repos/relate/target/release"
   export DYLD_LIBRARY_PATH="/Users/stephen.mcelhose.ext/repos/relate/target/release"
   ```

2. **Pinned External Lean 4 Repository:** Verify the target corpus is cloned outside `markov-oracle`.
   ```bash
   test -d /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src && echo "CORPUS_OK"
   ```
   **Expected output:** `CORPUS_OK` *(Never execute `lake`, `elan`, or `scripts/*.py` inside untrusted upstream repos on the host Mac).*

3. **No Active Locks on Golden Master DB:** Ensure no other processes have write locks on `data/lean_dag.rl`.

---

## Steps

### Step 1: Pre-Flight Syntax & Anchor Validation (`--validate-only`)
**Why:** Streams through all `.lean` files in the source tree to parse modules, declarations, proof bodies, and cross-references without modifying any database on disk.

```bash
go run ./cmd/leandag-ingest \
  --corpus /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src \
  --validate-only
```

**Expected output:**
```text
[leandag] Validating corpus at /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src...
[leandag] Parsed 2209 modules, 24618 declarations, 19231 proofs.
[leandag] Validation clean: 0 orphan declarations, 0 syntax errors.
```

**What this means:** Parser successfully resolved the module tree. Proceed to full database ingestion.

---

### Step 2: Full Database Ingestion into RelateDB
**Why:** Creates the single-file Parquet-backed RelateDB bundle (`lean_dag.rl`) with schema constraints, `:Module`, `:Declaration`, and `:Proof` nodes, and `:CONTAINS`, `:PROVES`, and `:DEPENDS_ON` edges.

```bash
go run ./cmd/leandag-ingest \
  --corpus /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src \
  --db experiments/lean-rh-evolution/data/lean_dag.rl
```

**Expected output:**
```text
[leandag] Ingesting /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src -> experiments/lean-rh-evolution/data/lean_dag.rl...
[leandag] Applied schema DDL (version 1).
[leandag] Wrote 2209 modules.
[leandag] Wrote 24618 declarations.
[leandag] Wrote 19231 proofs and dependency edges.
[leandag] Ingestion complete in 4.2s.
```

**What this means:** The Golden Master DB is populated and ready for read-only Copy-on-Write benchmark cloning.

---

### Step 3: Post-Ingest Structural Integrity Audit (`dag audit`)
**Why:** Verifies that no orphan nodes exist and that key target anchor theorems (`riemannHypothesis`, `New.zeros_on_line`) exist in the graph and can reach root definitions.

```bash
go run ./cmd/leanbench dag audit \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --anchors "riemannHypothesis,New.zeros_on_line"
```

**Expected output:**
```json
{
  "modules": 2209,
  "declarations": 24720,
  "proofs": 19333,
  "orphan_declarations": 0,
  "orphan_proofs": 0,
  "empty_signatures": 91,
  "local_import_cycles": 0,
  "verified_anchors": [
    "riemannHypothesis",
    "New.zeros_on_line"
  ],
  "missing_anchors": null,
  "pass": true
}
```

**What this means:** `pass: true` confirms the database is healthy and ready to serve as the immutable Golden Master.

---

## Troubleshooting

| Symptom / Error Signal | Cause | Recovery Command |
| :--- | :--- | :--- |
| `dyld: Library not loaded: @rpath/librelate_ffi.dylib` | Dynamic linker cannot find Relate C-FFI shared library. | `export DYLD_LIBRARY_PATH=/Users/stephen.mcelhose.ext/repos/relate/target/release` |
| `leandag: target anchor not found: riemannHypothesis` | Source directory passed to `--corpus` does not point to `src/` root. | Verify `--corpus /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src`. |
| `database is locked` | An interactive `relate -d` shell or previous ingest process is still open. | Close other shells or kill hanging processes before writing. |

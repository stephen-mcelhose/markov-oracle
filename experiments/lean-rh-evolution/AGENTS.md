# Experiment Orchestration & Execution Contract (`experiments/lean-rh-evolution/AGENTS.md`)

Codifies the disciplined, knob-driven experimental workflow established during Track B (Issue #48). Every future agent running or extending Lean 4 proof-evolution experiments MUST follow this contract.

---

## 1. Pre-Registration Before Every Run (No Ad-Hoc Tweaks)

Before running any LLM calls—including follow-on iterations—you **MUST** commit an `experiment-spec[-iterN].md` file that explicitly states:
1. **The exact knob(s) being turned** (ideally **1 knob per iteration**; list all other variables held strictly constant).
2. **Falsifiable hypothesis & numeric expected ranges** (e.g., `Expr.size` compression, cross-theorem reuse rate, `FullMFPT`, `max_retention`).
3. **Explicit falsification bar** stating what observed outcome disconfirms the hypothesis.
4. **Never mutate the benchmark suite (`suite.go`) between iterations** when comparing policies; if the suite changes, start a new numbered experiment family.

---

## 2. Deterministic Oracle & Isolation Guardrails (Fail-Closed)

- **Lean 4 Kernel Oracle First:** Never trust tactic line counts (`aesop`/`simp_all` can shrink lines while inflating kernel `Expr.size`) or static regex dependency edges alone. Verify every baseline and candidate proof via `LeanOracle` (`0 sorry`, `#print axioms ⊆ {propext, Quot.sound, Classical.choice}`, exact kernel `Expr.size` from `.thmInfo`, exact `UsedConstants`).
- **Fail-Fast Baseline Gate:** Kernel-verify 100% of baseline proofs *before* making any Vertex AI call.
- **Container-Only Execution:** Run `elan`/`lean`/`lake` strictly inside an isolated, non-root Docker/Podman container (`--network none --read-only --cap-drop ALL`, zero `$HOME`/`.env`/`~/.config/gcloud` mounts). If the container runtime is down, **STOP and surface it** — never fall back to host `elan`/`lake`.
- **Untrusted Upstream Corpora:** Shallow-clone (`--depth 1`) outside the repo, pin commit SHAs in `SOURCES.md`, and treat `*.lean` strictly as untrusted UTF-8 text on the host.

---

## 3. Secrets & `.env` Hygiene

- **NEVER** print, echo, log, hardcode, or commit `.env` values, GCP project IDs, or API keys in code, docs, handoffs, or commit messages.
- Run a secret grep on `git diff --cached` before every commit.

---

## 4. Gated Execution & Verbatim Lessons Learned

- **Hard-Stop Gates:** Pause for explicit user `GO / NO-GO` before paid LLM runs or container-runtime restarts affecting other workloads. Present a terse plan + exact scope before asking for GO.
- **Preserve All Raw Artifacts:** Never overwrite prior `results/phase3_iterN_run.json` files; keep every iteration's raw JSON intact for longitudinal comparison.
- **Mandatory Lessons Learned After Every Run:** Immediately after each experiment finishes, update `findings.md` with:
  1. Verbatim multi-iteration comparison table (including 95% bootstrap CIs and total LLM call counts),
  2. Honest Hypothesis Scorecard (`CONFIRMED` / `PARTIALLY CONFIRMED` / `DISCONFIRMED`) graded strictly against the pre-registered spec,
  3. Concrete **Lessons Learned** explaining *why* each knob moved each metric (especially regressions and disconfirmed hypotheses) before proposing the next knob turn.
- **Quality Gate:** `make check RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release` MUST pass before committing or pushing.

# V2 Real-Corpus Refactoring Candidates (ADR 0006 Protocol)

**Status:** Candidate staging for review & further investigation (NOT submitted upstream).  
**Oracle:** `markov-oracle/lean4-oracle:v4.37.0-rc1-rh-base` + `--olean-volume rh-olean-cache` (`--network none --read-only --cap-drop ALL`, `-D Elab.async=false`, `set_option trace.profiler.useHeartbeats true`).

---

## Baseline Profile (Real `riemann-hypothesis` + `TauCeti` Files)

| ID | Target Declaration | File | Baseline `Expr.size` | Baseline Heartbeats (raw) | Baseline Wall-Clock |
|---|---|---|---:|---:|---:|
| `B1` | `New.Floors.IntegralPlace.IsLargeLatticeData.isCut_besselVector` | `New/Spanning/Frames/BesselVector.lean` | `7,824,868` | `9,244` (`9,244,984`) | `46,362 ms` |
| `B3` | `New.artinMap_surjective` | `Lib/ClassField/Global/NormTheorems.lean` | `57,564` | `761` (`761,756`) | `5,420 ms` |
| `B4` | `New.isCuspKernel_typeKernel` | `Lib/Adelic/AutomorphicForms/RealConvolution.lean` | `2,253,502` | `9,127` (`9,127,515`) | `29,460 ms` |
| `B5` | `New.LevelPlaces.LevelForm.innerAt_eq_stdClassSum` | `Lib/Adelic/AutomorphicForms/PAdicGauge.lean` | `31,098,301` | `23,566` (`23,566,074`) | `69,868 ms` |
| `A5` | `New.Data.exists_sum_choiceFn_eq_integral` | `New/OneLift/ComparisonOperator/ProductsSpan.lean` | `27,698,031` | `22,481` (`22,481,303`) | `169,750 ms` |

---

## Candidate 1: `B4` — `New.isCuspKernel_typeKernel`

- **File:** `src/Lib/Adelic/AutomorphicForms/RealConvolution.lean`
- **Patch:** `experiments/lean-rh-evolution/results/v2_b4_RealConvolution.patch`
- **Verification (`leanbench oracle check`):**
  - `verified: true`, `has_sorry: false`, `standard_axioms_only: true` (`["propext", "Classical.choice", "Quot.sound"]`)
  - **Baseline → Candidate `Expr.size`:** `2,253,502 → 1,515,445` (**−738,057, −32.8%**)
  - **Baseline → Candidate Heartbeats:** `9,127,515 → 3,952,882` raw (`9,127 → 3,952`, **−56.7%**)
  - **Baseline → Candidate Wall-Clock:** `29,460 ms → 17,056–18,098 ms` (**−39% to −42%**)
  - **Pareto Gate (`IsParetoImprovement`):** **PASS**

### Reproducibility
```bash
leanbench oracle check \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-rh-base \
  --olean-volume rh-olean-cache \
  --timeout 180 \
  --theorem New.isCuspKernel_typeKernel \
  --file <patched-RealConvolution.lean>
```

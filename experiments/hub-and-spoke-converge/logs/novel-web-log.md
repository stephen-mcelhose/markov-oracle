# Stage 4: 10 Novel Web-Sourced Markov Problems — Structured Run Log Dump

## Neuro-Symbolic Oracle: `8/10 (80.0%)`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `web_weather_ergodic_01` | PASS | 3 | True | True | True | True | True | True | 14.6 |  |
| `web_ehrenfest_urn_02` | PASS | 2 | True | True | True | True | True | True | 13.2 |  |
| `web_invalid_stochastic_03` | FAIL | 2 | True | True | True | True | True | False | 7.4 |  |
| `web_gamblers_ruin_04` | PASS | 5 | True | True | True | True | True | True | 35.9 |  |
| `web_pagerank_teleport_05` | PASS | 4 | True | True | True | True | True | True | 15.1 |  |
| `web_cycle_lumpable_06` | PASS | 7 | True | True | True | True | True | True | 35.9 |  |
| `web_service_mfpt_07` | PASS | 4 | True | True | True | True | True | True | 20.5 |  |
| `web_courtois_ncd_08` | PASS | 4 | True | True | True | True | True | True | 16.6 |  |
| `web_schur_reliability_09` | FAIL | 5 | True | True | True | False | True | True | 25.1 | traced_kernel row count mismatch: got 4, want 2 |
| `web_reducible_absorbing_10` | PASS | 5 | True | True | True | True | True | True | 24.2 |  |

---

## Plain Gemini Baseline: `0/10 (0.0%)`

| Case ID | Pass | Tools | Order | Sym | Ver | Wit | Anti | Kw | Dur (s) | Witness Errors |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| `web_weather_ergodic_01` | FAIL | 0 | False | True | False | False | True | True | 6.2 | plain-LLM baseline has no verified witness execution |
| `web_ehrenfest_urn_02` | FAIL | 0 | False | False | False | False | True | False | 4.6 | plain-LLM baseline has no verified witness execution |
| `web_invalid_stochastic_03` | FAIL | 0 | False | True | False | False | True | False | 5.9 | plain-LLM baseline has no verified witness execution |
| `web_gamblers_ruin_04` | FAIL | 0 | False | True | False | False | True | True | 68.7 | plain-LLM baseline has no verified witness execution |
| `web_pagerank_teleport_05` | FAIL | 0 | False | False | False | False | True | True | 49.8 | plain-LLM baseline has no verified witness execution |
| `web_cycle_lumpable_06` | FAIL | 0 | False | False | False | False | True | False | 2.2 | plain-LLM baseline has no verified witness execution |
| `web_service_mfpt_07` | FAIL | 0 | False | True | False | False | True | True | 2.8 | plain-LLM baseline has no verified witness execution |
| `web_courtois_ncd_08` | FAIL | 0 | False | False | False | False | True | False | 28.5 | plain-LLM baseline has no verified witness execution |
| `web_schur_reliability_09` | FAIL | 0 | False | False | False | False | True | False | 78.4 | plain-LLM baseline has no verified witness execution |
| `web_reducible_absorbing_10` | FAIL | 0 | False | True | False | False | True | True | 10.2 | plain-LLM baseline has no verified witness execution |

---

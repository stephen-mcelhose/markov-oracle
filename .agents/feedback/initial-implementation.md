# Adversarial Review: Markov-Oracle Initial Agent Workflow

**Date**: 2026-12-05  
**Scope**: End-to-end adversarial review of the current `markov-oracle` agent workflow (`internal/adkagent`, `internal/mcpserver`, `internal/tools`, `internal/sandbox`, `internal/verify`, `internal/provenance`, `internal/selfimprove`, `internal/graph`, `internal/eval`, `AGENTS.md`, and `.agents/issues/0001–0004`) benchmarked against external industry best practices.

---

## Executive Summary

The core neuro-symbolic thesis of `markov-oracle` (embedded Relate mathematical knowledge graph + independent pure-Go `[:PROVES]` numerical witness verification + dual ADK-Go/MCP surfaces) is sound and already delivers fast, deterministic local execution.

However, an adversarial review against current agent-engineering standards exposes **4 Critical (P0)**, **3 High (P1)**, and **3 Medium (P2)** structural flaws introduced across the initial implementation and recent `web_fetch` / `inspect_self_and_optimize` extensions:

1. **P0 Security & Correctness**: Unrestricted SSRF + indirect prompt injection in `web_fetch`; raw string-interpolated Cypher injection (plus URN/name mismatch) in `selfimprove.generateEntityCypher`; silent `verified: true` bypass when `claimed_invariants` and `symbols` are empty in `sandbox.computeVerified`; and unisolated sandbox execution allowing network module fetches (`-mod=mod`) and unbounded host memory/CPU usage.
2. **P1 Workflow & Self-Improvement Integrity**: All workflow rules (step order, anti-term hygiene, turn caps) are prompt-only with zero ADK callbacks or deterministic control flow; provenance silently drops all errors in `RunMarkovGo`, omits `CheckInvariants` and `WebFetch`, and conflates every session into `"default"`; and `internal/selfimprove` hand-rolls `gonum/mat` inversion instead of calling `github.com/stephen-mcelhose/markov` (`solve.MFPTToTarget` / `solve.MFPTDelta`), fabricates transitions from dead ends to `run:verified`, and still emits executable `MERGE` Cypher when `PrematureOptProtected` is true.
3. **P2 Tooling, Context & Evals**: Tool overlap (`symbol_detail` vs. `check_invariants`) and verbose SHACL/wiki dumps bloat context; `inspect_self_and_optimize` and `web_fetch` pollute the user-facing toolset; and live evals grade weak substring/self-report proxies rather than ground-truth numerical equivalence and multi-trial consistency (`pass@k` vs. `pass^k`).

```mermaid
flowchart TB
    subgraph Current["Current Workflow (Unconstrained Single Loop)"]
        U1["User / Prompt"] --> LLM1["Single LLMAgent (5 tools, prompt-only rules, no turn cap)"]
        LLM1 --> T1["traverse_math_graph + check_invariants (overlapping, verbose)"]
        LLM1 --> T2["run_markov_go (verified=true if claimed==0; -mod=mod)"]
        LLM1 --> T3["web_fetch (open SSRF + raw untrusted text -> prompt injection)"]
        LLM1 --> T4["inspect_self_and_optimize (hand-rolled Inv, string-formatted Cypher, default session)"]
    end

    subgraph Target["Recommended Hardened Workflow"]
        U2["User / Prompt"] --> CB1["BeforeModel / BeforeTool Guardrails (step order, budget cap, URL allowlist)"]
        CB1 --> Core["Core Math Agent (2-3 crisp tools: discover/contract, run_markov_go)"]
        Core --> Sand["Offline Sandbox (GOPROXY=off, -mod=readonly, rlimits, strict verified gate)"]
        Core --> CB2["AfterModel Guardrail (anti-term check, verified claim check)"]
        Core --> Prov["Session-Scoped Provenance Ledger (all tools + errors)"]
        Prov -. "Offline CLI / Operator Gate (N >= 10)" .-> Opt["markov-backed MFPT Optimizer (parameterized Cypher + human approval)"]
    end
```

---

## 1. Industry Best Practices Baseline

| Source | Core Principle Applied in This Review |
|---|---|
| [Anthropic — Building Effective AI Agents](https://www.anthropic.com/research/building-effective-agents) | Prefer deterministic code-controlled workflows for known multi-step sequences; use open-ended agents only where next steps cannot be predefined. Bound loops, sandbox execution, and keep orchestration simple. |
| [Anthropic — Writing Effective Tools for AI Agents](https://www.anthropic.com/research/writing-tools-for-agents) | Build fewer, distinct, high-impact tools that consolidate frequently chained operations rather than mirroring raw APIs. Return semantic, token-efficient payloads tailored to LLM context budgets. |
| [Google ADK 2.0 — Workflows & Callback Patterns](https://adk.dev/callbacks/design-patterns-and-best-practices/) | Enforce policies and step guardrails deterministically via `before_model_callback`, `before_tool_callback`, `after_model_callback`, and ADK Plugins—never rely on system prompts alone. Keep callbacks focused and idempotent. |
| [OpenAI — Practical Guide to Building Agents](https://openai.com/business/guides-and-resources/a-practical-guide-to-building-ai-agents/) & [Resisting Prompt Injection](https://openai.com/index/designing-agents-to-resist-prompt-injection/) | Layer input, tool, and output guardrails; require explicit run/turn exit limits; treat all retrieved/fetched text as untrusted data and constrain blast radius assuming injection may succeed. |
| [OWASP MCP Security Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/MCP_Security_Cheat_Sheet.html) & [MCP Local Server Security](https://modelcontextprotocol.io/docs/draft/tutorials/security/local-server-security) | Validate every LLM-supplied tool parameter; prevent SSRF by allowlisting domains, validating resolved IPs at dial time, blocking private/loopback/metadata ranges, and restricting redirects. Use process isolation for local servers and code execution. |
| [Anthropic — Demystifying Evals for AI Agents](https://www.anthropic.com/research/demystifying-evals-for-ai-agents) & [Trajectory vs. Outcome Evals](https://reinforcedlabs.ai/research/agent-trajectory-evals) | Grade deterministic outcomes (actual computed values/state diffs) first and trajectories only for explicit process rules. Never trust self-report. Measure both `pass@k` (capability) and `pass^k` (reliability) across isolated trials. |

---

## 2. Adversarial Findings

### P0 — Critical Security & Correctness Flaws

#### P0-1. Unrestricted SSRF and Indirect Prompt Injection in `web_fetch`
- **Location**: `internal/tools/webfetch.go:46-109`, `internal/adkagent/tools.go:75-84`, `internal/mcpserver/server.go:81-91`
- **Adversarial Scenario**:
  1. **SSRF**: An attacker (or prompt-injected page) supplies `http://127.0.0.1:8080/api/...`, `http://169.254.169.254/latest/meta-data/`, or an attacker-controlled `https://` URL that returns `302 Found -> http://127.0.0.1:...`. `WebFetch` checks only `parsed.Scheme` (`http`/`https`) and non-empty `Host` (`webfetch.go:55`), uses default `http.Client` redirect following (`webfetch.go:59-61`), and performs zero DNS/IP validation at dial time.
  2. **Indirect Prompt Injection**: `WebFetch` strips HTML tags with regexes and returns raw page text directly into the LLM context without untrusted-content boundaries. Because the same agent has `run_markov_go` and `traverse_math_graph` (arbitrary Cypher), a poisoned webpage can steer tool calls, exfiltrate graph knowledge into follow-up `web_fetch` query strings (`https://attacker.tld/?leak=...`), or induce deceptive output.
  3. **Minor perf/schema bugs in the same file**: `WebFetchInput` omits `jsonschema` struct tags (`webfetch.go:29-33`), and `extractCleanText` compiles 11 `regexp.MustCompile` patterns inside a per-call loop (`webfetch.go:141-143`).
- **Violated Standard**: OWASP MCP Security Cheat Sheet §5 (SSRF & untrusted tool I/O), OpenAI prompt-injection blast-radius containment.
- **Suggested Action**:
  - Either **remove `web_fetch` from the default local oracle toolset** (keeping `markov-oracle` strictly local/air-gapped) OR put it behind an explicit opt-in flag (`--enable-web-fetch`) with:
    - Domain allowlist (e.g., `github.com`, `pkg.go.dev`, `arxiv.org`, `jstor.org`, `doi.org`) or explicit operator confirmation.
    - Custom `net.Dialer.Control` verifying every resolved IP is global unicast (blocking loopback, RFC1918, link-local `169.254.0.0/16`, CGNAT, IPv6 ULA/link-local) on initial request **and** every redirect (`CheckRedirect`).
    - Explicit untrusted-data framing in the tool output/prompt so fetched content cannot override system instructions.
    - Precompiled block-tag regexes and `jsonschema` struct tags.

#### P0-2. Cypher Injection and Node-ID Mismatch in `selfimprove.generateEntityCypher`
- **Location**: `internal/selfimprove/optimize.go:340-353`, `internal/tools/execute.go:110-116`, `.agents/issues/0004-cli-prompt-and-train-improve.md:36`
- **Adversarial Scenario**:
  1. `generateEntityCypher` interpolates `fromURN` and `toURN` directly into single-quoted Cypher string literals:
     ```go
     fmt.Sprintf("MATCH (a {id: '%s'}), (b {id: '%s'}) MERGE (a)-[r:SEE_ALSO ...]->(b) RETURN count(r);", fromURN, toURN)
     ```
  2. In `RunMarkovGo` (`internal/tools/execute.go:113`), `TouchedURNs` is populated directly from unvalidated LLM input `in.Symbols`. A malicious or prompt-injected symbol string such as `x'}) DETACH DELETE (a) //` injects arbitrary write Cypher into `OptimizationReport.Suggestions[i].Cypher`.
  3. Issue 0004 plans `markov-oracle train-and-improve --apply-cypher`, which would open Relate read-write and execute those strings directly!
  4. Even for benign calls, `RunMarkovGo` records `in.Symbols` (e.g., `"solve.Stationary"`) rather than canonical node URNs (`"urn:markov:sym:solve.Stationary"`), while `TraverseMathGraph` records `out.Operator.ID` (`"urn:markov:sym:..."`). Matching `{id: 'solve.Stationary'}` silently matches **zero nodes** in Relate.
- **Violated Standard**: OWASP MCP Security Cheat Sheet §5 (never interpolate untrusted inputs into queries).
- **Suggested Action**:
  - Replace string-formatted Cypher with **parameterized Cypher** (`$from_id`, `$to_id`) plus strict allowlist validation (`^urn:markov:[a-z0-9:._-]+$`) verified against existing graph nodes before emitting or applying any mutation.
  - Resolve `in.Symbols` to canonical `card.ID` URNs inside `RunMarkovGo` before recording `TouchedURNs`.

#### P0-3. Silent `verified: true` Bypass When `claimed_invariants` and `symbols` Are Empty
- **Location**: `internal/sandbox/runner.go:249-275`, `internal/tools/execute.go:71-90`
- **Adversarial Scenario**:
  - Look at `computeVerified` (`internal/sandbox/runner.go:271-274`):
    ```go
    if len(claimed) > 0 && numericalRan == 0 {
        return false
    }
    return true
    ```
  - If the LLM invokes `run_markov_go` with `symbols: []` and `claimed_invariants: []`, and runs `fmt.Println("answer = 0.5")` without emitting any `MARKOV_WITNESS_BEGIN/END` block, `len(claimed) == 0`, so `run_markov_go` returns **`verified: true` with zero invariants checked and zero witness emitted**.
  - This completely defeats the core neuro-symbolic guarantee in `DefaultInstruction` (`"MUST NOT report a numerical result as verified unless run_markov_go returns verified: true"`) and allows an agent to pass `GradeTrajectory`'s `verified: true` rubric check without proving anything.
- **Suggested Action**:
  - Make `computeVerified` require `numericalRan > 0` unconditionally (or separate `executed_ok: bool` from `verified: bool`, where `verified` is `true` **iff** `exitCode == 0`, zero `SeverityError` violations, witness extracted, `numericalRan > 0`, and zero failing/missing verdicts).
  - Add an adversarial eval case verifying that `run_markov_go` with empty `symbols`/`claimed_invariants` and no witness returns `verified: false`.

#### P0-4. Incomplete Sandbox Isolation (`-mod=mod` Network Access & Missing Resource Caps)
- **Location**: `internal/sandbox/runner.go:108-119`, `internal/sandbox/runner.go:170-189`, `internal/sandbox/runner.go:215-224`
- **Adversarial Scenario**:
  1. `exec.CommandContext(runCtx, "go", "run", "-mod=mod", ".")` uses `-mod=mod` without `GOPROXY=off`. During our own test run, Go silently reached out to the internet (`go: downloading gonum.org/v1/gonum v0.17.0`). A sandboxed execution step should never make outbound network requests.
  2. `minimalEnv()` inherits host `HOME`, `GOPATH`, `GOMODCACHE`, `GOCACHE`, and `TMPDIR`. While `os` / `net` imports are blocked by AST allowlisting, there are no OS-level memory (`RLIMIT_AS`), CPU, or process limits: a buggy or malicious LLM snippet (e.g., `mat.NewDense(100000, 100000, nil)` or infinite goroutine allocation) can OOM the host machine before the 20s timeout fires.
  3. `ValidateImports` parses `main.go` twice (`policy.go:82, 96`), and does not explicitly reject Go compiler directives (`//go:linkname`, `//go:cgo_*`, `//go:embed`) as defense-in-depth (even though `unsafe`/`C`/`embed` imports are currently blocked).
- **Violated Standard**: MCP Local Server Security (process isolation, disable unnecessary network access).
- **Suggested Action**:
  - Set `GOPROXY=off`, `GOSUMDB=off`, `CGO_ENABLED=0` in `minimalEnv()` and use `-mod=readonly` with a pre-copied `go.sum` (or workspace vendor/module cache).
  - Reject `//go:linkname`, `//go:cgo_`, and `//go:embed` comment directives in `ValidateImports`.
  - Add OS memory/file-size limits (`ulimit` / `setrlimit` wrapper or `sandbox-exec` on macOS / container option) and cap matrix dimensions or execution timeout more tightly for interactive turns (e.g., 10s default).

---

### P1 — High-Impact Workflow, Provenance & Math Flaws

#### P1-1. Prompt-Only Workflow Enforcement (Zero ADK Guardrails or Turn Budgets)
- **Location**: `internal/adkagent/agent.go:22-49`, `internal/adkagent/agent.go:88-99`
- **Failure Modes**:
  - Every critical invariant of the agent workflow—calling `traverse_math_graph` first, checking invariants before coding, never using `_Avoid_` anti-terms in prose, never claiming verification without `verified: true`, and bounding retries—lives exclusively in `DefaultInstruction` prose.
  - `llmagent.Config` registers zero `BeforeModelCallbacks`, `AfterModelCallbacks`, `BeforeToolCallbacks`, or `AfterToolCallbacks`, and there is no maximum tool-call/turn limit.
  - If Gemini hits a compile loop in `run_markov_go`, it can burn 15+ turns and tens of thousands of tokens retrying identical mistakes. If it writes `"SteadyState"` or `"HittingTime"` in its final answer, nothing catches or rewrites it.
- **Violated Standard**: Anthropic ("workflows for predictable steps"), Google ADK Callback Patterns (enforce guardrails in code via callbacks/plugins), OpenAI (explicit run exit conditions & layered guardrails).
- **Suggested Action**:
  - Add focused ADK callbacks in `internal/adkagent/callbacks.go`:
    1. `BeforeToolCallback`: Enforce per-turn tool-call budget (e.g., max 12 tool calls, max 4 `run_markov_go` retries per user turn) and optionally warn/block `run_markov_go` if `traverse_math_graph` has not been called in the current turn for non-trivial queries (or track discovered symbols in `ctx.State()`).
    2. `AfterToolCallback`: Automatically attach a concise structured hint when `run_markov_go` fails with `missing_witness` or compile errors, and strip oversized boilerplate before returning to context.
    3. `AfterModelCallback`: Scan final prose for `CONTEXT.md` `_Avoid_` anti-terms and unverified-claim phrases when the last `run_markov_go` returned `verified: false`, appending a deterministic correction or triggering one bounded repair turn.

#### P1-2. Broken Provenance Recording (Session Conflation, Missing Tools, Dead Error Code)
- **Location**: `internal/provenance/store.go:70-74`, `internal/tools/execute.go:92-117`, `internal/tools/invariants.go`, `internal/tools/webfetch.go`
- **Concrete Bugs Found**:
  1. **All sessions collapse into `"default"`**: None of `TraverseMathGraph` or `RunMarkovGo` populate `ToolCallRecord.SessionID`, so `provenance.Store.Record` defaults every call to `"default"`. Even after 100 distinct prompts in `make web` or `eval`, `len(trajectories)` is always `1`—permanently tripping `MinTrajectoriesThreshold = 3` and blending unrelated questions into one corrupted Markov chain.
  2. **Unreachable dead code drops all `run_markov_go` failures**: In `internal/tools/execute.go:92-94`, `if runErr != nil { return out, runErr }` exits **before** `s.provenance.Record(...)` at line 110. Lines 101–108 (`else if runErr != nil { status = provenance.StatusError }`) are unreachable dead code. Every syntax error, disallowed import, timeout, or malformed witness disappears from provenance, creating severe survivorship bias in MFPT estimation.
  3. **`check_invariants` and `web_fetch` are never recorded**: `internal/tools/invariants.go` and `internal/tools/webfetch.go` never call `s.provenance.Record`, even though `internal/selfimprove/optimize.go:272` defines a `"check_invariants"` Markov state. Step 2 of the workflow is invisible to self-improvement.
  4. **Memory leak**: `s.history` is bounded to `maxHistory` (`1000`), but `s.trajectories[sessionID].Calls` grows unboundedly forever (`provenance/store.go:90`).
- **Suggested Action**:
  - Pass a session ID through `context.Context` (`provenance.WithSessionID(ctx, id)`) populated by ADK `tool.Context.SessionID()` and MCP request/session metadata.
  - Record provenance via a single `defer` wrapper across **all** tools (`TraverseMathGraph`, `CheckInvariants`, `RunMarkovGo`, and `WebFetch` if retained), capturing both errors and non-verified runs.
  - Cap per-session and total retained trajectories (and implement Issue 0003's persistent ledger).

#### P1-3. Self-Improvement Math Contradicts `markov` Library and Fabricates Transitions
- **Location**: `internal/selfimprove/optimize.go:71-77`, `151-174`, `205-235`, `281-322`
- **Concrete Mathematical & Engineering Bugs**:
  1. **Hand-rolled matrix inversion instead of `markov`**: `AGENTS.md:31` claims `selfimprove` uses `solve.MFPTToTarget`, yet `internal/selfimprove/optimize.go` does not import `github.com/stephen-mcelhose/markov` at all. It hand-rolls `N.Inverse(IminusQ)` with raw `gonum/mat` (`optimize.go:308`) and silently swallows inversion errors (`if err == nil { report.BaselineMFPT = baseMFPT }` at line 170), returning `BaselineMFPT = 0.0` whenever the empirical chain has a failure cycle!
  2. **Fabricated transitions to success**: Lines 160–162 set `if rowSum == 0 { P.Set(i, targetIdx, 1.0) }`. Any dead-end failure state with zero outgoing edges is falsely assigned a **100% probability of reaching `run:verified` in 1 step**!
  3. **Disconnected optimization metric**: The Markov matrix `P` operates on **tool-stage states** (`traverse:discover`, `run:executed`, `run:verified`), whereas `Suggestions` rank **entity URN co-occurrence pairs** using an arbitrary exponential formula `baseMFPT * (1 - exp(-count * 0.15))` (`optimize.go:207`)—not `solve.MFPTDelta`—and never measure whether a `[:SEE_ALSO]` edge actually reduces hops.
  4. **Premature optimization guard doesn't guard**: When `len(trajectories) < MinTrajectoriesThreshold`, `PrematureOptProtected = true` only adds a warning string—it still returns full `Suggestions` with executable `MERGE` Cypher (`optimize.go:71-77, 219-236`), violating Issue 0001.
- **Suggested Action**:
  - Dogfood `github.com/stephen-mcelhose/markov` (`infer.Estimator` with Dirichlet prior for smoothing, `solve.MFPTToTarget`, `solve.MFPTDelta`) directly inside `internal/selfimprove`!
  - Model failed/abandoned sessions explicitly with an absorbing `run:failed` state (or Dirichlet smoothing), never fabricating a transition to `run:verified`.
  - When `PrematureOptProtected == true` (and raise `MinTrajectoriesThreshold` to $\ge 10$ distinct sessions per Issue 0001), return **empty `Suggestions`** (diagnostics only, zero Cypher mutations).
  - Clarify the state space: either compute `solve.MFPTDelta` on the **entity transition graph** for `[:SEE_ALSO]` recommendations, or on the **tool-stage graph** for workflow guidance—do not mix the two under a synthetic delta formula.

---

### P2 — Medium-Priority Tooling, Context & Evaluation Improvements

#### P2-1. Toolset Overlap, Distracting Tools, and Context Bloat
- **Location**: `internal/adkagent/tools.go`, `internal/mcpserver/server.go`, `internal/tools/traverse.go`, `internal/tools/invariants.go`, `internal/graph/queries.go`
- **Findings**:
  - **Duplicate round-trip**: `traverse_math_graph(intent="symbol_detail")` already returns `precondition`, `throws`, `invariants`, `rules`, and `shape_constraints`—and then `DefaultInstruction` forces an immediate `check_invariants` call that fetches the exact same data a second time!
  - **Context bloat**: A single `symbol_detail` response for `solve.Stationary` emits 9 verbose `ShapeConstraint` objects (SHACL rules for editing `surface.jsonld`, irrelevant to writing user Go code) plus 9 wiki page summaries, consuming thousands of tokens per turn.
  - **Tool sprawl**: Exposing `inspect_self_and_optimize` as a runtime chat tool on every turn adds schema overhead and tempts models to invoke meta-analysis during ordinary math queries. Anthropic's tool-design guidance explicitly recommends keeping runtime tools minimal and distinct.
- **Suggested Action**:
  - Separate **operator/offline maintenance tools** (`inspect_self_and_optimize`) into a dedicated CLI command (`markov-oracle train-and-improve`, Issue 0004) or opt-in debug flag, keeping the runtime math agent focused on 2–3 razor-sharp tools:
    1. `traverse_math_graph` (with optional `include_shapes: bool` defaulting to `false`, and capped `wiki_pages` to top 3 most relevant).
    2. `verify_witness` / `check_invariants` (focused on multi-symbol contract aggregation + standalone witness checking, not mandatory redundant round-trips when `symbol_detail` already ran).
    3. `run_markov_go` (proof-carrying execution with strict `verified` semantics).
  - Fix stale documentation/comments (`README.md`, `adkagent/agent.go:66`, `mcpserver/server.go:32`) that still claim 3 tools while registering 5.

#### P2-2. Evaluation Rigor Gaps (Weak Outcome Grading, No Ground Truth, No `pass^k`)
- **Location**: `internal/eval/harness.go`, `internal/eval/deterministic_test.go`, `evals/live_cases.json`
- **Findings**:
  1. **Weak outcome grading**: `evals/live_cases.json` checks `required_answer_substrings` like `"Stationary"` or `"Lump"` and whether *any* `run_markov_go` call returned `verified: true`. An agent that runs a trivial unrelated 2x2 chain in `run_markov_go` and writes `"Stationary: [0.25, 0.25, 0.25, 0.25]"` passes every rubric check!
  2. **Single-trial only**: `TestEvalLive_GeminiAgent` runs `k=1` trial per case with no `pass@k` vs. `pass^k` reporting, no token/latency budgets, and no persisted JSON transcript artifacts for inspecting failure causes.
  3. **Retrieval eval overfitting**: `TestEval_RetrievalAndGrounding` tests single-token queries (`"lump"`, `"stationary"`, `"Schur"`, `"MFPT"`) rather than natural-language user questions (e.g., `"compress a 1000-state chain without losing steady-state accuracy"`). Multi-word natural-language retrieval quality is currently unmeasured.
- **Suggested Action**:
  - Extend `LiveCase` with `expected_witness_kernel` (or problem-specific ground-truth assertions: e.g., expected $\pi$ within `1e-6`, expected lumped matrix dimensions & values, expected `ErrSingularOperator` diagnosis) and grade the actual `WitnessPayload` emitted by `run_markov_go`, never trusting text self-report alone.
  - Add natural-language retrieval evals (full-sentence queries from `evals/live_cases.json` and Issue 0002's 100-question corpus) to `TestEval_RetrievalAndGrounding` so retrieval ranking gaps surface offline immediately.
  - Add multi-trial runner support (`ORACLE_EVAL_TRIALS=3`) computing both `pass@k` and `pass^k`, tool-call count, wall time, and writing JSONL transcripts to `evals/runs/<timestamp>.jsonl` (gitignored).

#### P2-3. Workspace Hygiene & Issue Cross-Check Risks
- **Location**: `.gitignore`, `.worktrees/`, `AGENTS.md`, `.agents/issues/0001–0004`
- **Findings**:
  - `.worktrees/` exists inside the repository root and is not listed in `.gitignore`. Running `gofmt -l .` or `go test ./...` could scan stale worktrees if they aren't excluded or moved outside the repo.
  - `AGENTS.md` documents CLI commands (`markov-oracle "<prompt>"`, `markov-oracle train-and-improve`) and `solve.MFPTToTarget` usage in `selfimprove` as if already implemented, creating doc/reality drift for future agents reading `AGENTS.md`.
  - **Critical warning for Issue 0004 (`--apply-cypher`)**: Do **not** implement `--apply-cypher` until **P0-2** (parameterized Cypher + URN validation), **P1-2** (real session IDs + all tools/errors recorded), and **P1-3** (real `markov` MFPT math + `PrematureOptProtected` hard block + edge budget/rollback) are completed.

---

## 3. Prioritized Action Plan

### Phase 1 — Immediate Security & Correctness Fixes (P0)
1. **Harden or gate `web_fetch`** (`internal/tools/webfetch.go`): Add host allowlist + dial-time private/loopback/link-local IP blocking + safe redirect policy + precompiled regexes + `jsonschema` tags (or gate behind `--enable-web-fetch`, disabled by default).
2. **Eliminate Cypher injection in `selfimprove`** (`internal/selfimprove/optimize.go`, `internal/tools/execute.go`): Resolve `in.Symbols` to canonical `urn:markov:...` IDs before recording `TouchedURNs`, validate URNs strictly, and emit structured `{from_urn, to_urn, edge_type}` + parameterized Cypher instead of `fmt.Sprintf`.
3. **Close `verified: true` bypass** (`internal/sandbox/runner.go`): Require `numericalRan > 0` for `Verified = true`; add regression test for empty `symbols`/`claimed_invariants`.
4. **Lock down sandbox network & compiler directives** (`internal/sandbox/runner.go`, `internal/sandbox/policy.go`): Add `GOPROXY=off`, `GOSUMDB=off`, `CGO_ENABLED=0`, `-mod=readonly`, and block `//go:linkname` / `//go:cgo_` / `//go:embed` directives.

### Phase 2 — Workflow Guardrails, Provenance & Real `markov` Math (P1)
5. **Add ADK Guardrail Callbacks** (`internal/adkagent/callbacks.go`): Enforce per-turn tool-call/retry budgets (`BeforeToolCallback`), workflow ordering hints, and final-response anti-term / unverified-claim checks (`AfterModelCallback`).
6. **Fix Provenance Recording** (`internal/provenance/store.go`, `internal/tools/*.go`): Thread real `SessionID` via `context.Context`; record **all** tools (`TraverseMathGraph`, `CheckInvariants`, `RunMarkovGo`) via `defer` so errors and non-verified runs are captured; remove unreachable dead code in `execute.go:101-108`.
7. **Rebuild `internal/selfimprove` on `github.com/stephen-mcelhose/markov`**: Replace hand-rolled `gonum` inverse and synthetic `exp(-count*eps)` heuristic with `infer.Estimator` + `solve.MFPTToTarget` + `solve.MFPTDelta`; add explicit absorbing failure state; suppress `Suggestions` completely when `PrematureOptProtected == true` ($N < 10$).

### Phase 3 — Tool Tightening, Evals & Hygiene (P2)
8. **Slim down runtime tool surface & payloads**: Move `inspect_self_and_optimize` to offline CLI (Issue 0004); add `include_shapes` toggle (default `false`) and wiki cap on `symbol_detail`; eliminate forced double-fetch between `symbol_detail` and `check_invariants`.
9. **Upgrade Evals (`internal/eval`, `evals/`)**: Add ground-truth numerical assertions on extracted `WitnessPayload`s, natural-language multi-word retrieval evals, `pass@k` / `pass^k` multi-trial reporting, and JSONL transcript capture before scaling to the 100-question corpus (Issue 0002).
10. **Clean up `.gitignore` and docs**: Add `.worktrees/` (or move worktrees outside the repo), and align `AGENTS.md`, `README.md`, and Go doc comments with implemented capabilities.

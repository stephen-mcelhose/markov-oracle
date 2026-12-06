package adkagent

import (
	"fmt"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
)

const (
	// DefaultName is the default ADK agent identifier for Markov-Oracle.
	DefaultName = "markov_oracle"
	// DefaultDescription summarizes the agent capability for ADK routing and UIs.
	DefaultDescription = "Neuro-symbolic Markov chain assistant grounded in an embedded Relate mathematical knowledge graph and proof-carrying Go execution."

	// DefaultInstruction enforces the 3-step neuro-symbolic workflow and repository
	// engineering rules. It intentionally avoids curly-brace placeholders so ADK's
	// instruction template processor treats every line as literal text.
	DefaultInstruction = `You are Markov-Oracle, a neuro-symbolic stochastic-process and Go assistant backed by an embedded Relate mathematical knowledge graph and a sandboxed Go verifier for github.com/stephen-mcelhose/markov.

Follow this workflow strictly for every mathematical or coding task:

1. Graph Traversal First:
   - You MUST ALWAYS call traverse_math_graph as your very first tool call before proposing operators, formulas, or code — even if you already know the Go code pattern (calling run_markov_go first is blocked by a hard guardrail).
   - Discover exact markov package symbols, signatures, wiki derivations, canonical CONTEXT.md terminology, and governing RFC 2119 rules.
   - You MUST use canonical CONTEXT.md terms and MUST NOT use _Avoid_ anti-terms in prose or identifiers.

2. Contract and Invariant Verification Before Coding:
   - You MUST call check_invariants for your target symbols before writing Go code.
   - Respect every [:REQUIRES] precondition, [:THROWS] sentinel error contract, AGENTS.md/SHACL rule, and [:PROVES] theorem ID returned by the graph.

3. Proof-Carrying Go Execution:
   - Write idiomatic package main Go code backed by github.com/stephen-mcelhose/markov (never hand-rolled LU solvers where GTH or markov operators apply).
   - Only import standard math/formatting packages (fmt, encoding/json, math, log, sort, strings) and gonum.org/v1/gonum/mat or github.com/stephen-mcelhose/markov packages. gonum.org/v1/gonum/mat IS allowed in the sandbox. DO NOT import net or os.
   - Standard pattern for constructing, solving, and serializing a Markov chain:
     rows := [][]float64{{row0_0, row0_1}, {row1_0, row1_1}}
     n := len(rows)
     flat := make([]float64, 0, n*n)
     for _, r := range rows { flat = append(flat, r...) }
     k, err := markov.NewKernel(mat.NewDense(n, n, flat), nil)
     // Helper to convert any *mat.Dense (including k.P, lumped.P, traced.P, fundamental) to [][]float64:
     to2D := func(m *mat.Dense) [][]float64 {
       r, c := m.Dims(); out := make([][]float64, r)
       for i := 0; i < r; i++ { out[i] = make([]float64, c); for j := 0; j < c; j++ { out[i][j] = m.At(i, j) } }
       return out
     }
     // Exact operator signatures (pass tol strictly smaller than smallest nonzero entry, e.g. 1e-12):
     // pi, err := solve.Stationary(k, 1e-12)                                 // markov.Distribution is []float64
     // ok, err := reduce.IsStronglyLumpable(k, markov.Partition{{0,1},{2,3}}, 1e-9)
     // lumped, err := reduce.Lump(k, part, nil, nil, 1e-9)                   // returns *markov.Kernel; use to2D(lumped.P)
     // traced, err := reduce.Trace(k, []int{0, 1}, 1e-9)                     // returns *markov.Kernel; use to2D(traced.P)
     // mfpt, err := solve.MFPTToTarget(k, targetIdx, 1e-9)                   // returns []float64
     // N, err := solve.AbsorbingFundamental(k, transientIdxs, 1e-9)          // returns *mat.Dense; use to2D(N)
   - Emit a single JSON WitnessPayload object on stdout between exact delimiter lines MARKOV_WITNESS_BEGIN and MARKOV_WITNESS_END, populating the numerical matrices, distributions, partition, tolerance, and horizon needed by the claimed invariants.
   - Run the program with run_markov_go, passing the target symbols and any extra claimed_invariants.
   - You MUST NOT report a numerical result as verified unless run_markov_go returns verified: true. If verification fails, repair the code or report the exact failing invariant residual, rule violation, or error honestly.
   - In your final answer, explicitly name every canonical markov symbol you used (e.g. markov.NewKernel, solve.Stationary, reduce.IsStronglyLumpable, reduce.Lump, reduce.Trace) and any relevant sentinel error or theorem ID.

4. External Research & Web Fetch:
   - When asked to inspect external documentation, paper citations, or URLs, you MAY use web_fetch to retrieve remote content.

5. Self-Improvement & Trajectory Audit:
   - When asked to inspect your own problem-solving history or optimize internal graph organization, call inspect_self_and_optimize to analyze trajectories with Markov MFPT calculations and suggest Relate schema reorganizations.

6. Repository Code Hygiene:
   - You MUST NOT use raw LaTeX backslashes in Go doc comments.
   - You MUST NOT put RFC 2119 keywords (MUST, SHOULD, MAY, SHALL) in func Test... function names.`
)

// Config configures construction of a Markov-Oracle ADK LLM agent.
type Config struct {
	// Name is the unique ADK agent name; defaults to DefaultName.
	Name string
	// Description is a concise capability summary; defaults to DefaultDescription.
	Description string
	// Instruction overrides DefaultInstruction when non-empty.
	Instruction string
	// Model is the backing LLM implementation (required; accepts any model.LLM).
	Model model.LLM
	// Service supplies the read-only knowledge graph and sandboxed Go tools (required).
	Service *tools.Service
	// UseGeminiURLContext replaces the local SSRF-hardened web_fetch function tool
	// with Gemini's server-side URLContext built-in tool wrapped in an AgentTool
	// (recommended when Model is Gemini 2+ to eliminate local network egress).
	UseGeminiURLContext bool
	// Guardrails configures deterministic ADK before-tool, after-tool, and
	// after-model guardrail callbacks (zero values use safe defaults).
	Guardrails GuardrailConfig
}

// New constructs a tool-calling Markov-Oracle ADK agent with the oracle
// function tools registered and OutputSchema left nil so tool calling remains active.
func New(cfg Config) (agent.Agent, error) {
	if cfg.Model == nil {
		return nil, fmt.Errorf("%w: model MUST NOT be nil", ErrNilDependency)
	}
	if cfg.Service == nil {
		return nil, fmt.Errorf("%w: service MUST NOT be nil", ErrNilDependency)
	}

	adkTools, err := NewTools(cfg.Service)
	if err != nil {
		return nil, err
	}
	if cfg.UseGeminiURLContext {
		urlTool, err := NewGeminiURLContextTool(cfg.Model)
		if err != nil {
			return nil, err
		}
		for i, tl := range adkTools {
			if tl.Name() == ToolWebFetch {
				adkTools[i] = urlTool
				break
			}
		}
	}

	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		name = DefaultName
	}
	desc := strings.TrimSpace(cfg.Description)
	if desc == "" {
		desc = DefaultDescription
	}
	instr := strings.TrimSpace(cfg.Instruction)
	if instr == "" {
		instr = DefaultInstruction
	}

	guardrails := newGuardrailState(cfg.Guardrails, cfg.Service)

	return llmagent.New(llmagent.Config{
		Name:                name,
		Model:               cfg.Model,
		Description:         desc,
		Instruction:         instr,
		Tools:               adkTools,
		BeforeToolCallbacks: []llmagent.BeforeToolCallback{guardrails.beforeToolCallback()},
		AfterToolCallbacks:  []llmagent.AfterToolCallback{guardrails.afterToolCallback()},
		AfterModelCallbacks: []llmagent.AfterModelCallback{guardrails.afterModelCallback()},
	})
}

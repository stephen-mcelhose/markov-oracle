package adkagent

import (
	"errors"
	"fmt"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
)

const (
	// ToolTraverseMathGraph is the ADK tool name for read-only knowledge graph traversal.
	ToolTraverseMathGraph = "traverse_math_graph"
	// ToolCheckInvariants is the ADK tool name for contract and invariant verification.
	ToolCheckInvariants = "check_invariants"
	// ToolRunMarkovGo is the ADK tool name for sandboxed markov Go execution and witness verification.
	ToolRunMarkovGo = "run_markov_go"
	// ToolWebFetch is the ADK tool name for fetching external web pages and documentation.
	ToolWebFetch = "web_fetch"
	// ToolInspectSelfAndOptimize is the ADK tool name for self-referential log audit and graph restructuring.
	ToolInspectSelfAndOptimize = "inspect_self_and_optimize"
)

// ErrNilDependency reports a missing required dependency passed to an adkagent constructor.
var ErrNilDependency = errors.New("adkagent: nil dependency")

// NewTools wraps the four core neuro-symbolic oracle operations exposed by svc
// as Google ADK function tools with schemas inferred from internal/tools DTOs.
func NewTools(svc *tools.Service) ([]tool.Tool, error) {
	if svc == nil {
		return nil, fmt.Errorf("%w: service MUST NOT be nil", ErrNilDependency)
	}

	traverseTool, err := functiontool.New(functiontool.Config{
		Name: ToolTraverseMathGraph,
		Description: "Step 1 of the neuro-symbolic workflow: query the embedded read-only Relate mathematical knowledge graph. " +
			"Supports intents discover (operators plus wiki/glossary hits), symbol_detail (exact Go signature, preconditions, sentinel errors, invariants, rules), " +
			"wiki (derivations and canonical CONTEXT.md terminology), rules (AGENTS.md and SHACL constraints), and cypher (read-only Cypher). " +
			"Always call this first to discover canonical markov operators and terminology.",
	}, func(ctx tool.Context, in tools.TraverseInput) (tools.TraverseOutput, error) {
		return svc.TraverseMathGraph(provenance.WithSessionID(ctx, ctx.SessionID()), in)
	})
	if err != nil {
		return nil, fmt.Errorf("adkagent: build %s tool: %w", ToolTraverseMathGraph, err)
	}

	invariantsTool, err := functiontool.New(functiontool.Config{
		Name: ToolCheckInvariants,
		Description: "Step 2 of the neuro-symbolic workflow: inspect [:REQUIRES] preconditions, [:THROWS] sentinel errors, " +
			"governing AGENTS.md/SHACL rules, and [:PROVES] theorem IDs for target markov symbols before writing code. " +
			"Optionally evaluates numerical invariants against a supplied witness payload.",
	}, func(ctx tool.Context, in tools.CheckInvariantsInput) (tools.CheckInvariantsOutput, error) {
		return svc.CheckInvariants(provenance.WithSessionID(ctx, ctx.SessionID()), in)
	})
	if err != nil {
		return nil, fmt.Errorf("adkagent: build %s tool: %w", ToolCheckInvariants, err)
	}

	runTool, err := functiontool.New(functiontool.Config{
		Name: ToolRunMarkovGo,
		Description: "Step 3 of the neuro-symbolic workflow: compile, lint, and execute allowlisted package main Go code " +
			"against the local github.com/stephen-mcelhose/markov module in an isolated sandbox. " +
			"Pass target symbols and any extra claimed_invariants, and print a JSON WitnessPayload between " +
			"MARKOV_WITNESS_BEGIN and MARKOV_WITNESS_END lines on stdout " +
			"(supported JSON fields: tol, kernel, lumped_kernel, traced_kernel, double_traced_kernel, direct_traced_kernel, " +
			"stationary, lumped_stationary, distribution, partition, indicator, distributor, fundamental, transient_submatrix, horizon, claimed_invariants). " +
			"Returns exit_code, stdout, stderr, rule_violations, invariant verdicts, and verified (true only when execution, linting, and numerical checks pass).",
	}, func(ctx tool.Context, in tools.RunMarkovGoInput) (tools.RunMarkovGoOutput, error) {
		return svc.RunMarkovGo(provenance.WithSessionID(ctx, ctx.SessionID()), in)
	})
	if err != nil {
		return nil, fmt.Errorf("adkagent: build %s tool: %w", ToolRunMarkovGo, err)
	}

	webFetchTool, err := functiontool.New(functiontool.Config{
		Name: ToolWebFetch,
		Description: "Fetch and read an external web page or documentation URL over HTTP/HTTPS. " +
			"Returns sanitized text content, title, and HTTP status code.",
	}, func(ctx tool.Context, in tools.WebFetchInput) (tools.WebFetchOutput, error) {
		return svc.WebFetch(provenance.WithSessionID(ctx, ctx.SessionID()), in)
	})
	if err != nil {
		return nil, fmt.Errorf("adkagent: build %s tool: %w", ToolWebFetch, err)
	}

	inspectTool, err := functiontool.New(functiontool.Config{
		Name: ToolInspectSelfAndOptimize,
		Description: "Step 4 (Self-Improvement): inspect execution history and tool-call provenance, " +
			"model problem-solving trajectory sequences as a stochastic Markov chain, compute Mean First-Passage Time (MFPT) " +
			"to verified solutions, and recommend concrete Cypher graph reorganizations (shortcuts/SEE_ALSO edges) " +
			"to minimize cognitive hops while guarding against premature optimization.",
	}, func(ctx tool.Context, in tools.InspectSelfInput) (tools.InspectSelfOutput, error) {
		return svc.InspectSelfAndOptimize(provenance.WithSessionID(ctx, ctx.SessionID()), in)
	})
	if err != nil {
		return nil, fmt.Errorf("adkagent: build %s tool: %w", ToolInspectSelfAndOptimize, err)
	}

	return []tool.Tool{traverseTool, invariantsTool, runTool, webFetchTool, inspectTool}, nil
}

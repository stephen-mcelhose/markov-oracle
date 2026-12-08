package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
)

const (
	// ServerName identifies this server in the MCP initialize handshake.
	ServerName = "markov-oracle"
	// ServerVersion reports the server implementation version to MCP clients.
	ServerVersion = "v0.1.0"

	// ToolTraverseMathGraph is the MCP tool name for knowledge graph traversal.
	ToolTraverseMathGraph = "traverse_math_graph"
	// ToolCheckInvariants is the MCP tool name for contract and witness checking.
	ToolCheckInvariants = "check_invariants"
	// ToolRunMarkovGo is the MCP tool name for sandboxed markov Go execution.
	ToolRunMarkovGo = "run_markov_go"
	// ToolWebFetch is the MCP tool name for web page retrieval.
	ToolWebFetch = "web_fetch"
	// ToolInspectSelfAndOptimize is the MCP tool name for self-improvement and graph restructuring.
	ToolInspectSelfAndOptimize = "inspect_self_and_optimize"
)

// ErrNilService reports a nil *tools.Service passed to New or RunStdio.
var ErrNilService = errors.New("mcpserver: service MUST NOT be nil")

// New builds an MCP server exposing the five oracle tools over svc using
// the shared internal/tools DTOs.
func New(svc *tools.Service) (*mcp.Server, error) {
	if svc == nil {
		return nil, ErrNilService
	}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    ServerName,
		Version: ServerVersion,
	}, nil)
	registerTools(server, svc)
	return server, nil
}

func registerTools(server *mcp.Server, svc *tools.Service) {
	mcp.AddTool(server, &mcp.Tool{
		Name: ToolTraverseMathGraph,
		Description: "Traverse the read-only markov knowledge graph: discover operators and wiki pages, " +
			"fetch full symbol contracts, search wiki derivations, list governing RFC 2119 rules and SHACL constraints, " +
			"or execute read-only Cypher.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in tools.TraverseInput) (*mcp.CallToolResult, tools.TraverseOutput, error) {
		out, err := svc.TraverseMathGraph(withMCPSession(ctx, req), in)
		if err != nil {
			return nil, tools.TraverseOutput{}, err
		}
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: ToolCheckInvariants,
		Description: "Resolve operator preconditions, sentinel errors, PROVES invariants, and governing rules or SHACL constraints, " +
			"and optionally evaluate numerical invariants against a supplied witness payload.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in tools.CheckInvariantsInput) (*mcp.CallToolResult, tools.CheckInvariantsOutput, error) {
		out, err := svc.CheckInvariants(withMCPSession(ctx, req), in)
		if err != nil {
			return nil, tools.CheckInvariantsOutput{}, err
		}
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: ToolRunMarkovGo,
		Description: "Validate imports, lint repository rules, compile and execute a Go main snippet against the local markov module, " +
			"and verify emitted MARKOV_WITNESS_BEGIN/END numerical witnesses against PROVES invariants.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in tools.RunMarkovGoInput) (*mcp.CallToolResult, tools.RunMarkovGoOutput, error) {
		out, err := svc.RunMarkovGo(withMCPSession(ctx, req), in)
		if err != nil {
			return nil, tools.RunMarkovGoOutput{}, err
		}
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: ToolWebFetch,
		Description: "Fetch and read a public external web page or documentation URL over HTTP/HTTPS, " +
			"returning sanitized untrusted-framed text content, title, and HTTP status code.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in tools.WebFetchInput) (*mcp.CallToolResult, tools.WebFetchOutput, error) {
		out, err := svc.WebFetch(withMCPSession(ctx, req), in)
		if err != nil {
			return nil, tools.WebFetchOutput{}, err
		}
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: ToolInspectSelfAndOptimize,
		Description: "Inspect execution history and tool-call provenance, model trajectories as a stochastic Markov chain, " +
			"compute Mean First-Passage Time (MFPT) to verified answers, and recommend Relate graph reorganizations (shortcuts/SEE_ALSO edges) " +
			"to minimize cognitive hops while guarding against premature optimization.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in tools.InspectSelfInput) (*mcp.CallToolResult, tools.InspectSelfOutput, error) {
		out, err := svc.InspectSelfAndOptimize(withMCPSession(ctx, req), in)
		if err != nil {
			return nil, tools.InspectSelfOutput{}, err
		}
		return nil, out, nil
	})
}

func withMCPSession(ctx context.Context, req *mcp.CallToolRequest) context.Context {
	if req != nil && req.Session != nil {
		if sid := strings.TrimSpace(req.Session.ID()); sid != "" {
			return provenance.WithSessionID(ctx, sid)
		}
	}
	return provenance.WithSessionID(ctx, "mcp-stdio")
}

// RunStdio builds the MCP server for svc and serves JSON-RPC over stdio until
// the client disconnects or ctx is canceled.
func RunStdio(ctx context.Context, svc *tools.Service) error {
	server, err := New(svc)
	if err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return server.Run(ctx, &mcp.StdioTransport{})
}

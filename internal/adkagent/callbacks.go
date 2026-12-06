package adkagent

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
	"google.golang.org/genai"
)

const (
	// DefaultMaxToolCalls caps total tool invocations per agent invocation.
	DefaultMaxToolCalls = 12
	// DefaultMaxRunRetries caps sandbox run_markov_go attempts per invocation.
	DefaultMaxRunRetries = 4
	// DefaultMaxTraverseCalls caps traverse_math_graph calls per invocation to prevent search loops.
	DefaultMaxTraverseCalls = 4
)

// GuardrailConfig tunes deterministic ADK callbacks enforced around tool and
// model execution.
type GuardrailConfig struct {
	// MaxToolCalls caps total tool calls per invocation (<= 0 uses DefaultMaxToolCalls).
	MaxToolCalls int
	// MaxRunRetries caps run_markov_go calls per invocation (<= 0 uses DefaultMaxRunRetries).
	MaxRunRetries int
	// MaxTraverseCalls caps traverse_math_graph calls per invocation (<= 0 uses DefaultMaxTraverseCalls).
	MaxTraverseCalls int
	// RequireTraverseBeforeRun blocks run_markov_go until traverse_math_graph has
	// executed at least once in the current invocation.
	RequireTraverseBeforeRun bool
}

type invocationTracker struct {
	totalCalls      int
	runCalls        int
	traverseCalls   int
	traversed       bool
	runAttempted    bool
	lastRunVerified bool
}

type guardrailState struct {
	cfg       GuardrailConfig
	svc       *tools.Service
	mu        sync.Mutex
	byInvID   map[string]*invocationTracker
	invOrder  []string
	antiOnce  sync.Once
	antiTerms []string
}

func newGuardrailState(cfg GuardrailConfig, svc *tools.Service) *guardrailState {
	if cfg.MaxToolCalls <= 0 {
		cfg.MaxToolCalls = DefaultMaxToolCalls
	}
	if cfg.MaxRunRetries <= 0 {
		cfg.MaxRunRetries = DefaultMaxRunRetries
	}
	if cfg.MaxTraverseCalls <= 0 {
		cfg.MaxTraverseCalls = DefaultMaxTraverseCalls
	}
	return &guardrailState{
		cfg:     cfg,
		svc:     svc,
		byInvID: make(map[string]*invocationTracker),
	}
}

func (g *guardrailState) tracker(invocationID string) *invocationTracker {
	id := strings.TrimSpace(invocationID)
	if id == "" {
		id = "default"
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	if tr, ok := g.byInvID[id]; ok {
		return tr
	}
	if len(g.invOrder) >= 256 {
		evict := g.invOrder[0]
		g.invOrder = g.invOrder[1:]
		delete(g.byInvID, evict)
	}
	tr := &invocationTracker{}
	g.byInvID[id] = tr
	g.invOrder = append(g.invOrder, id)
	return tr
}

func (g *guardrailState) loadAntiTerms() []string {
	g.antiOnce.Do(func() {
		if g.svc == nil {
			return
		}
		terms, err := g.svc.AllAntiTerms()
		if err != nil {
			return
		}
		for _, t := range terms {
			if trimmed := strings.TrimSpace(t); trimmed != "" {
				g.antiTerms = append(g.antiTerms, trimmed)
			}
		}
	})
	return g.antiTerms
}

// beforeToolCallback enforces per-invocation tool budgets, run_markov_go retry
// limits, and optional traverse-before-run ordering deterministically in code.
func (g *guardrailState) beforeToolCallback() llmagent.BeforeToolCallback {
	return func(ctx tool.Context, tl tool.Tool, _ map[string]any) (map[string]any, error) {
		tr := g.tracker(ctx.InvocationID())

		g.mu.Lock()
		defer g.mu.Unlock()

		if tr.totalCalls >= g.cfg.MaxToolCalls {
			return map[string]any{
				"error": fmt.Sprintf(
					"guardrail: exceeded max tool calls (%d) for this turn; stop calling tools and present your best verified findings honestly",
					g.cfg.MaxToolCalls,
				),
			}, nil
		}

		if tr.lastRunVerified {
			return map[string]any{
				"error": "guardrail: code execution already verified (verified: true); stop calling tools and present your final answer immediately",
			}, nil
		}

		toolName := ""
		if tl != nil {
			toolName = tl.Name()
		}

		if toolName == ToolTraverseMathGraph {
			if tr.traverseCalls >= g.cfg.MaxTraverseCalls {
				return map[string]any{
					"error": fmt.Sprintf(
						"guardrail: exceeded max traverse_math_graph calls (%d) for this turn; proceed directly to check_invariants or run_markov_go with the symbols already discovered",
						g.cfg.MaxTraverseCalls,
					),
				}, nil
			}
			tr.traverseCalls++
		}

		if toolName == ToolRunMarkovGo {
			if g.cfg.RequireTraverseBeforeRun && !tr.traversed {
				return map[string]any{
					"error": "guardrail: you MUST call traverse_math_graph before run_markov_go to ground symbols, preconditions, and invariants",
				}, nil
			}
			if tr.runCalls >= g.cfg.MaxRunRetries {
				return map[string]any{
					"error": fmt.Sprintf(
						"guardrail: exceeded max run_markov_go attempts (%d) for this turn; stop retrying and report the exact failure honestly",
						g.cfg.MaxRunRetries,
					),
				}, nil
			}
			tr.runCalls++
		}

		tr.totalCalls++
		return nil, nil
	}
}

// afterToolCallback tracks traversal completion and verification verdicts for
// downstream beforeTool and afterModel guardrails.
func (g *guardrailState) afterToolCallback() llmagent.AfterToolCallback {
	return func(ctx tool.Context, tl tool.Tool, _ map[string]any, result map[string]any, err error) (map[string]any, error) {
		if tl == nil {
			return nil, nil
		}
		tr := g.tracker(ctx.InvocationID())

		g.mu.Lock()
		defer g.mu.Unlock()

		switch tl.Name() {
		case ToolTraverseMathGraph:
			if err == nil {
				tr.traversed = true
			}
		case ToolRunMarkovGo:
			tr.runAttempted = true
			verified := false
			if err == nil && result != nil {
				if v, ok := result["verified"].(bool); ok {
					verified = v
				}
			}
			tr.lastRunVerified = verified
		}
		return nil, nil
	}
}

var rePositiveVerifyClaim = regexp.MustCompile(`(?i)\b(verified|numerically verified|passed all invariants|proof verified)\b`)

// afterModelCallback inspects final natural-language responses for avoided
// CONTEXT.md anti-terms and contradictory verification claims.
func (g *guardrailState) afterModelCallback() llmagent.AfterModelCallback {
	return func(ctx agent.CallbackContext, resp *model.LLMResponse, respErr error) (*model.LLMResponse, error) {
		if respErr != nil || resp == nil || resp.Content == nil {
			return nil, nil
		}

		// Only inspect final text turns (skip intermediate tool-call turns).
		var textParts []string
		for _, p := range resp.Content.Parts {
			if p == nil {
				continue
			}
			if p.FunctionCall != nil {
				return nil, nil
			}
			if p.Text != "" {
				textParts = append(textParts, p.Text)
			}
		}
		if len(textParts) == 0 {
			return nil, nil
		}

		fullText := strings.Join(textParts, "\n")
		var notices []string

		if found := findWholeWordTerms(fullText, g.loadAntiTerms()); len(found) > 0 {
			notices = append(notices, fmt.Sprintf(
				"Avoided CONTEXT.md term(s) detected in response: %s (prefer canonical markov terminology).",
				strings.Join(found, ", "),
			))
		}

		tr := g.tracker(ctx.InvocationID())
		g.mu.Lock()
		unverifiedRun := tr.runAttempted && !tr.lastRunVerified
		g.mu.Unlock()

		if unverifiedRun && rePositiveVerifyClaim.MatchString(fullText) && !strings.Contains(strings.ToLower(fullText), "not verified") && !strings.Contains(strings.ToLower(fullText), "unverified") {
			notices = append(notices, "The last run_markov_go execution did NOT return verified=true; treat numerical claims above as unverified.")
		}

		if len(notices) == 0 {
			return nil, nil
		}

		updated := *resp
		updatedContent := *resp.Content
		updatedContent.Parts = append([]*genai.Part(nil), resp.Content.Parts...)
		updatedContent.Parts = append(updatedContent.Parts, genai.NewPartFromText(
			"\n\n[Guardrail Notice: "+strings.Join(notices, " ")+"]",
		))
		updated.Content = &updatedContent
		return &updated, nil
	}
}

func findWholeWordTerms(text string, terms []string) []string {
	var found []string
	seen := make(map[string]struct{})
	for _, term := range terms {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(term) + `\b`)
		if re.FindStringIndex(text) != nil {
			if _, dup := seen[term]; !dup {
				seen[term] = struct{}{}
				found = append(found, term)
			}
		}
	}
	return found
}

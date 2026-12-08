package tools

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
)

// InspectSelfInput defines parameters for analyzing tool execution history and suggesting graph optimizations.
type InspectSelfInput struct {
	// TargetState is the goal state to minimize MFPT toward (defaults to "run:verified").
	TargetState string `json:"target_state,omitempty" jsonschema:"Target goal state to minimize Mean First-Passage Time toward; defaults to run:verified."`
	// TopK is the maximum number of structural graph reorganization suggestions to return (default 5).
	TopK int `json:"top_k,omitempty" jsonschema:"Maximum number of structural graph reorganization recommendations to return; defaults to 5."`
}

// InspectSelfOutput carries stochastic trajectory analysis, baseline MFPT, and graph reorganization proposals.
type InspectSelfOutput struct {
	Report *selfimprove.OptimizationReport `json:"report"`
}

// InspectSelfAndOptimize audits the agent's recent tool execution provenance, models the trajectory
// as a Markov transition kernel, computes expected Mean First-Passage Time (MFPT) to verified answers,
// and suggests Relate graph reorganizations (e.g. shortcut edges) that reduce reasoning hops while
// guarding against premature optimization on small sample sizes.
//
// Intentionally does not record itself in s.provenance so meta-inspection calls
// do not introduce self-referential transitions into the modeled Markov state space.
func (s *Service) InspectSelfAndOptimize(ctx context.Context, in InspectSelfInput) (InspectSelfOutput, error) {
	ctx = effectiveContext(ctx)
	if err := ctx.Err(); err != nil {
		return InspectSelfOutput{}, err
	}

	trajectories := s.provenance.Trajectories()
	report, err := selfimprove.AnalyzeTrajectories(trajectories, in.TargetState, in.TopK)
	if err != nil {
		return InspectSelfOutput{}, fmt.Errorf("tools: self-optimization analysis: %w", err)
	}

	return InspectSelfOutput{
		Report: report,
	}, nil
}

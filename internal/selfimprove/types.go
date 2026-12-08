package selfimprove

import "math"

// ExistingShortcut describes an optimizer-managed [:SEE_ALSO] edge already
// present in the knowledge graph so decayed shortcuts can be proposed for pruning.
type ExistingShortcut struct {
	FromEntity string  `json:"from_entity"`
	ToEntity   string  `json:"to_entity"`
	Weight     float64 `json:"weight"`
}

// AnalyzeOptions configures sample-size gates, statistical confidence bounds,
// Dirichlet regularization, and graph sparsity budgets for AnalyzeTrajectoriesWithOptions.
type AnalyzeOptions struct {
	TargetState         string
	TopK                int
	MinTrajectories     int
	DirichletPrior      float64
	MinMFPTDelta        float64
	MaxRelVariance      float64
	MaxShortcutsPerNode int
	ExistingShortcuts   []ExistingShortcut
}

// DefaultAnalyzeOptions returns the baseline options used by AnalyzeTrajectories.
func DefaultAnalyzeOptions() AnalyzeOptions {
	return AnalyzeOptions{
		TargetState:         DefaultTargetState,
		TopK:                5,
		MinTrajectories:     MinTrajectoriesThreshold,
		DirichletPrior:      dirichletPrior,
		MinMFPTDelta:        1e-6,
		MaxRelVariance:      0, // disabled unless positive
		MaxShortcutsPerNode: 2,
	}
}

// StrictAnalyzeOptions returns production guardrails matching Issue 0001:
// N_min >= 10 distinct trajectories, minimum MFPT delta, jackknife relative
// variance tolerance, and per-node shortcut budget.
func StrictAnalyzeOptions() AnalyzeOptions {
	return AnalyzeOptions{
		TargetState:         DefaultTargetState,
		TopK:                5,
		MinTrajectories:     StrictMinTrajectoriesThreshold,
		DirichletPrior:      dirichletPrior,
		MinMFPTDelta:        0.02,
		MaxRelVariance:      0.50,
		MaxShortcutsPerNode: 2,
	}
}

// ImprovementStrategy classifies the category of an optimization recommendation.
type ImprovementStrategy string

const (
	// StrategySuggestTool proposes new or modified tools to eliminate repeated failure modes.
	StrategySuggestTool ImprovementStrategy = "suggest_tool"
	// StrategySuggestPrompt proposes system prompt or instruction refinements to prevent syntax/API errors.
	StrategySuggestPrompt ImprovementStrategy = "suggest_prompt"
	// StrategySuggestWorkflow proposes tool call sequence reordering backed by tool-stage MFPT perturbations.
	StrategySuggestWorkflow ImprovementStrategy = "suggest_workflow"
	// StrategySuggestGraph proposes Relate knowledge graph shortcut edges backed by entity MFPT perturbations.
	StrategySuggestGraph ImprovementStrategy = "suggest_graph"
)

// Valid reports whether s is one of the four closed ImprovementStrategy values.
func (s ImprovementStrategy) Valid() bool {
	switch s {
	case StrategySuggestTool, StrategySuggestPrompt, StrategySuggestWorkflow, StrategySuggestGraph:
		return true
	default:
		return false
	}
}

// ScoredImprovement represents a ranked recommendation across any of the 4 improvement strategies.
type ScoredImprovement struct {
	Strategy       ImprovementStrategy `json:"strategy"`
	Title          string              `json:"title"`
	Target         string              `json:"target"`
	Score          float64             `json:"score"` // Normalized impact score in [0.0, 1.0]
	ExpectedImpact string              `json:"expected_impact"`
	MFPTDelta      float64             `json:"mfpt_delta,omitempty"`
	Rationale      string              `json:"rationale"`
	Details        map[string]any      `json:"details,omitempty"`
}

// GraphReorganizationSuggestion describes a proposed parameterized modification
// to the Relate knowledge graph backed by markov/solve.MFPTDelta.
type GraphReorganizationSuggestion struct {
	FromEntity       string         `json:"from_entity"`
	ToEntity         string         `json:"to_entity"`
	ProposedEdge     string         `json:"proposed_edge"`
	Cypher           string         `json:"cypher"`
	Params           map[string]any `json:"params"`
	BaselineMFPT     float64        `json:"baseline_mfpt"`
	ProjectedMFPT    float64        `json:"projected_mfpt"`
	MFPTDelta        float64        `json:"mfpt_delta"`
	RelativeVariance float64        `json:"relative_variance,omitempty"`
	SupportCount     int            `json:"support_count,omitempty"`
	Rationale        string         `json:"rationale"`
}

// WorkflowGuidance describes workflow and prompt-level optimizations derived
// from solve.MFPTDelta perturbations on the tool-stage Markov kernel.
type WorkflowGuidance struct {
	Stage     string  `json:"stage"`
	Guidance  string  `json:"guidance"`
	Impact    string  `json:"impact"`
	MFPTDelta float64 `json:"mfpt_delta,omitempty"`
}

// OptimizationReport aggregates stochastic analysis and suggested graph restructuring.
type OptimizationReport struct {
	TrajectoryCount        int                             `json:"trajectory_count"`
	MinTrajectories        int                             `json:"min_trajectories"`
	TotalTransitions       int                             `json:"total_transitions"`
	States                 []string                        `json:"states"`
	TargetState            string                          `json:"target_state"`
	BaselineMFPT           float64                         `json:"baseline_mfpt"`
	EntropyRateBits        float64                         `json:"entropy_rate_bits"`
	Suggestions            []GraphReorganizationSuggestion `json:"suggestions"`
	PruneSuggestions       []GraphReorganizationSuggestion `json:"prune_suggestions,omitempty"`
	WorkflowGuidance       []WorkflowGuidance              `json:"workflow_guidance,omitempty"`
	RankedImprovements     []ScoredImprovement             `json:"ranked_improvements,omitempty"`
	DominantStrategy       ImprovementStrategy             `json:"dominant_strategy,omitempty"`
	StrategyBreakdown      map[string]int                  `json:"strategy_breakdown,omitempty"`
	PrematureOptProtected  bool                            `json:"premature_opt_protected"`
	InsufficientSampleSize bool                            `json:"insufficient_sample_size"`
	FilteredCandidates     int                             `json:"filtered_candidates,omitempty"`
	Warnings               []string                        `json:"warnings,omitempty"`
}

const (
	// DefaultTargetState is the absorbing goal state indicating verified execution.
	DefaultTargetState = "run:verified"
	// failedState models sessions that terminate without reaching DefaultTargetState.
	failedState = "run:incomplete"
	// entityGoalState is the absorbing goal state in the entity transition kernel.
	entityGoalState = "goal:verified"
	// MinTrajectoriesThreshold is the minimum sample threshold for baseline AnalyzeTrajectories.
	MinTrajectoriesThreshold = 3
	// StrictMinTrajectoriesThreshold enforces N_min >= 10 distinct sessions before mutating the graph.
	StrictMinTrajectoriesThreshold = 10

	dirichletPrior    = 0.05
	perturbationDelta = 0.25
	solverTol         = 1e-9
)

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

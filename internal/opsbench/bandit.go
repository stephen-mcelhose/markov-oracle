package opsbench

import (
	"math"
	"sort"
)

// StrategyArm identifies a top-level optimization choice in the adaptive loop.
type StrategyArm string

const (
	ArmImproveTools  StrategyArm = "improve_tools"
	ArmImproveGraph  StrategyArm = "improve_graph"
	ArmImprovePrompt StrategyArm = "improve_prompt"
)

// StrategyWeights tracks normalized selection weights across optimization arms,
// starting with Pre-MVP weights (heavily favoring ImproveTools) or Post-MVP
// balanced weights (e.g. 50/50 Tools vs Graph, or 3-way with Prompt) and
// updating multiplicatively from realized held-out performance.
type StrategyWeights struct {
	Weights      map[StrategyArm]float64 `json:"weights"`
	LearningRate float64                 `json:"learning_rate"`
}

// NewPreMVPWeights initializes starting weights when failing hard (p_pass < 0.70
// or error retention >= 0.85), heavily prioritizing ImproveTools.
func NewPreMVPWeights() *StrategyWeights {
	return &StrategyWeights{
		Weights: map[StrategyArm]float64{
			ArmImproveTools:  0.70,
			ArmImproveGraph:  0.15,
			ArmImprovePrompt: 0.15,
		},
		LearningRate: 0.5,
	}
}

// NewPostMVPWeights initializes balanced starting weights once past MVP
// (50/50 Tools vs Graph when includePrompt is false, or 0.45/0.45/0.10 with Prompt).
func NewPostMVPWeights(includePrompt bool) *StrategyWeights {
	w := map[StrategyArm]float64{
		ArmImproveTools: 0.50,
		ArmImproveGraph: 0.50,
	}
	if includePrompt {
		w[ArmImproveTools] = 0.45
		w[ArmImproveGraph] = 0.45
		w[ArmImprovePrompt] = 0.10
	}
	return &StrategyWeights{
		Weights:      w,
		LearningRate: 0.5,
	}
}

// HeldOutEval captures realized held-out metrics before and after applying an arm.
type HeldOutEval struct {
	PassRateBefore float64 `json:"pass_rate_before"`
	PassRateAfter  float64 `json:"pass_rate_after"`
	MFPTBefore     float64 `json:"mfpt_before"`
	MFPTAfter      float64 `json:"mfpt_after"`
}

// Reward computes a bounded composite reward in [-1, +1] combining realized
// pass-rate gain and relative MFPT reduction on the held-out incident set.
func (e HeldOutEval) Reward() float64 {
	passDelta := e.PassRateAfter - e.PassRateBefore
	mfptRelGain := 0.0
	if e.MFPTBefore > 1e-6 && e.MFPTAfter > 0 {
		mfptRelGain = (e.MFPTBefore - e.MFPTAfter) / e.MFPTBefore
	}
	// Pass-rate improvements carry 60% weight; MFPT reduction carries 40%.
	r := 0.60*passDelta + 0.40*mfptRelGain
	if r > 1.0 {
		return 1.0
	}
	if r < -1.0 {
		return -1.0
	}
	return r
}

// Update applies a multiplicative weights update (Hedge / Exp3-style) to arm
// using realized held-out reward and re-normalizes weights to sum to 1.0.
func (s *StrategyWeights) Update(arm StrategyArm, eval HeldOutEval) float64 {
	reward := eval.Reward()
	cur, ok := s.Weights[arm]
	if !ok {
		return reward
	}
	s.Weights[arm] = cur * math.Exp(s.LearningRate*reward)
	s.normalize()
	return reward
}

// RankedArms returns arms sorted by current weight DESC.
func (s *StrategyWeights) RankedArms() []StrategyArm {
	arms := make([]StrategyArm, 0, len(s.Weights))
	for a := range s.Weights {
		arms = append(arms, a)
	}
	sort.Slice(arms, func(i, j int) bool {
		if s.Weights[arms[i]] != s.Weights[arms[j]] {
			return s.Weights[arms[i]] > s.Weights[arms[j]]
		}
		return string(arms[i]) < string(arms[j])
	})
	return arms
}

func (s *StrategyWeights) normalize() {
	var sum float64
	for _, v := range s.Weights {
		sum += v
	}
	if sum <= 0 {
		return
	}
	for k, v := range s.Weights {
		s.Weights[k] = v / sum
	}
}

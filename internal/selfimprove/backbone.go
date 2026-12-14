package selfimprove

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov/reduce"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

// SkillBenchDurableHubURNPattern restricts entity-graph optimization to durable
// SkillBench skill hubs (urn:skillbench:skill:<name>), excluding ephemeral
// workspace scratch files such as calculate_mass.py.
var SkillBenchDurableHubURNPattern = regexp.MustCompile(`^urn:skillbench:skill:[A-Za-z0-9._-]+$`)

// SpokeHotspot identifies a peripheral spoke state with high expected dwell
// time before returning to the observed symbolic backbone.
type SpokeHotspot struct {
	State         string  `json:"state"`
	ExpectedDwell float64 `json:"expected_dwell"`
	RetentionProb float64 `json:"retention_prob"`
}

// BackboneReport captures the Schur trace-chain decomposition of an empirical
// trajectory kernel P into observed backbone hubs (S) and hidden peripheral
// spokes (B): P_S = P_SS + P_SB (I - P_BB)^(-1) P_BS.
type BackboneReport struct {
	TrajectoryCount   int                `json:"trajectory_count"`
	BackboneStates    []string           `json:"backbone_states"`
	SpokeStates       []string           `json:"spoke_states"`
	FullMFPT          float64            `json:"full_mfpt"`
	BackboneMFPT      float64            `json:"backbone_mfpt"`
	SpokeDwellByState map[string]float64 `json:"spoke_dwell_by_state"`
	MeanSpokeDwell    float64            `json:"mean_spoke_dwell"`
	MaxSpokeRetention float64            `json:"max_spoke_retention"`
	TrapDetected      bool               `json:"trap_detected"`
	TopSpokeHotspots  []SpokeHotspot     `json:"top_spoke_hotspots"`
}

// DefaultSkillBenchBackboneStates returns the observed symbolic hub states for
// SkillBench trace-chain analysis: skill activation + terminal outcomes.
func DefaultSkillBenchBackboneStates() []string {
	return []string{"activate_skill", "run:complete", "run:incomplete"}
}

// AnalyzeBackboneSpoke partitions the empirical trajectory Markov kernel into
// observed backbone states S and hidden peripheral spoke states B, computes the
// Schur trace kernel P_S via reduce.Trace, and measures exact spoke dwell times
// (I - P_BB)^(-1) * 1 via solve.MFPTToTarget.
func AnalyzeBackboneSpoke(trajectories []provenance.SessionTrajectory, backboneSet []string) (*BackboneReport, error) {
	if len(trajectories) == 0 {
		return nil, errors.New("cannot compute backbone-spoke analysis on zero trajectories")
	}
	if len(backboneSet) == 0 {
		backboneSet = DefaultSkillBenchBackboneStates()
	}

	k, states, stateIndex, err := buildSmoothedKernel(trajectories)
	if err != nil {
		return nil, err
	}

	backboneLookup := make(map[string]bool, len(backboneSet))
	for _, s := range backboneSet {
		backboneLookup[s] = true
	}

	var backboneIdx, spokeIdx []int
	var backboneNames, spokeNames []string
	for idx, name := range states {
		if backboneLookup[name] {
			backboneIdx = append(backboneIdx, idx)
			backboneNames = append(backboneNames, name)
		} else {
			spokeIdx = append(spokeIdx, idx)
			spokeNames = append(spokeNames, name)
		}
	}
	if len(backboneIdx) == 0 {
		return nil, errors.New("no backbone states present in trajectory state space")
	}

	fullMFPT := computeMeanMFPTToComplete(k, states, stateIndex)
	report := &BackboneReport{
		TrajectoryCount:   len(trajectories),
		BackboneStates:    backboneNames,
		SpokeStates:       spokeNames,
		FullMFPT:          fullMFPT,
		SpokeDwellByState: make(map[string]float64, len(spokeIdx)),
	}

	traceKernel, traceErr := reduce.Trace(k, backboneIdx, 1e-6)
	if errors.Is(traceErr, markov.ErrSingularOperator) {
		report.TrapDetected = true
		return report, nil
	}
	if traceErr != nil {
		return nil, fmt.Errorf("reduce.Trace failed: %w", traceErr)
	}

	traceStateIndex := make(map[string]int, len(backboneNames))
	for i, name := range backboneNames {
		traceStateIndex[name] = i
	}
	report.BackboneMFPT = computeMeanMFPTToComplete(traceKernel, backboneNames, traceStateIndex)

	if len(spokeIdx) == 0 {
		return report, nil
	}

	dwells, retentions, trapErr := computeSpokeDwellTimes(k, spokeIdx, backboneIdx)
	if errors.Is(trapErr, markov.ErrSingularOperator) {
		report.TrapDetected = true
		return report, nil
	}
	if trapErr != nil {
		return nil, trapErr
	}

	var dwellSum float64
	hotspots := make([]SpokeHotspot, 0, len(spokeIdx))
	for i, name := range spokeNames {
		d := dwells[i]
		r := retentions[i]
		report.SpokeDwellByState[name] = d
		dwellSum += d
		if r > report.MaxSpokeRetention {
			report.MaxSpokeRetention = r
		}
		hotspots = append(hotspots, SpokeHotspot{
			State:         name,
			ExpectedDwell: d,
			RetentionProb: r,
		})
	}
	report.MeanSpokeDwell = dwellSum / float64(len(spokeNames))
	if report.MaxSpokeRetention > 0.85 {
		report.TrapDetected = true
	}

	sort.Slice(hotspots, func(i, j int) bool {
		if hotspots[i].ExpectedDwell == hotspots[j].ExpectedDwell {
			return hotspots[i].State < hotspots[j].State
		}
		return hotspots[i].ExpectedDwell > hotspots[j].ExpectedDwell
	})
	if len(hotspots) > 5 {
		hotspots = hotspots[:5]
	}
	report.TopSpokeHotspots = hotspots

	return report, nil
}

func buildSmoothedKernel(trajectories []provenance.SessionTrajectory) (*markov.Kernel, []string, map[string]int, error) {
	stateSet := make(map[string]bool)
	for _, traj := range trajectories {
		for _, call := range traj.Calls {
			stateSet[canonicalCallState(call)] = true
		}
		if traj.Success {
			stateSet["run:complete"] = true
		} else {
			stateSet["run:incomplete"] = true
		}
	}

	states := make([]string, 0, len(stateSet))
	for s := range stateSet {
		states = append(states, s)
	}
	sort.Strings(states)

	stateIndex := make(map[string]int, len(states))
	for i, s := range states {
		stateIndex[s] = i
	}

	n := len(states)
	counts := make([][]float64, n)
	for i := range counts {
		counts[i] = make([]float64, n)
	}
	for _, traj := range trajectories {
		if len(traj.Calls) == 0 {
			continue
		}
		for i := 0; i < len(traj.Calls)-1; i++ {
			u := stateIndex[canonicalCallState(traj.Calls[i])]
			v := stateIndex[canonicalCallState(traj.Calls[i+1])]
			counts[u][v]++
		}
		last := stateIndex[canonicalCallState(traj.Calls[len(traj.Calls)-1])]
		if traj.Success {
			counts[last][stateIndex["run:complete"]]++
		} else {
			counts[last][stateIndex["run:incomplete"]]++
		}
	}

	const alpha = 0.05
	dense := mat.NewDense(n, n, nil)
	for i := range n {
		if states[i] == "run:complete" {
			dense.Set(i, i, 1.0)
			continue
		}
		rowSum := 0.0
		for j := range n {
			rowSum += counts[i][j] + alpha
		}
		for j := range n {
			dense.Set(i, j, (counts[i][j]+alpha)/rowSum)
		}
	}

	k, err := markov.NewKernel(dense, states)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to construct smoothed kernel: %w", err)
	}
	return k, states, stateIndex, nil
}

func computeMeanMFPTToComplete(k *markov.Kernel, states []string, stateIndex map[string]int) float64 {
	targetIdx, ok := stateIndex["run:complete"]
	if !ok {
		return 0
	}
	mfpt, err := solve.MFPTToTarget(k, targetIdx, 1e-6)
	if err != nil {
		return 0
	}
	var sum float64
	var count int
	for i, v := range mfpt {
		if i != targetIdx && !math.IsInf(v, 0) && !math.IsNaN(v) {
			sum += v
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func computeSpokeDwellTimes(k *markov.Kernel, spokeIdx, backboneIdx []int) ([]float64, []float64, error) {
	bLen := len(spokeIdx)
	m := k.P
	dense := mat.NewDense(bLen+1, bLen+1, nil)
	retentions := make([]float64, bLen)
	names := make([]string, bLen+1)
	for i, src := range spokeIdx {
		names[i] = fmt.Sprintf("spoke_%d", i)
		var ret float64
		for j, dst := range spokeIdx {
			p := m.At(src, dst)
			dense.Set(i, j, p)
			ret += p
		}
		var exitProb float64
		for _, bDst := range backboneIdx {
			exitProb += m.At(src, bDst)
		}
		dense.Set(i, bLen, exitProb)
		retentions[i] = ret
	}
	names[bLen] = "backbone_exit"
	dense.Set(bLen, bLen, 1.0)

	spokeKernel, err := markov.NewKernel(dense, names)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to build collapsed spoke kernel: %w", err)
	}
	mfpt, err := solve.MFPTToTarget(spokeKernel, bLen, 1e-6)
	if err != nil {
		return nil, nil, err
	}
	return mfpt[:bLen], retentions, nil
}

// RecommendStrategiesFromBackbone converts a Schur trace-chain BackboneReport
// into principled multi-strategy ScoredImprovements:
//   - Error spoke trap (ret >= 0.90 on *:error)           -> StrategySuggestTool
//   - Backbone fragmentation (TraceMFPT > 5.5, dwell < 7) -> StrategySuggestGraph (schema-bearing contraction)
//   - Discovery spoke trap (ret >= 0.90 on read/glob/ls)  -> StrategySuggestWorkflow
func RecommendStrategiesFromBackbone(rep *BackboneReport) []ScoredImprovement {
	if rep == nil {
		return nil
	}
	var out []ScoredImprovement
	seenToolTrap := false
	seenDiscoveryTrap := false

	for _, h := range rep.TopSpokeHotspots {
		if h.RetentionProb < 0.90 {
			continue
		}
		if strings.HasSuffix(h.State, ":error") && !seenToolTrap {
			seenToolTrap = true
			toolName := strings.TrimSuffix(h.State, ":error")
			score := math.Min(0.95, math.Round(h.RetentionProb*100)/100)
			out = append(out, ScoredImprovement{
				Strategy:       StrategySuggestTool,
				Title:          fmt.Sprintf("Fix or Disable Trapping Tool: %s", toolName),
				Target:         "tool:" + toolName,
				Score:          score,
				ExpectedImpact: fmt.Sprintf("Breaks error spoke trap (retention=%.3f, dwell=%.2f steps)", h.RetentionProb, h.ExpectedDwell),
				Rationale:      "High retention in an error spoke indicates harness/CLI failure. Prompt or graph routing cannot reliably bypass a broken tool; fix, wrap, or disable it.",
				Details: map[string]any{
					"state":          h.State,
					"retention_prob": h.RetentionProb,
					"expected_dwell": h.ExpectedDwell,
				},
			})
		} else if isDiscoverySpoke(h.State) && !seenDiscoveryTrap {
			seenDiscoveryTrap = true
			score := math.Min(0.85, math.Round(h.RetentionProb*0.85*100)/100)
			out = append(out, ScoredImprovement{
				Strategy:       StrategySuggestWorkflow,
				Title:          fmt.Sprintf("Inject Deterministic Entry Discovery Step (%s)", h.State),
				Target:         "workflow:" + h.State,
				Score:          score,
				ExpectedImpact: fmt.Sprintf("Reduces blind discovery dwell (retention=%.3f, dwell=%.2f steps)", h.RetentionProb, h.ExpectedDwell),
				Rationale:      "High non-error retention in file/directory discovery indicates missing workspace orientation. Prepend a deterministic discovery step (e.g., find/ls).",
				Details: map[string]any{
					"state":          h.State,
					"retention_prob": h.RetentionProb,
					"expected_dwell": h.ExpectedDwell,
				},
			})
		}
	}

	if rep.BackboneMFPT > 5.5 && rep.MeanSpokeDwell > 0 && rep.MeanSpokeDwell < 7.0 {
		score := math.Min(0.90, math.Round((0.55+(rep.BackboneMFPT-5.0)*0.08)*100)/100)
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestGraph,
			Title:          "Apply Schema-Bearing Backbone Contraction (Merge Fragmented Skill Clique)",
			Target:         "graph:backbone_contraction",
			Score:          score,
			ExpectedImpact: fmt.Sprintf("Reduces backbone fragmentation (TraceMFPT=%.2f while MeanSpokeDwell=%.2f is healthy)", rep.BackboneMFPT, rep.MeanSpokeDwell),
			Rationale:      "Spoke excursions are clean, so FullMFPT is dominated by backbone skill hops. Contract co-activated sibling skills into a schema-bearing macro-skill (avoid pointer-only hubs).",
			Details: map[string]any{
				"backbone_mfpt":    rep.BackboneMFPT,
				"mean_spoke_dwell": rep.MeanSpokeDwell,
			},
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Title < out[j].Title
	})
	return out
}

func isDiscoverySpoke(state string) bool {
	switch state {
	case "read_file", "glob", "list_directory", "grep_search":
		return true
	default:
		return false
	}
}

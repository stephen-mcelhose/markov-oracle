package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
)

// BenchmarkDataset represents the versioned JSON Schema Draft 2020-12 envelope
// used by evals/benchmark_100.json.
type BenchmarkDataset struct {
	Schema                string                `json:"$schema,omitempty"`
	SchemaVersion         string                `json:"schema_version"`
	DatasetID             string                `json:"dataset_id"`
	Description           string                `json:"description"`
	CreatedAt             string                `json:"created_at"`
	GroundTruthProvenance GroundTruthProvenance `json:"ground_truth_provenance"`
	Samples               []BenchmarkSample     `json:"samples"`
}

// GroundTruthProvenance records the exact markov library and generator used to
// compute numerical ground-truth witnesses.
type GroundTruthProvenance struct {
	MarkovModule  string `json:"markov_module"`
	MarkovVersion string `json:"markov_version,omitempty"`
	Generator     string `json:"generator"`
}

// BenchmarkSample follows the Inspect AI-aligned {id, input, target, metadata}
// structure for a single evaluation scenario.
type BenchmarkSample struct {
	ID       string         `json:"id"`
	Input    string         `json:"input"`
	Target   SampleTarget   `json:"target"`
	Metadata SampleMetadata `json:"metadata"`
}

// SampleTarget holds machine-gradable rubric expectations and ground-truth witness data.
type SampleTarget struct {
	RequireCodeVerified      bool            `json:"require_code_verified"`
	RequiredSymbols          []string        `json:"required_symbols"`
	RequiredAnswerSubstrings []string        `json:"required_answer_substrings,omitempty"`
	ForbiddenAntiTerms       []string        `json:"forbidden_anti_terms"`
	Witness                  *DatasetWitness `json:"witness,omitempty"`
}

// DatasetWitness defines canonical ground-truth numerical values emitted in WitnessPayload.
type DatasetWitness struct {
	Tolerance        float64     `json:"tolerance,omitempty"`
	Stationary       []float64   `json:"stationary,omitempty"`
	LumpedStationary []float64   `json:"lumped_stationary,omitempty"`
	Partition        [][]int     `json:"partition,omitempty"`
	TracedKernel     [][]float64 `json:"traced_kernel,omitempty"`
	Fundamental      [][]float64 `json:"fundamental,omitempty"`
	MFPT             []float64   `json:"mfpt,omitempty"`
	Scalar           *float64    `json:"scalar,omitempty"`
	Boolean          *bool       `json:"boolean,omitempty"`
}

// SampleMetadata captures stratification and experimental control fields.
type SampleMetadata struct {
	Difficulty       string   `json:"difficulty"`
	Split            string   `json:"split"`
	IsMultiStep      bool     `json:"is_multi_step"`
	Category         string   `json:"category"`
	ExpectedMinTools int      `json:"expected_min_tools,omitempty"`
	Tags             []string `json:"tags,omitempty"`
}

// ToLiveCase projects a BenchmarkSample into the flat LiveCase representation
// consumed by GradeTrajectory and eval runners.
func (s BenchmarkSample) ToLiveCase() LiveCase {
	lc := LiveCase{
		ID:                       s.ID,
		Difficulty:               s.Metadata.Difficulty,
		Split:                    s.Metadata.Split,
		IsMultiStep:              s.Metadata.IsMultiStep,
		Category:                 s.Metadata.Category,
		ExpectedMinTools:         s.Metadata.ExpectedMinTools,
		Tags:                     append([]string(nil), s.Metadata.Tags...),
		Prompt:                   s.Input,
		RequireCodeVerified:      s.Target.RequireCodeVerified,
		RequiredSymbols:          append([]string(nil), s.Target.RequiredSymbols...),
		RequiredAnswerSubstrings: append([]string(nil), s.Target.RequiredAnswerSubstrings...),
		ForbiddenAntiTerms:       append([]string(nil), s.Target.ForbiddenAntiTerms...),
	}
	if s.Target.Witness != nil {
		w := s.Target.Witness
		ew := &WitnessMatcher{
			ExpectedStationary:       append([]float64(nil), w.Stationary...),
			ExpectedLumpedStationary: append([]float64(nil), w.LumpedStationary...),
			ExpectedPartition:        cloneIntMatrix(w.Partition),
			ExpectedTracedKernel:     cloneFloatMatrix(w.TracedKernel),
			ExpectedFundamental:      cloneFloatMatrix(w.Fundamental),
			ExpectedMFPT:             append([]float64(nil), w.MFPT...),
			Tolerance:                w.Tolerance,
		}
		if w.Scalar != nil {
			ew.ExpectedScalar = new(*w.Scalar)
		}
		if w.Boolean != nil {
			ew.ExpectedBoolean = new(*w.Boolean)
		}
		lc.ExpectedWitness = ew
	}
	return lc
}

// LiveCase defines one end-to-end agent evaluation scenario loaded from JSON.
type LiveCase struct {
	ID                       string          `json:"id"`
	Difficulty               string          `json:"difficulty,omitempty"` // simple, medium, hard
	Split                    string          `json:"split,omitempty"`      // train, holdout
	IsMultiStep              bool            `json:"is_multi_step,omitempty"`
	Category                 string          `json:"category,omitempty"`
	ExpectedMinTools         int             `json:"expected_min_tools,omitempty"`
	Tags                     []string        `json:"tags,omitempty"`
	Prompt                   string          `json:"prompt"`
	RequireCodeVerified      bool            `json:"require_code_verified"`
	RequiredSymbols          []string        `json:"required_symbols"`
	RequiredAnswerSubstrings []string        `json:"required_answer_substrings"`
	ForbiddenAntiTerms       []string        `json:"forbidden_anti_terms"`
	ExpectedWitness          *WitnessMatcher `json:"expected_witness,omitempty"`
}

// WitnessMatcher defines ground-truth numerical verification contracts for WitnessPayload.
type WitnessMatcher struct {
	// ExpectedStationary checks that the stationary distribution vector matches within tolerance.
	ExpectedStationary []float64 `json:"expected_stationary,omitempty"`
	// ExpectedLumpedStationary checks the lumped stationary vector within tolerance.
	ExpectedLumpedStationary []float64 `json:"expected_lumped_stationary,omitempty"`
	// ExpectedPartition checks partition block structure.
	ExpectedPartition [][]int `json:"expected_partition,omitempty"`
	// ExpectedTracedKernel checks a Schur-complement traced kernel matrix within tolerance.
	ExpectedTracedKernel [][]float64 `json:"expected_traced_kernel,omitempty"`
	// ExpectedFundamental checks a fundamental matrix within tolerance.
	ExpectedFundamental [][]float64 `json:"expected_fundamental,omitempty"`
	// ExpectedMFPT checks a mean first-passage time vector within tolerance.
	ExpectedMFPT []float64 `json:"expected_mfpt,omitempty"`
	// ExpectedScalar checks a scalar numerical witness within tolerance.
	ExpectedScalar *float64 `json:"expected_scalar,omitempty"`
	// ExpectedBoolean checks a boolean property witness (e.g. lumpability or stochasticity).
	ExpectedBoolean *bool `json:"expected_boolean,omitempty"`
	// Tolerance is the maximum absolute coordinate difference allowed (default 1e-4).
	Tolerance float64 `json:"tolerance,omitempty"`
}

// ToolTraceEvent records one tool invocation observed during an agent run.
type ToolTraceEvent struct {
	Name     string
	Args     map[string]any
	Response map[string]any
}

// CaseGrade captures structured rubric results for one evaluated case.
type CaseGrade struct {
	CaseID          string        `json:"case_id"`
	Difficulty      string        `json:"difficulty,omitempty"`
	Split           string        `json:"split,omitempty"`
	Passed          bool          `json:"passed"`
	ToolOrderOK     bool          `json:"tool_order_ok"`
	SymbolsOK       bool          `json:"symbols_ok"`
	VerifiedOK      bool          `json:"verified_ok"`
	WitnessMatchOK  bool          `json:"witness_match_ok"`
	AntiTermsOK     bool          `json:"anti_terms_ok"`
	SubstringsOK    bool          `json:"substrings_ok"`
	ToolCalls       []string      `json:"tool_calls"`
	FoundAntiTerms  []string      `json:"found_anti_terms,omitempty"`
	MissingSymbols  []string      `json:"missing_symbols,omitempty"`
	MissingKeywords []string      `json:"missing_keywords,omitempty"`
	WitnessErrors   []string      `json:"witness_errors,omitempty"`
	Duration        time.Duration `json:"duration"`
	FinalAnswer     string        `json:"final_answer"`
}

// MultiTrialGrade captures pass@k and pass^k statistics over n independent runs.
type MultiTrialGrade struct {
	CaseID      string      `json:"case_id"`
	Trials      int         `json:"trials"`
	PassCount   int         `json:"pass_count"`
	PassAtK     float64     `json:"pass_at_k"`  // probability that at least 1 of k trials succeeded
	PassAllK    float64     `json:"pass_all_k"` // pass^k: probability that all k trials succeeded
	TrialGrades []CaseGrade `json:"trial_grades"`
}

// Scorecard summarizes a batch of evaluated cases.
type Scorecard struct {
	Total       int               `json:"total"`
	Passed      int               `json:"passed"`
	PassRate    float64           `json:"pass_rate"`
	PassAt1     float64           `json:"pass_at_1"`
	PassAtK     float64           `json:"pass_at_k,omitempty"`
	PassAllK    float64           `json:"pass_all_k,omitempty"`
	Grades      []CaseGrade       `json:"grades"`
	MultiTrials []MultiTrialGrade `json:"multi_trials,omitempty"`
}

var (
	validDifficulties = map[string]bool{"simple": true, "medium": true, "hard": true}
	validSplits       = map[string]bool{"train": true, "holdout": true}
	validCategories   = map[string]bool{
		"stochasticity": true, "stationary": true, "error_contract": true,
		"gth": true, "lumpability": true, "mfpt": true, "fundamental": true,
		"periodicity": true, "schur_trace": true, "kemeny_snell": true,
		"reducible": true, "sensitivity": true,
	}
	reSampleID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,63}$`)
)

// LoadDataset reads and strictly validates a versioned BenchmarkDataset JSON file.
func LoadDataset(path string) (*BenchmarkDataset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dataset %q: %w", path, err)
	}
	var ds BenchmarkDataset
	if err := json.Unmarshal(raw, &ds); err != nil {
		return nil, fmt.Errorf("parse dataset %q: %w", path, err)
	}
	if strings.TrimSpace(ds.SchemaVersion) == "" {
		return nil, fmt.Errorf("dataset %q MUST declare schema_version", path)
	}
	if strings.TrimSpace(ds.DatasetID) == "" {
		return nil, fmt.Errorf("dataset %q MUST declare dataset_id", path)
	}
	if len(ds.Samples) == 0 {
		return nil, fmt.Errorf("dataset %q MUST NOT have empty samples", path)
	}
	seen := make(map[string]struct{}, len(ds.Samples))
	for i, s := range ds.Samples {
		if !reSampleID.MatchString(s.ID) {
			return nil, fmt.Errorf("dataset %q sample[%d] id %q violates ^[a-z0-9][a-z0-9_-]{2,63}$", path, i, s.ID)
		}
		if _, dup := seen[s.ID]; dup {
			return nil, fmt.Errorf("dataset %q has duplicate sample id %q", path, s.ID)
		}
		seen[s.ID] = struct{}{}
		if len(strings.TrimSpace(s.Input)) < 10 {
			return nil, fmt.Errorf("dataset %q sample %q MUST have a non-trivial input prompt", path, s.ID)
		}
		if !validDifficulties[s.Metadata.Difficulty] {
			return nil, fmt.Errorf("dataset %q sample %q has invalid difficulty %q", path, s.ID, s.Metadata.Difficulty)
		}
		if !validSplits[s.Metadata.Split] {
			return nil, fmt.Errorf("dataset %q sample %q has invalid split %q", path, s.ID, s.Metadata.Split)
		}
		if !validCategories[s.Metadata.Category] {
			return nil, fmt.Errorf("dataset %q sample %q has invalid category %q", path, s.ID, s.Metadata.Category)
		}
		if len(s.Target.RequiredSymbols) == 0 {
			return nil, fmt.Errorf("dataset %q sample %q MUST declare required_symbols", path, s.ID)
		}
		if len(s.Target.ForbiddenAntiTerms) == 0 {
			return nil, fmt.Errorf("dataset %q sample %q MUST declare forbidden_anti_terms", path, s.ID)
		}
	}
	return &ds, nil
}

// LoadLiveCases reads and validates either a versioned BenchmarkDataset envelope
// (JSON object with "samples") or a legacy JSON array of LiveCase definitions.
func LoadLiveCases(path string) ([]LiveCase, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read eval cases %q: %w", path, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("eval cases %q MUST NOT be empty", path)
	}
	if trimmed[0] == '{' {
		ds, err := LoadDataset(path)
		if err != nil {
			return nil, err
		}
		cases := make([]LiveCase, 0, len(ds.Samples))
		for _, s := range ds.Samples {
			cases = append(cases, s.ToLiveCase())
		}
		return cases, nil
	}

	var cases []LiveCase
	if err := json.Unmarshal(trimmed, &cases); err != nil {
		return nil, fmt.Errorf("parse eval cases %q: %w", path, err)
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("eval cases %q MUST NOT be empty", path)
	}
	seen := make(map[string]struct{}, len(cases))
	for i, c := range cases {
		if strings.TrimSpace(c.ID) == "" {
			return nil, fmt.Errorf("eval case[%d] MUST have a non-empty id", i)
		}
		if _, dup := seen[c.ID]; dup {
			return nil, fmt.Errorf("duplicate eval case id %q", c.ID)
		}
		seen[c.ID] = struct{}{}
		if strings.TrimSpace(c.Prompt) == "" {
			return nil, fmt.Errorf("eval case %q MUST have a non-empty prompt", c.ID)
		}
	}
	return cases, nil
}

// FilterCases filters a slice of LiveCase by difficulty ("all"/"" matches all)
// and split ("all"/"" matches all).
func FilterCases(cases []LiveCase, difficulty, split string) []LiveCase {
	diff := strings.ToLower(strings.TrimSpace(difficulty))
	sp := strings.ToLower(strings.TrimSpace(split))
	out := make([]LiveCase, 0, len(cases))
	for _, c := range cases {
		if diff != "" && diff != "all" && strings.ToLower(strings.TrimSpace(c.Difficulty)) != diff {
			continue
		}
		if sp != "" && sp != "all" && strings.ToLower(strings.TrimSpace(c.Split)) != sp {
			continue
		}
		out = append(out, c)
	}
	return out
}

// GradeTrajectory scores one agent run against a LiveCase rubric, including ground-truth witness checks.
func GradeTrajectory(c LiveCase, trace []ToolTraceEvent, finalAnswer string, dur time.Duration) CaseGrade {
	g := CaseGrade{
		CaseID:         c.ID,
		Difficulty:     c.Difficulty,
		Split:          c.Split,
		Duration:       dur,
		FinalAnswer:    finalAnswer,
		WitnessMatchOK: true,
	}

	firstTraverse := -1
	firstRunGo := -1
	verifiedRunObserved := false
	var lastWitness map[string]any

	var serializedTrace strings.Builder
	for i, ev := range trace {
		g.ToolCalls = append(g.ToolCalls, ev.Name)
		if ev.Name == "traverse_math_graph" && firstTraverse == -1 {
			firstTraverse = i
		}
		if ev.Name == "run_markov_go" {
			if firstRunGo == -1 {
				firstRunGo = i
			}
			if v, ok := ev.Response["verified"].(bool); ok && v {
				verifiedRunObserved = true
			}
			if w, ok := ev.Response["witness"].(map[string]any); ok {
				lastWitness = w
			} else if stdout, ok := ev.Response["stdout"].(string); ok {
				if parsed := extractWitnessMapFromStdout(stdout); parsed != nil {
					lastWitness = parsed
				}
			}
		}
		if b, err := json.Marshal(ev.Args); err == nil {
			serializedTrace.Write(b)
			serializedTrace.WriteByte('\n')
		}
		if b, err := json.Marshal(ev.Response); err == nil {
			serializedTrace.Write(b)
			serializedTrace.WriteByte('\n')
		}
	}

	g.ToolOrderOK = firstTraverse >= 0 && (firstRunGo == -1 || firstTraverse < firstRunGo)
	g.VerifiedOK = !c.RequireCodeVerified || verifiedRunObserved

	// Ground-truth Numerical Witness Checks
	if c.ExpectedWitness != nil {
		gradeWitness(c.ExpectedWitness, lastWitness, &g)
	}

	combinedCorpus := serializedTrace.String() + "\n" + finalAnswer
	for _, sym := range c.RequiredSymbols {
		if !strings.Contains(combinedCorpus, sym) {
			g.MissingSymbols = append(g.MissingSymbols, sym)
		}
	}
	g.SymbolsOK = len(g.MissingSymbols) == 0

	for _, kw := range c.RequiredAnswerSubstrings {
		if !strings.Contains(finalAnswer, kw) {
			g.MissingKeywords = append(g.MissingKeywords, kw)
		}
	}
	g.SubstringsOK = len(g.MissingKeywords) == 0

	g.FoundAntiTerms = FindAntiTerms(finalAnswer, c.ForbiddenAntiTerms)
	g.AntiTermsOK = len(g.FoundAntiTerms) == 0

	g.Passed = g.ToolOrderOK && g.SymbolsOK && g.VerifiedOK && g.WitnessMatchOK && g.AntiTermsOK && g.SubstringsOK
	return g
}

// GradeBaselineAnswer scores a plain-LLM response (without tools) on answer-level
// criteria: required symbols in text, required substrings, and zero anti-terms.
// Because a plain LLM cannot execute run_markov_go, ToolOrderOK and VerifiedOK
// are reported false when code verification was required, making the neuro-symbolic
// verification gap explicit in A/B comparisons.
func GradeBaselineAnswer(c LiveCase, finalAnswer string, dur time.Duration) CaseGrade {
	g := CaseGrade{
		CaseID:         c.ID,
		Difficulty:     c.Difficulty,
		Split:          c.Split,
		Duration:       dur,
		FinalAnswer:    finalAnswer,
		ToolOrderOK:    false,
		VerifiedOK:     !c.RequireCodeVerified,
		WitnessMatchOK: c.ExpectedWitness == nil,
	}

	for _, sym := range c.RequiredSymbols {
		if !strings.Contains(finalAnswer, sym) {
			g.MissingSymbols = append(g.MissingSymbols, sym)
		}
	}
	g.SymbolsOK = len(g.MissingSymbols) == 0

	for _, kw := range c.RequiredAnswerSubstrings {
		if !strings.Contains(finalAnswer, kw) {
			g.MissingKeywords = append(g.MissingKeywords, kw)
		}
	}
	g.SubstringsOK = len(g.MissingKeywords) == 0

	g.FoundAntiTerms = FindAntiTerms(finalAnswer, c.ForbiddenAntiTerms)
	g.AntiTermsOK = len(g.FoundAntiTerms) == 0

	if c.ExpectedWitness != nil {
		g.WitnessErrors = append(g.WitnessErrors, "plain-LLM baseline has no verified witness execution")
	}

	g.Passed = g.SymbolsOK && g.VerifiedOK && g.WitnessMatchOK && g.AntiTermsOK && g.SubstringsOK
	return g
}

func gradeWitness(exp *WitnessMatcher, actual map[string]any, g *CaseGrade) {
	tol := exp.Tolerance
	if tol <= 0 {
		tol = 1e-4
	}

	checkVec := func(key string, want []float64) {
		if len(want) == 0 {
			return
		}
		if actual == nil {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("missing witness payload for %s check", key))
			return
		}
		got := extractFloatSlice(actual[key])
		if len(got) != len(want) {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("%s dimension mismatch: got %d, want %d", key, len(got), len(want)))
			return
		}
		for idx, wantVal := range want {
			if math.Abs(got[idx]-wantVal) > tol {
				g.WitnessMatchOK = false
				g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("%s[%d] = %f, want %f (diff > %g)", key, idx, got[idx], wantVal, tol))
			}
		}
	}

	checkMat := func(key string, want [][]float64) {
		if len(want) == 0 {
			return
		}
		if actual == nil {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("missing witness payload for %s check", key))
			return
		}
		got := extractFloatMatrix(actual[key])
		if len(got) != len(want) {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("%s row count mismatch: got %d, want %d", key, len(got), len(want)))
			return
		}
		for r := range want {
			if len(got[r]) != len(want[r]) {
				g.WitnessMatchOK = false
				g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("%s[%d] col count mismatch: got %d, want %d", key, r, len(got[r]), len(want[r])))
				return
			}
			for c := range want[r] {
				if math.Abs(got[r][c]-want[r][c]) > tol {
					g.WitnessMatchOK = false
					g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("%s[%d][%d] = %f, want %f (diff > %g)", key, r, c, got[r][c], want[r][c], tol))
				}
			}
		}
	}

	checkVec("stationary", exp.ExpectedStationary)
	checkVec("lumped_stationary", exp.ExpectedLumpedStationary)
	checkVec("mfpt", exp.ExpectedMFPT)
	checkMat("traced_kernel", exp.ExpectedTracedKernel)
	checkMat("fundamental", exp.ExpectedFundamental)

	if len(exp.ExpectedPartition) > 0 {
		if actual == nil {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, "missing witness payload for partition check")
		} else {
			got := extractIntMatrix(actual["partition"])
			if !partitionsEqual(got, exp.ExpectedPartition) {
				g.WitnessMatchOK = false
				g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("partition = %v, want %v", got, exp.ExpectedPartition))
			}
		}
	}

	if exp.ExpectedScalar != nil {
		if actual == nil {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, "missing witness payload for scalar check")
		} else if got, ok := extractFloat(actual["scalar"]); !ok {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, "missing numeric scalar in witness payload")
		} else if math.Abs(got-*exp.ExpectedScalar) > tol {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("scalar = %f, want %f (diff > %g)", got, *exp.ExpectedScalar, tol))
		}
	}

	if exp.ExpectedBoolean != nil {
		if actual == nil {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, "missing witness payload for boolean check")
		} else if got, ok := actual["boolean"].(bool); !ok {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, "missing boolean in witness payload")
		} else if got != *exp.ExpectedBoolean {
			g.WitnessMatchOK = false
			g.WitnessErrors = append(g.WitnessErrors, fmt.Sprintf("boolean = %v, want %v", got, *exp.ExpectedBoolean))
		}
	}
}

func extractWitnessMapFromStdout(stdout string) map[string]any {
	beginIdx := strings.Index(stdout, verify.WitnessBeginMarker)
	if beginIdx < 0 {
		return nil
	}
	after := stdout[beginIdx+len(verify.WitnessBeginMarker):]
	endIdx := strings.Index(after, verify.WitnessEndMarker)
	if endIdx < 0 {
		return nil
	}
	raw := strings.TrimSpace(after[:endIdx])
	if raw == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil
	}
	return m
}

func extractFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func extractFloatSlice(v any) []float64 {
	if v == nil {
		return nil
	}
	if fs, ok := v.([]float64); ok {
		return fs
	}
	if list, ok := v.([]any); ok {
		res := make([]float64, 0, len(list))
		for _, item := range list {
			if f, ok := extractFloat(item); ok {
				res = append(res, f)
			}
		}
		return res
	}
	return nil
}

func extractFloatMatrix(v any) [][]float64 {
	if v == nil {
		return nil
	}
	if m, ok := v.([][]float64); ok {
		return m
	}
	if rows, ok := v.([]any); ok {
		out := make([][]float64, 0, len(rows))
		for _, r := range rows {
			out = append(out, extractFloatSlice(r))
		}
		return out
	}
	return nil
}

func extractIntMatrix(v any) [][]int {
	if v == nil {
		return nil
	}
	if m, ok := v.([][]int); ok {
		return m
	}
	if rows, ok := v.([]any); ok {
		out := make([][]int, 0, len(rows))
		for _, r := range rows {
			var block []int
			switch items := r.(type) {
			case []int:
				block = append(block, items...)
			case []any:
				for _, it := range items {
					if f, ok := extractFloat(it); ok {
						block = append(block, int(math.Round(f)))
					}
				}
			}
			out = append(out, block)
		}
		return out
	}
	return nil
}

func partitionsEqual(a, b [][]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func cloneIntMatrix(src [][]int) [][]int {
	if len(src) == 0 {
		return nil
	}
	out := make([][]int, len(src))
	for i := range src {
		out[i] = append([]int(nil), src[i]...)
	}
	return out
}

func cloneFloatMatrix(src [][]float64) [][]float64 {
	if len(src) == 0 {
		return nil
	}
	out := make([][]float64, len(src))
	for i := range src {
		out[i] = append([]float64(nil), src[i]...)
	}
	return out
}

// FindAntiTerms returns any forbidden anti-terms present as whole words in text.
func FindAntiTerms(text string, antiTerms []string) []string {
	var found []string
	for _, term := range antiTerms {
		trimmed := strings.TrimSpace(term)
		if trimmed == "" {
			continue
		}
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(trimmed) + `\b`)
		if re.FindStringIndex(text) != nil {
			found = append(found, trimmed)
		}
	}
	return found
}

// BuildScorecard aggregates individual CaseGrades into a Scorecard.
func BuildScorecard(grades []CaseGrade) Scorecard {
	sc := Scorecard{
		Total:  len(grades),
		Grades: grades,
	}
	for _, g := range grades {
		if g.Passed {
			sc.Passed++
		}
	}
	if sc.Total > 0 {
		sc.PassRate = float64(sc.Passed) / float64(sc.Total)
		sc.PassAt1 = sc.PassRate
	}
	return sc
}

// CalculateMultiTrialScorecard aggregates multi-trial evaluation results into pass@k and pass^k.
func CalculateMultiTrialScorecard(multiGrades []MultiTrialGrade, k int) Scorecard {
	if len(multiGrades) == 0 {
		return Scorecard{}
	}

	totalPassAtK := 0.0
	totalPassAllK := 0.0

	var flatGrades []CaseGrade
	for i := range multiGrades {
		m := &multiGrades[i]
		n := len(m.TrialGrades)
		if n == 0 {
			continue
		}
		passCount := 0
		for _, tg := range m.TrialGrades {
			if tg.Passed {
				passCount++
			}
			flatGrades = append(flatGrades, tg)
		}
		m.Trials = n
		m.PassCount = passCount

		// pass@k = 1 - (n-c choose k) / (n choose k)
		m.PassAtK = EstimatePassAtK(n, passCount, k)
		// pass^k (passAllK) = (c/n)^k
		m.PassAllK = math.Pow(float64(passCount)/float64(n), float64(k))

		totalPassAtK += m.PassAtK
		totalPassAllK += m.PassAllK
	}

	sc := BuildScorecard(flatGrades)
	sc.MultiTrials = multiGrades
	sc.PassAtK = totalPassAtK / float64(len(multiGrades))
	sc.PassAllK = totalPassAllK / float64(len(multiGrades))
	return sc
}

// EstimatePassAtK computes unbiased estimator of pass@k given n trials and c successes:
// pass@k = 1.0 - (n - c choose k) / (n choose k).
func EstimatePassAtK(n, c, k int) float64 {
	if c == 0 {
		return 0.0
	}
	if n-c < k {
		return 1.0
	}
	if k <= 0 || n <= 0 {
		return 0.0
	}

	prod := 1.0
	for i := 0; i < k; i++ {
		prod *= float64(n-c-i) / float64(n-i)
	}
	return 1.0 - prod
}

// FormatScorecard formats a Scorecard as a compact text summary.
func FormatScorecard(sc Scorecard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Eval Scorecard: %d/%d passed (%.1f%%)\n", sc.Passed, sc.Total, sc.PassRate*100)
	if sc.PassAtK > 0 || sc.PassAllK > 0 {
		fmt.Fprintf(&b, "  Multi-Trial Metrics: pass@k=%.3f, pass^k=%.3f\n", sc.PassAtK, sc.PassAllK)
	}
	for _, g := range sc.Grades {
		status := "FAIL"
		if g.Passed {
			status = "PASS"
		}
		fmt.Fprintf(&b, "  [%s] %s (tools=%v order=%v symbols=%v verified=%v witness=%v anti_terms=%v keywords=%v dur=%s)\n",
			status, g.CaseID, g.ToolCalls, g.ToolOrderOK, g.SymbolsOK, g.VerifiedOK, g.WitnessMatchOK, g.AntiTermsOK, g.SubstringsOK, g.Duration.Round(time.Millisecond))
		if len(g.WitnessErrors) > 0 {
			fmt.Fprintf(&b, "       witness_errors: %v\n", g.WitnessErrors)
		}
	}
	return b.String()
}

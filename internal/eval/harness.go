package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// LiveCase defines one end-to-end agent evaluation scenario loaded from JSON.
type LiveCase struct {
	ID                       string   `json:"id"`
	Prompt                   string   `json:"prompt"`
	RequireCodeVerified      bool     `json:"require_code_verified"`
	RequiredSymbols          []string `json:"required_symbols"`
	RequiredAnswerSubstrings []string `json:"required_answer_substrings"`
	ForbiddenAntiTerms       []string `json:"forbidden_anti_terms"`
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
	Passed          bool          `json:"passed"`
	ToolOrderOK     bool          `json:"tool_order_ok"`
	SymbolsOK       bool          `json:"symbols_ok"`
	VerifiedOK      bool          `json:"verified_ok"`
	AntiTermsOK     bool          `json:"anti_terms_ok"`
	SubstringsOK    bool          `json:"substrings_ok"`
	ToolCalls       []string      `json:"tool_calls"`
	FoundAntiTerms  []string      `json:"found_anti_terms,omitempty"`
	MissingSymbols  []string      `json:"missing_symbols,omitempty"`
	MissingKeywords []string      `json:"missing_keywords,omitempty"`
	Duration        time.Duration `json:"duration"`
	FinalAnswer     string        `json:"final_answer"`
}

// Scorecard summarizes a batch of evaluated cases.
type Scorecard struct {
	Total  int         `json:"total"`
	Passed int         `json:"passed"`
	Grades []CaseGrade `json:"grades"`
}

// LoadLiveCases reads and validates a JSON slice of LiveCase definitions.
func LoadLiveCases(path string) ([]LiveCase, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read eval cases %q: %w", path, err)
	}
	var cases []LiveCase
	if err := json.Unmarshal(raw, &cases); err != nil {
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

// GradeTrajectory scores one agent run against a LiveCase rubric.
func GradeTrajectory(c LiveCase, trace []ToolTraceEvent, finalAnswer string, dur time.Duration) CaseGrade {
	g := CaseGrade{
		CaseID:      c.ID,
		Duration:    dur,
		FinalAnswer: finalAnswer,
	}

	firstTraverse := -1
	firstRunGo := -1
	verifiedRunObserved := false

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

	g.Passed = g.ToolOrderOK && g.SymbolsOK && g.VerifiedOK && g.AntiTermsOK && g.SubstringsOK
	return g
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
	return sc
}

// FormatScorecard formats a Scorecard as a compact text summary.
func FormatScorecard(sc Scorecard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Eval Scorecard: %d/%d passed\n", sc.Passed, sc.Total)
	for _, g := range sc.Grades {
		status := "FAIL"
		if g.Passed {
			status = "PASS"
		}
		fmt.Fprintf(&b, "  [%s] %s (tools=%v order=%v symbols=%v verified=%v anti_terms=%v keywords=%v dur=%s)\n",
			status, g.CaseID, g.ToolCalls, g.ToolOrderOK, g.SymbolsOK, g.VerifiedOK, g.AntiTermsOK, g.SubstringsOK, g.Duration.Round(time.Millisecond))
	}
	return b.String()
}

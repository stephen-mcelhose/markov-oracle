package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/adkagent"
	"github.com/stephen-mcelhose/markov-oracle/internal/eval"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

const (
	defaultDatasetPath    = "evals/benchmark_100.json"
	defaultProvenancePath = "data/provenance.jsonl"
)

type invocationMode int

const (
	modeLauncher invocationMode = iota
	modeAdHocPrompt
	modeTrainAndImprove
	modeExportGraph
)

type trainConfig struct {
	optimizeFor     string
	split           string
	datasetPath     string
	evalMode        string // oracle | baseline | compare
	limit           int
	iterations      int
	minTrajectories int
	applyCypher     bool
	seedFacts       bool
	provenanceDB    string
	evalHoldout     bool
	failFast        bool
	maxFailures     int
	caseTimeout     time.Duration
	outPath         string
}

type trainSummaryReport struct {
	DatasetPath          string                          `json:"dataset_path"`
	OptimizeFor          string                          `json:"optimize_for"`
	Split                string                          `json:"split"`
	Mode                 string                          `json:"mode"`
	CasesEvaluated       int                             `json:"cases_evaluated"`
	Iterations           int                             `json:"iterations"`
	OracleScorecard      *eval.Scorecard                 `json:"oracle_scorecard,omitempty"`
	BaselineScorecard    *eval.Scorecard                 `json:"baseline_scorecard,omitempty"`
	HoldoutBefore        *eval.Scorecard                 `json:"holdout_before,omitempty"`
	HoldoutAfter         *eval.Scorecard                 `json:"holdout_after,omitempty"`
	HoldoutPassRateDelta float64                         `json:"holdout_pass_rate_delta,omitempty"`
	HoldoutAvgToolsDelta float64                         `json:"holdout_avg_tools_delta,omitempty"`
	Optimization         *selfimprove.OptimizationReport `json:"optimization,omitempty"`
	AppliedShortcuts     int                             `json:"applied_shortcuts"`
}

func classifyInvocation(remainingArgs []string) invocationMode {
	if len(remainingArgs) == 0 {
		return modeLauncher
	}
	first := remainingArgs[0]
	switch first {
	case "console", "web", "api", "webui":
		return modeLauncher
	case "train-and-improve":
		return modeTrainAndImprove
	case "export-graph":
		return modeExportGraph
	default:
		return modeAdHocPrompt
	}
}

func runExportGraph(cfg cliConfig, args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("markov-oracle export-graph", flag.ContinueOnError)
	fs.SetOutput(errOut)
	provDB := fs.String("provenance-db", "", "optional Relate provenance database path")
	wrapMD := fs.Bool("markdown", false, "wrap diagram in ```mermaid code block for previewing in markdown files")
	big := fs.Bool("big", false, "add sizing directives (useMaxWidth: false, 16px font) so diagram renders large and readable")
	direction := fs.String("direction", "LR", "graph direction: LR (left-to-right), TD / TB (top-down)")
	maxSessions := fs.Int("max-sessions", 10, "maximum provenance sessions to include in diagram")
	if err := fs.Parse(args); err != nil {
		return err
	}
	opts := graph.ExportTopologyOptions{
		WrapMarkdown: *wrapMD,
		Big:          *big || *wrapMD,
		Direction:    *direction,
		MaxSessions:  *maxSessions,
	}
	diagram, err := graph.ExportTopologyMermaidWithOptions(cfg.dbPath, *provDB, opts)
	if err != nil {
		return err
	}
	fmt.Fprint(out, diagram)
	return nil
}

func parseAdHocArgs(args []string, errOut io.Writer) (sessionID, prompt string, err error) {
	fs := flag.NewFlagSet("markov-oracle prompt", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.StringVar(&sessionID, "session", "", "session ID for provenance continuity")
	if err := fs.Parse(args); err != nil {
		return "", "", err
	}
	prompt = strings.TrimSpace(strings.Join(fs.Args(), " "))
	if prompt == "" {
		return "", "", errors.New("prompt MUST be non-empty")
	}
	if strings.TrimSpace(sessionID) == "" {
		sessionID = fmt.Sprintf("cli-%d", time.Now().UTC().UnixNano())
	}
	return strings.TrimSpace(sessionID), prompt, nil
}

func parseTrainFlags(args []string, errOut io.Writer) (trainConfig, error) {
	tc := trainConfig{
		optimizeFor:     "all",
		split:           "train",
		datasetPath:     defaultDatasetPath,
		evalMode:        "oracle",
		limit:           0,
		iterations:      1,
		minTrajectories: selfimprove.StrictMinTrajectoriesThreshold,
		caseTimeout:     45 * time.Second,
	}
	fs := flag.NewFlagSet("markov-oracle train-and-improve", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.StringVar(&tc.optimizeFor, "optimize-for", tc.optimizeFor, "difficulty filter: simple|medium|hard|all")
	fs.StringVar(&tc.split, "split", tc.split, "dataset split filter: train|holdout|all")
	fs.StringVar(&tc.datasetPath, "dataset", tc.datasetPath, "path to benchmark dataset JSON")
	fs.StringVar(&tc.evalMode, "mode", tc.evalMode, "evaluation mode: oracle|baseline|compare")
	fs.IntVar(&tc.limit, "limit", tc.limit, "optional cap on number of cases to execute (0 = all)")
	fs.IntVar(&tc.iterations, "iterations", tc.iterations, "number of training/optimization iterations")
	fs.IntVar(&tc.minTrajectories, "min-trajectories", tc.minTrajectories, "minimum trajectory threshold before applying graph mutations")
	fs.BoolVar(&tc.applyCypher, "apply-cypher", false, "apply top-K guarded [:SEE_ALSO] edges to Relate DB")
	fs.BoolVar(&tc.seedFacts, "seed-facts", false, "seed empirical (:Fact)-[:APPLIES_TO]->(:Symbol) operational facts into Relate DB before running")
	fs.StringVar(&tc.provenanceDB, "provenance-db", "", "optional Relate DB path to persist (Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol) provenance")
	fs.BoolVar(&tc.evalHoldout, "eval-holdout", false, "evaluate holdout split before and after applying shortcuts to measure empirical delta")
	fs.BoolVar(&tc.failFast, "fail-fast", false, "stop execution early after the first failed case")
	fs.IntVar(&tc.maxFailures, "max-failures", 0, "stop execution early after N failed cases (0 = disabled)")
	fs.DurationVar(&tc.caseTimeout, "case-timeout", 45*time.Second, "per-case timeout deadline (e.g. 30s, 45s)")
	fs.StringVar(&tc.outPath, "out", "", "optional path to write JSON summary report")

	if err := fs.Parse(args); err != nil {
		return trainConfig{}, err
	}
	if tc.failFast && tc.maxFailures <= 0 {
		tc.maxFailures = 1
	}
	switch strings.ToLower(tc.optimizeFor) {
	case "simple", "medium", "hard", "all":
		tc.optimizeFor = strings.ToLower(tc.optimizeFor)
	default:
		return trainConfig{}, fmt.Errorf("invalid --optimize-for %q: MUST be simple|medium|hard|all", tc.optimizeFor)
	}
	switch strings.ToLower(tc.split) {
	case "train", "holdout", "all":
		tc.split = strings.ToLower(tc.split)
	default:
		return trainConfig{}, fmt.Errorf("invalid --split %q: MUST be train|holdout|all", tc.split)
	}
	switch strings.ToLower(tc.evalMode) {
	case "oracle", "baseline", "compare":
		tc.evalMode = strings.ToLower(tc.evalMode)
	default:
		return trainConfig{}, fmt.Errorf("invalid --mode %q: MUST be oracle|baseline|compare", tc.evalMode)
	}
	if tc.iterations < 1 {
		tc.iterations = 1
	}
	return tc, nil
}

func runAdHocPrompt(ctx context.Context, cfg cliConfig, llm model.LLM, svc *tools.Service, args []string, out, errOut io.Writer) error {
	sessionID, prompt, err := parseAdHocArgs(args, errOut)
	if err != nil {
		return err
	}

	ag, err := adkagent.New(adkagent.Config{
		Model:               llm,
		Service:             svc,
		UseGeminiURLContext: false,
		Guardrails: adkagent.GuardrailConfig{
			RequireTraverseBeforeRun: true,
		},
	})
	if err != nil {
		return fmt.Errorf("create oracle agent: %w", err)
	}

	answer, _, err := executeAgentTurn(provenance.WithSessionID(ctx, sessionID), ag, "markov-oracle-cli", sessionID, prompt)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, answer)
	return nil
}

func runTrainAndImprove(ctx context.Context, cfg cliConfig, llm model.LLM, args []string, out, errOut io.Writer) error {
	tc, err := parseTrainFlags(args, errOut)
	if err != nil {
		return err
	}

	allCases, err := eval.LoadLiveCases(tc.datasetPath)
	if err != nil {
		return fmt.Errorf("load benchmark dataset: %w", err)
	}
	if tc.seedFacts {
		seeded, sErr := graph.ApplyOperationalFacts(cfg.dbPath, graph.DefaultEmpiricalFacts())
		if sErr != nil {
			return fmt.Errorf("seed operational facts into %q: %w", cfg.dbPath, sErr)
		}
		routersSeeded, rErr := graph.ApplyTopicRouters(cfg.dbPath, graph.DefaultTopicRouters())
		if rErr != nil {
			return fmt.Errorf("seed topic routers into %q: %w", cfg.dbPath, rErr)
		}
		fmt.Fprintf(errOut, "[train-and-improve] seeded %d (:Fact) node(s) and %d (:TopicRouter) hub edge(s) into %s\n", seeded, routersSeeded, cfg.dbPath)
	}
	selected := eval.FilterCases(allCases, tc.optimizeFor, tc.split)
	if tc.limit > 0 && tc.limit < len(selected) {
		selected = selected[:tc.limit]
	}
	if len(selected) == 0 {
		return fmt.Errorf("no benchmark cases matched --optimize-for=%s --split=%s", tc.optimizeFor, tc.split)
	}

	provStore, err := provenance.NewFileStore(cfg.provenancePath, 5000)
	if err != nil {
		return fmt.Errorf("open provenance ledger %q: %w", cfg.provenancePath, err)
	}

	codeRunner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: cfg.markovDir,
	})
	if err != nil {
		return fmt.Errorf("configure sandbox runner: %w", err)
	}

	summary := trainSummaryReport{
		DatasetPath:    tc.datasetPath,
		OptimizeFor:    tc.optimizeFor,
		Split:          tc.split,
		Mode:           tc.evalMode,
		CasesEvaluated: len(selected),
		Iterations:     tc.iterations,
	}

	var plainAgent agent.Agent
	if tc.evalMode == "baseline" || tc.evalMode == "compare" {
		plainAgent, err = llmagent.New(llmagent.Config{
			Name:        "plain_llm_baseline",
			Description: "Plain Gemini baseline without knowledge graph or Go sandbox tools.",
			Model:       llm,
			Instruction: "You are a Markov chain assistant. Answer the user's question directly and concisely.",
		})
		if err != nil {
			return fmt.Errorf("create plain baseline agent: %w", err)
		}
	}

	var holdoutCases []eval.LiveCase
	if tc.evalHoldout {
		holdoutCases = eval.FilterCases(allCases, tc.optimizeFor, "holdout")
		if tc.limit > 0 && tc.limit < len(holdoutCases) {
			holdoutCases = holdoutCases[:tc.limit]
		}
		if len(holdoutCases) > 0 {
			fmt.Fprintf(errOut, "[train-and-improve] running BEFORE holdout eval (%d cases)\n", len(holdoutCases))
			beforeSC, hErr := runOracleEvalBatch(ctx, cfg, llm, codeRunner, nil, holdoutCases, "holdout-before", tc.caseTimeout, tc.maxFailures, errOut)
			if hErr != nil {
				return fmt.Errorf("holdout before eval: %w", hErr)
			}
			summary.HoldoutBefore = &beforeSC
		}
	}

	for iterIdx := 1; iterIdx <= tc.iterations; iterIdx++ {
		fmt.Fprintf(errOut, "[train-and-improve] iteration %d/%d (%d cases, mode=%s, difficulty=%s, split=%s)\n",
			iterIdx, tc.iterations, len(selected), tc.evalMode, tc.optimizeFor, tc.split)

		var oracleSC eval.Scorecard

		if tc.evalMode == "oracle" || tc.evalMode == "compare" {
			var batchErr error
			oracleSC, batchErr = runOracleEvalBatch(ctx, cfg, llm, codeRunner, provStore, selected, fmt.Sprintf("train-iter%d", iterIdx), tc.caseTimeout, tc.maxFailures, errOut)
			if batchErr != nil {
				return batchErr
			}
			summary.OracleScorecard = &oracleSC
			fmt.Fprintln(out, "\n=== Neuro-Symbolic Oracle Scorecard ===")
			fmt.Fprint(out, eval.FormatScorecard(oracleSC))
		}

		if tc.evalMode == "baseline" || tc.evalMode == "compare" {
			sc := runBaselineEvalBatch(ctx, plainAgent, selected, iterIdx, tc.caseTimeout, tc.maxFailures, errOut)
			if sc.Total > 0 {
				summary.BaselineScorecard = &sc
				fmt.Fprintln(out, "\n=== Plain-LLM Baseline Scorecard ===")
				fmt.Fprint(out, eval.FormatScorecard(sc))
			}
		}

		if tc.evalMode == "oracle" || tc.evalMode == "compare" {
			optReport, optErr := runSelfImprovementCycle(cfg.dbPath, tc, provStore, out, errOut, iterIdx)
			if optErr != nil {
				return optErr
			}
			summary.Optimization = optReport
			if optReport != nil && tc.applyCypher && !optReport.InsufficientSampleSize {
				summary.AppliedShortcuts += len(optReport.Suggestions)
			}
		}
	}

	if tc.evalHoldout && len(holdoutCases) > 0 {
		fmt.Fprintf(errOut, "[train-and-improve] running AFTER holdout eval (%d cases)\n", len(holdoutCases))
		afterSC, hErr := runOracleEvalBatch(ctx, cfg, llm, codeRunner, nil, holdoutCases, "holdout-after", tc.caseTimeout, tc.maxFailures, errOut)
		if hErr != nil {
			return fmt.Errorf("holdout after eval: %w", hErr)
		}
		summary.HoldoutAfter = &afterSC
		if summary.HoldoutBefore != nil {
			summary.HoldoutPassRateDelta = afterSC.PassRate - summary.HoldoutBefore.PassRate
			summary.HoldoutAvgToolsDelta = avgToolCalls(afterSC) - avgToolCalls(*summary.HoldoutBefore)
			fmt.Fprintf(out, "\n=== Holdout Before vs After Delta ===\n")
			fmt.Fprintf(out, "Pass Rate: %.1f%% -> %.1f%% (delta %+.1f%%)\n",
				summary.HoldoutBefore.PassRate*100, afterSC.PassRate*100, summary.HoldoutPassRateDelta*100)
			fmt.Fprintf(out, "Avg Tool Calls: %.2f -> %.2f (delta %+.2f)\n",
				avgToolCalls(*summary.HoldoutBefore), avgToolCalls(afterSC), summary.HoldoutAvgToolsDelta)
		}
	}

	if tc.outPath != "" {
		if err := os.MkdirAll(filepath.Dir(tc.outPath), 0o755); err != nil {
			return fmt.Errorf("create report dir: %w", err)
		}
		raw, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal report: %w", err)
		}
		if err := os.WriteFile(tc.outPath, append(raw, '\n'), 0o644); err != nil {
			return fmt.Errorf("write report %q: %w", tc.outPath, err)
		}
		fmt.Fprintf(errOut, "[train-and-improve] wrote JSON report to %s\n", tc.outPath)
	}
	return nil
}

func runBaselineEvalBatch(
	ctx context.Context,
	plainAgent agent.Agent,
	selected []eval.LiveCase,
	iterIdx int,
	caseTimeout time.Duration,
	maxFailures int,
	errOut io.Writer,
) eval.Scorecard {
	var baselineGrades []eval.CaseGrade
	baselineFails := 0
	turnTimeout := caseTimeout
	if turnTimeout <= 0 {
		turnTimeout = 45 * time.Second
	}

	for i, c := range selected {
		sid := fmt.Sprintf("baseline-iter%d-%s-%d", iterIdx, c.ID, time.Now().UTC().UnixNano())
		turnCtx, cancel := context.WithTimeout(ctx, turnTimeout)
		start := time.Now()
		ans, _, runErr := executeAgentTurn(turnCtx, plainAgent, "markov-oracle-baseline", sid, c.Prompt)
		cancel()
		if runErr != nil {
			fmt.Fprintf(errOut, "  [baseline %d/%d] %s ERROR: %v\n", i+1, len(selected), c.ID, runErr)
			ans = ""
		}
		g := eval.GradeBaselineAnswer(c, ans, time.Since(start))
		baselineGrades = append(baselineGrades, g)
		fmt.Fprintf(errOut, "  [baseline %d/%d] %s pass=%v symbols=%v anti_terms=%v dur=%s\n",
			i+1, len(selected), c.ID, g.Passed, g.SymbolsOK, g.AntiTermsOK, g.Duration.Round(time.Millisecond))
		if !g.Passed {
			baselineFails++
			if maxFailures > 0 && baselineFails >= maxFailures {
				fmt.Fprintf(errOut, "[train-and-improve] early bail: baseline reached %d failure(s); stopping baseline early (%d/%d evaluated)\n",
					baselineFails, len(baselineGrades), len(selected))
				break
			}
		}
	}
	return eval.BuildScorecard(baselineGrades)
}

func runSelfImprovementCycle(
	dbPath string,
	tc trainConfig,
	provStore *provenance.Store,
	out, errOut io.Writer,
	iterIdx int,
) (*selfimprove.OptimizationReport, error) {
	opts := selfimprove.StrictAnalyzeOptions()
	opts.MinTrajectories = tc.minTrajectories
	if existing, lErr := graph.ListOptimizerShortcuts(dbPath); lErr == nil {
		opts.ExistingShortcuts = existing
	}

	optReport, optErr := selfimprove.AnalyzeTrajectoriesWithOptions(provStore.Trajectories(), opts)
	if optErr != nil {
		return nil, fmt.Errorf("analyze trajectories: %w", optErr)
	}

	fmt.Fprintf(out, "\n=== Self-Improvement Analysis (Iteration %d) ===\n", iterIdx)
	fmt.Fprintf(out, "Trajectories: %d (min=%d, insufficient_sample_size=%v)\n",
		optReport.TrajectoryCount, optReport.MinTrajectories, optReport.InsufficientSampleSize)
	fmt.Fprintf(out, "Baseline MFPT: %.4f steps | Entropy Rate: %.4f bits\n",
		optReport.BaselineMFPT, optReport.EntropyRateBits)
	fmt.Fprintf(out, "Dominant Strategy: %s | Breakdown: %v\n",
		optReport.DominantStrategy, optReport.StrategyBreakdown)
	fmt.Fprintf(out, "Ranked Suggestions: %d | Advisory Prunes: %d\n",
		len(optReport.Suggestions), len(optReport.PruneSuggestions))

	if len(optReport.RankedImprovements) > 0 {
		fmt.Fprintf(out, "\nRanked Improvement Strategies:\n")
		for rank, imp := range optReport.RankedImprovements {
			fmt.Fprintf(out, "  #%d [%s] %s (score=%.2f)\n", rank+1, imp.Strategy, imp.Title, imp.Score)
			fmt.Fprintf(out, "      Target:  %s\n", imp.Target)
			fmt.Fprintf(out, "      Impact:  %s\n", imp.ExpectedImpact)
			fmt.Fprintf(out, "      Context: %s\n", imp.Rationale)
		}
	}

	if tc.applyCypher {
		if optReport.InsufficientSampleSize {
			fmt.Fprintf(errOut, "[train-and-improve] --apply-cypher skipped: insufficient_sample_size (%d < %d)\n",
				optReport.TrajectoryCount, optReport.MinTrajectories)
		} else if len(optReport.Suggestions) > 0 {
			applied, appErr := graph.ApplyShortcutSuggestions(dbPath, optReport.Suggestions)
			if appErr != nil {
				return nil, fmt.Errorf("apply cypher shortcuts: %w", appErr)
			}
			fmt.Fprintf(out, "Applied %d [:SEE_ALSO] shortcut edge(s) to %s\n", applied, dbPath)
		}
	}

	if strings.TrimSpace(tc.provenanceDB) != "" {
		trajs := provStore.Trajectories()
		if pErr := graph.PersistTrajectoriesToFile(tc.provenanceDB, trajs); pErr != nil {
			fmt.Fprintf(errOut, "[train-and-improve] warning: persist Relate provenance to %q: %v\n", tc.provenanceDB, pErr)
		} else {
			fmt.Fprintf(errOut, "[train-and-improve] persisted %d trajectories to Relate provenance DB %s\n", len(trajs), tc.provenanceDB)
		}
	}
	return optReport, nil
}

func executeAgentTurn(ctx context.Context, ag agent.Agent, appName, userID, prompt string) (string, []eval.ToolTraceEvent, error) {
	sessSvc := session.InMemoryService()
	created, err := sessSvc.Create(ctx, &session.CreateRequest{
		AppName: appName,
		UserID:  userID,
	})
	if err != nil {
		return "", nil, fmt.Errorf("create session: %w", err)
	}

	r, err := runner.New(runner.Config{
		AppName:        appName,
		Agent:          ag,
		SessionService: sessSvc,
	})
	if err != nil {
		return "", nil, fmt.Errorf("create runner: %w", err)
	}

	var trace []eval.ToolTraceEvent
	pendingIdx := make(map[string]int)
	var finalParts []string

	for ev, runErr := range r.Run(ctx, userID, created.Session.ID(), genai.NewContentFromText(prompt, genai.RoleUser), agent.RunConfig{}) {
		if runErr != nil {
			return strings.Join(finalParts, "\n"), trace, runErr
		}
		if ev == nil || ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if p.FunctionCall != nil {
				trace = append(trace, eval.ToolTraceEvent{
					Name: p.FunctionCall.Name,
					Args: p.FunctionCall.Args,
				})
				pendingIdx[p.FunctionCall.ID] = len(trace) - 1
			}
			if p.FunctionResponse != nil {
				if idx, ok := pendingIdx[p.FunctionResponse.ID]; ok && idx < len(trace) {
					trace[idx].Response = p.FunctionResponse.Response
				} else {
					trace = append(trace, eval.ToolTraceEvent{
						Name:     p.FunctionResponse.Name,
						Response: p.FunctionResponse.Response,
					})
				}
			}
			if ev.IsFinalResponse() && p.Text != "" {
				finalParts = append(finalParts, p.Text)
			}
		}
	}
	return strings.Join(finalParts, "\n"), trace, nil
}

func runOracleEvalBatch(
	ctx context.Context,
	cfg cliConfig,
	llm model.LLM,
	codeRunner *sandbox.Runner,
	provStore *provenance.Store,
	cases []eval.LiveCase,
	label string,
	caseTimeout time.Duration,
	maxFailures int,
	errOut io.Writer,
) (eval.Scorecard, error) {
	store, err := graph.OpenReadOnly(cfg.dbPath)
	if err != nil {
		return eval.Scorecard{}, fmt.Errorf("open knowledge graph %q: %w", cfg.dbPath, err)
	}
	defer store.Close()

	svc, err := tools.NewService(store, codeRunner)
	if err != nil {
		return eval.Scorecard{}, fmt.Errorf("create tool service: %w", err)
	}
	svc.SetWebFetchPolicy(tools.WebFetchPolicy{
		AllowedDomains: defaultAllowedWebDomains,
	})
	if provStore != nil {
		svc.SetProvenanceStore(provStore)
	}

	oracleAg, err := adkagent.New(adkagent.Config{
		Model:               llm,
		Service:             svc,
		UseGeminiURLContext: false,
		Guardrails: adkagent.GuardrailConfig{
			RequireTraverseBeforeRun: true,
			MaxRunRetries:            4,
			MaxToolCalls:             10,
		},
	})
	if err != nil {
		return eval.Scorecard{}, fmt.Errorf("create oracle agent: %w", err)
	}

	grades := make([]eval.CaseGrade, 0, len(cases))
	failedCount := 0
	turnTimeout := caseTimeout
	if turnTimeout <= 0 {
		turnTimeout = 45 * time.Second
	}

	for i, c := range cases {
		sid := fmt.Sprintf("%s-%s-%d", label, c.ID, time.Now().UTC().UnixNano())
		turnCtx, cancel := context.WithTimeout(provenance.WithSessionID(ctx, sid), turnTimeout)
		start := time.Now()
		ans, trace, runErr := executeAgentTurn(turnCtx, oracleAg, "markov-oracle-"+label, sid, c.Prompt)
		cancel()
		if runErr != nil {
			fmt.Fprintf(errOut, "  [%s %d/%d] %s ERROR: %v\n", label, i+1, len(cases), c.ID, runErr)
			ans = ""
		}
		g := eval.GradeTrajectory(c, trace, ans, time.Since(start))
		grades = append(grades, g)
		fmt.Fprintf(errOut, "  [%s %d/%d] %s pass=%v tools=%d dur=%s\n",
			label, i+1, len(cases), c.ID, g.Passed, len(g.ToolCalls), g.Duration.Round(time.Millisecond))

		for _, ev := range trace {
			if ev.Name == "run_markov_go" {
				if stderr, ok := ev.Response["stderr"].(string); ok && strings.TrimSpace(stderr) != "" {
					first := strings.Split(strings.TrimSpace(stderr), "\n")[0]
					if len(first) > 120 {
						first = first[:120] + "..."
					}
					fmt.Fprintf(errOut, "       [run_markov_go stderr] %s\n", first)
				}
				if errMsg, ok := ev.Response["error"].(string); ok && strings.TrimSpace(errMsg) != "" {
					fmt.Fprintf(errOut, "       [run_markov_go error] %s\n", errMsg)
				}
			}
		}

		if !g.Passed {
			failedCount++
			if maxFailures > 0 && failedCount >= maxFailures {
				fmt.Fprintf(errOut, "[train-and-improve] early bail: reached %d failure(s); stopping %s early (%d/%d evaluated)\n",
					failedCount, label, len(grades), len(cases))
				break
			}
		}
	}
	return eval.BuildScorecard(grades), nil
}

func avgToolCalls(sc eval.Scorecard) float64 {
	if len(sc.Grades) == 0 {
		return 0
	}
	total := 0
	for _, g := range sc.Grades {
		total += len(g.ToolCalls)
	}
	return float64(total) / float64(len(sc.Grades))
}

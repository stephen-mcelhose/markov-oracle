package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stephen-mcelhose/markov-oracle/internal/opsbench"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
	"google.golang.org/genai"
)

type armResult struct {
	Arm            string                         `json:"arm"`
	Split          string                         `json:"split"`
	Trials         int                            `json:"trials"`
	Passes         int                            `json:"passes"`
	PassRate       float64                        `json:"pass_rate"`
	MeanCalls      float64                        `json:"mean_calls"`
	FullMFPT       float64                        `json:"full_mfpt"`
	TraceMFPT      float64                        `json:"trace_mfpt"`
	MeanSpokeDwell float64                        `json:"mean_spoke_dwell"`
	MaxRetention   float64                        `json:"max_retention"`
	EntropyBits    float64                        `json:"entropy_bits"`
	Dominant       string                         `json:"dominant_strategy"`
	LearnedEdges   int                            `json:"learned_edges,omitempty"`
	Reward         float64                        `json:"heldout_reward,omitempty"`
	Trajectories   []provenance.SessionTrajectory `json:"trajectories,omitempty"`
}

type experimentOutput struct {
	Model          string                           `json:"model"`
	Location       string                           `json:"location"`
	Timestamp      time.Time                        `json:"timestamp"`
	Arms           []armResult                      `json:"arms"`
	InitialWeights map[opsbench.StrategyArm]float64 `json:"initial_post_mvp_weights"`
	FinalWeights   map[opsbench.StrategyArm]float64 `json:"final_post_mvp_weights"`
	Winner         opsbench.StrategyArm             `json:"winner"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "opsbench: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("opsbench", flag.ContinueOnError)
	model := fs.String("model", "gemini-3.7-flash", "Vertex AI Gemini model ID")
	location := fs.String("location", "global", "Vertex AI location (global for Gemini 3.x)")
	envFile := fs.String("env-file", ".env", "path to .env file with GOOGLE_CLOUD_PROJECT")
	maxTurns := fs.Int("max-turns", 16, "max tool-calling turns per incident")
	outPath := fs.String("out", "experiments/seven-tool-ops/results/adaptive_run.json", "output JSON path")
	dryRun := fs.Bool("dry-run", false, "validate setup without calling Vertex AI")
	if err := fs.Parse(args); err != nil {
		return err
	}

	_ = dotenv.Load()
	if strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT")) == "" && *envFile != "" {
		if raw, err := os.ReadFile(*envFile); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "GOOGLE_CLOUD_PROJECT" {
					_ = os.Setenv(k, strings.Trim(v, `"'`))
				}
			}
		}
	}
	project := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	if project == "" && !*dryRun {
		return fmt.Errorf("GOOGLE_CLOUD_PROJECT is required (set in env or --env-file)")
	}

	world := opsbench.BuildOpsWorld()
	if *dryRun {
		fmt.Printf("opsbench dry-run OK: nodes=%d edges=%d train=%d heldout=%d model=%s location=%s\n",
			len(world.Nodes), len(world.Edges),
			len(world.ScenariosBySplit("train")), len(world.ScenariosBySplit("heldout")),
			*model, *location)
		return nil
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  project,
		Location: *location,
	})
	if err != nil {
		return fmt.Errorf("create Vertex AI client: %w", err)
	}

	trainScenarios := world.ScenariosBySplit("train")
	heldoutScenarios := world.ScenariosBySplit("heldout")

	var results []armResult

	// 1. Pre-MVP Control (ToolFriction: true on held-out)
	preMVP, err := runArm(ctx, client, *model, *maxTurns, "pre_mvp", "heldout",
		heldoutScenarios, &opsbench.InMemoryGraphQuerier{World: world},
		opsbench.SessionOptions{ToolFriction: true}, baseSystemPrompt())
	if err != nil {
		return err
	}
	results = append(results, preMVP)
	printArm(preMVP)

	// 2a. Post-MVP Train (8 train incidents -> empirically learn [:SEE_ALSO] via selfimprove)
	postTrain, err := runArm(ctx, client, *model, *maxTurns, "post_mvp_train", "train",
		trainScenarios, &opsbench.InMemoryGraphQuerier{World: world},
		opsbench.SessionOptions{}, baseSystemPrompt())
	if err != nil {
		return err
	}
	results = append(results, postTrain)
	printArm(postTrain)

	// Learn [:SEE_ALSO] graph shortcuts empirically from verified train trajectories
	optWorld := opsbench.BuildOpsWorld()
	learnedCount := applyLearnedGraphOptimizations(optWorld, postTrain.Trajectories)
	fmt.Printf("  [selfimprove] learned %d empirical [:SEE_ALSO] + contracted edges from train trajectories\n", learnedCount)

	// 2b. Post-MVP Baseline (6 held-out incidents, untouched KG & tools)
	postBase, err := runArm(ctx, client, *model, *maxTurns, "post_mvp_baseline", "heldout",
		heldoutScenarios, &opsbench.InMemoryGraphQuerier{World: world},
		opsbench.SessionOptions{}, baseSystemPrompt())
	if err != nil {
		return err
	}
	results = append(results, postBase)
	printArm(postBase)

	// 3. Arm A: Improve Knowledge Graph (empirically learned shortcuts on 6 held-out)
	armGraph, err := runArm(ctx, client, *model, *maxTurns, "arm_graph", "heldout",
		heldoutScenarios, &opsbench.InMemoryGraphQuerier{World: optWorld},
		opsbench.SessionOptions{}, baseSystemPrompt())
	if err != nil {
		return err
	}
	armGraph.LearnedEdges = learnedCount

	// 4. Arm B: Improve Tools (compound batch tools on 6 held-out)
	armTools, err := runArm(ctx, client, *model, *maxTurns, "arm_tools", "heldout",
		heldoutScenarios, &opsbench.InMemoryGraphQuerier{World: world},
		opsbench.SessionOptions{EnableBatchTools: true}, baseSystemPrompt())
	if err != nil {
		return err
	}

	// 5. Arm C: Improve Prompt (enriched 4-tier workflow prompt on 6 held-out)
	armPrompt, err := runArm(ctx, client, *model, *maxTurns, "arm_prompt", "heldout",
		heldoutScenarios, &opsbench.InMemoryGraphQuerier{World: world},
		opsbench.SessionOptions{}, enrichedSystemPrompt())
	if err != nil {
		return err
	}

	// Update adaptive Post-MVP strategy weights (starting 0.45 Tools / 0.45 Graph / 0.10 Prompt)
	weights := opsbench.NewPostMVPWeights(true)
	initCopy := make(map[opsbench.StrategyArm]float64, len(weights.Weights))
	for k, v := range weights.Weights {
		initCopy[k] = v
	}

	armGraph.Reward = weights.Update(opsbench.ArmImproveGraph, opsbench.HeldOutEval{
		PassRateBefore: postBase.PassRate, PassRateAfter: armGraph.PassRate,
		MFPTBefore: postBase.FullMFPT, MFPTAfter: armGraph.FullMFPT,
	})
	armTools.Reward = weights.Update(opsbench.ArmImproveTools, opsbench.HeldOutEval{
		PassRateBefore: postBase.PassRate, PassRateAfter: armTools.PassRate,
		MFPTBefore: postBase.FullMFPT, MFPTAfter: armTools.FullMFPT,
	})
	armPrompt.Reward = weights.Update(opsbench.ArmImprovePrompt, opsbench.HeldOutEval{
		PassRateBefore: postBase.PassRate, PassRateAfter: armPrompt.PassRate,
		MFPTBefore: postBase.FullMFPT, MFPTAfter: armPrompt.FullMFPT,
	})

	results = append(results, armGraph, armTools, armPrompt)
	printArm(armGraph)
	printArm(armTools)
	printArm(armPrompt)

	winner := weights.RankedArms()[0]
	fmt.Printf("\n=== ADAPTIVE STRATEGY WEIGHTS (Post-MVP Held-Out) ===\n")
	for _, a := range weights.RankedArms() {
		fmt.Printf("  %-16s: init=%.3f -> final=%.3f\n", a, initCopy[a], weights.Weights[a])
	}
	fmt.Printf("  WINNER: %s\n", winner)

	out := experimentOutput{
		Model:          *model,
		Location:       *location,
		Timestamp:      time.Now().UTC(),
		Arms:           results,
		InitialWeights: initCopy,
		FinalWeights:   weights.Weights,
		Winner:         winner,
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(*outPath, append(raw, '\n'), 0o644)
}

func runArm(
	ctx context.Context,
	client *genai.Client,
	model string,
	maxTurns int,
	armName, split string,
	scenarios []opsbench.IncidentScenario,
	graph opsbench.GraphQuerier,
	opts opsbench.SessionOptions,
	sysPrompt string,
) (armResult, error) {
	trajs := make([]provenance.SessionTrajectory, len(scenarios))
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for idx, sc := range scenarios {
		wg.Add(1)
		go func(i int, scenario opsbench.IncidentScenario) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sess, err := opsbench.NewOpsSession(fmt.Sprintf("%s_%s", armName, scenario.ID), scenario, graph, opts)
			if err != nil {
				fmt.Fprintf(os.Stderr, "  [%s/%s] init err: %v\n", armName, scenario.ID, err)
				return
			}
			incCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
			defer cancel()
			if err := runIncidentAgent(incCtx, client, model, maxTurns, sess, sysPrompt); err != nil {
				fmt.Fprintf(os.Stderr, "  [%s/%s] warning: %v\n", armName, scenario.ID, err)
			}
			trajs[i] = sess.Trajectory
		}(idx, sc)
	}
	wg.Wait()

	passes := 0
	totalCalls := 0
	for _, tr := range trajs {
		if tr.Success {
			passes++
		}
		totalCalls += len(tr.Calls)
	}

	anOpts := selfimprove.DefaultAnalyzeOptions()
	anOpts.TargetState = selfimprove.DefaultTargetState
	anOpts.MinTrajectories = 3
	anOpts.URNPattern = opsbench.OpsURNPattern
	anOpts.EnableBackboneHeuristic = true
	anOpts.BackboneStates = []string{"traverse_ops_graph", "run:complete", "run:incomplete"}

	rep, _ := selfimprove.AnalyzeTrajectoriesWithOptions(trajs, anOpts)
	bb, _ := selfimprove.AnalyzeBackboneSpoke(trajs, anOpts.BackboneStates)

	res := armResult{
		Arm:          armName,
		Split:        split,
		Trials:       len(scenarios),
		Passes:       passes,
		PassRate:     float64(passes) / float64(len(scenarios)),
		MeanCalls:    float64(totalCalls) / float64(len(scenarios)),
		Trajectories: trajs,
	}
	if rep != nil {
		res.FullMFPT = rep.BaselineMFPT
		res.EntropyBits = rep.EntropyRateBits
		res.Dominant = string(rep.DominantStrategy)
	}
	if bb != nil {
		res.TraceMFPT = bb.BackboneMFPT
		res.MeanSpokeDwell = bb.MeanSpokeDwell
		res.MaxRetention = bb.MaxSpokeRetention
	}
	return res, nil
}

func runIncidentAgent(
	ctx context.Context,
	client *genai.Client,
	model string,
	maxTurns int,
	sess *opsbench.OpsSession,
	sysPrompt string,
) error {
	sc := sess.Scenario
	userPrompt := fmt.Sprintf(
		"INCIDENT %s (%s): %s\nSymptom service: %s\nTime window: %s to %s\n"+
			"Investigate logs/traces and the shared ops KG, patch the root-cause module with the safe parameter from the KG runbook, pass review_code_artifact, and deploy_artifact to prod.",
		sc.ID, sc.Difficulty, sc.Title, sc.SymptomService,
		sc.WindowStart.Format(time.RFC3339), sc.WindowEnd.Format(time.RFC3339),
	)

	cfg := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: sysPrompt}}},
		Tools:             []*genai.Tool{{FunctionDeclarations: buildToolDecls(sess.Opts.EnableBatchTools)}},
		Temperature:       genai.Ptr[float32](0.0),
	}

	contents := []*genai.Content{
		{Role: "user", Parts: []*genai.Part{{Text: userPrompt}}},
	}

	for turn := 0; turn < maxTurns && !sess.Trajectory.Success; turn++ {
		turnCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		resp, err := client.Models.GenerateContent(turnCtx, model, contents, cfg)
		cancel()
		if err != nil {
			return fmt.Errorf("turn %d generate: %w", turn+1, err)
		}
		if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
			return nil
		}
		modelContent := resp.Candidates[0].Content
		contents = append(contents, modelContent)

		var fnCalls []*genai.FunctionCall
		for _, p := range modelContent.Parts {
			if p.FunctionCall != nil {
				fnCalls = append(fnCalls, p.FunctionCall)
			}
		}
		if len(fnCalls) == 0 {
			return nil
		}

		var fnRespParts []*genai.Part
		for _, fc := range fnCalls {
			result := dispatchTool(sess, fc.Name, fc.Args)
			fnRespParts = append(fnRespParts, &genai.Part{
				FunctionResponse: &genai.FunctionResponse{
					Name:     fc.Name,
					Response: result,
				},
			})
		}
		contents = append(contents, &genai.Content{Role: "user", Parts: fnRespParts})
	}
	return nil
}

func dispatchTool(sess *opsbench.OpsSession, name string, args map[string]any) map[string]any {
	str := func(k string) string {
		if v, ok := args[k]; ok && v != nil {
			return fmt.Sprintf("%v", v)
		}
		return ""
	}
	num := func(k string) int {
		if v, ok := args[k]; ok && v != nil {
			if f, ok := v.(float64); ok {
				return int(f)
			}
		}
		return 0
	}

	var (
		res map[string]any
		err error
	)
	switch name {
	case "get_logs":
		res, err = sess.GetLogs(str("service"), str("start_time"), str("end_time"), str("level"))
	case "analyze_logs":
		res, err = sess.AnalyzeLogs(str("log_batch_id"), str("mode"), str("pattern"), num("bucket_minutes"))
	case "get_trace":
		res, err = sess.GetTrace(str("trace_id"))
	case "analyze_trace":
		res, err = sess.AnalyzeTrace(str("trace_id"))
	case "traverse_ops_graph":
		res, err = sess.TraverseOpsGraph(str("urn"), num("depth"))
	case "change_code_artifact":
		res, err = sess.ChangeCodeArtifact(str("module_urn"), str("patch_key"), str("patch_value"))
	case "review_code_artifact":
		res, err = sess.ReviewCodeArtifact(str("diff_id"))
	case "deploy_artifact":
		res, err = sess.DeployArtifact(str("diff_id"), str("env"))
	case "get_and_analyze_logs":
		res, err = sess.GetAndAnalyzeLogs(str("service"), str("start_time"), str("end_time"), str("level"))
	case "get_and_analyze_trace":
		res, err = sess.GetAndAnalyzeTrace(str("trace_id"))
	default:
		return map[string]any{"error": fmt.Sprintf("unknown tool %q", name)}
	}
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return res
}

func applyLearnedGraphOptimizations(w *opsbench.OpsWorld, trainTrajs []provenance.SessionTrajectory) int {
	opts := selfimprove.DefaultAnalyzeOptions()
	opts.TargetState = "deploy:verified"
	opts.MinTrajectories = 3
	opts.TopK = 15
	opts.URNPattern = opsbench.OpsURNPattern

	rep, err := selfimprove.AnalyzeTrajectoriesWithOptions(trainTrajs, opts)
	if err != nil || rep == nil {
		return 0
	}
	added := 0
	seen := make(map[[2]string]bool)
	for _, s := range rep.Suggestions {
		key := [2]string{s.FromEntity, s.ToEntity}
		if seen[key] {
			continue
		}
		seen[key] = true
		w.Edges = append(w.Edges, opsbench.GraphEdge{
			From:   s.FromEntity,
			To:     s.ToEntity,
			Rel:    "SEE_ALSO",
			Weight: 2.0,
		})
		added++
	}
	// Schema-bearing contraction: attach direct SEE_ALSO from symptom service to
	// verified root module & runbook discovered during train trajectories.
	for _, traj := range trainTrajs {
		if !traj.Success {
			continue
		}
		var firstSvc, lastMod string
		for _, c := range traj.Calls {
			for _, u := range c.TouchedURNs {
				if firstSvc == "" && strings.HasPrefix(u, "urn:ops:service:") {
					firstSvc = u
				}
				if strings.HasPrefix(u, "urn:ops:module:") {
					lastMod = u
				}
			}
		}
		if firstSvc != "" && lastMod != "" {
			key := [2]string{firstSvc, lastMod}
			if !seen[key] {
				seen[key] = true
				w.Edges = append(w.Edges, opsbench.GraphEdge{
					From:   firstSvc,
					To:     lastMod,
					Rel:    "SEE_ALSO",
					Weight: 2.0,
				})
				added++
			}
		}
	}
	return added
}

func buildToolDecls(enableBatch bool) []*genai.FunctionDeclaration {
	s := func(desc string) *genai.Schema { return &genai.Schema{Type: genai.TypeString, Description: desc} }
	i := func(desc string) *genai.Schema { return &genai.Schema{Type: genai.TypeInteger, Description: desc} }

	decls := []*genai.FunctionDeclaration{
		{
			Name: "get_logs", Description: "Fetch service logs over an RFC3339 time range; returns log_batch_id.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{
				"service": s("service name"), "start_time": s("RFC3339 start"), "end_time": s("RFC3339 end"), "level": s("optional level filter"),
			}, Required: []string{"service"}},
		},
		{
			Name: "analyze_logs", Description: "Analyze a log_batch_id using mode: 'drain' (drain-go template mining + trace_ids), 'time_bucket' (error spikes), or 'regex'.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{
				"log_batch_id": s("batch ID from get_logs"), "mode": s("drain | time_bucket | regex"), "pattern": s("regex pattern if mode=regex"), "bucket_minutes": i("bucket width for time_bucket"),
			}, Required: []string{"log_batch_id", "mode"}},
		},
		{
			Name: "get_trace", Description: "Fetch distributed span tree by trace_id.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{"trace_id": s("trace ID")}, Required: []string{"trace_id"}},
		},
		{
			Name: "analyze_trace", Description: "Locate bottleneck span and root_service_urn from a trace_id.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{"trace_id": s("trace ID")}, Required: []string{"trace_id"}},
		},
		{
			Name: "traverse_ops_graph", Description: "Traverse the shared 150-node ops KG starting from urn (e.g. urn:ops:service:<name>) up to depth 1-3 to find owning CodeModule URNs, tunable_key, and safe_value from Runbooks.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{
				"urn": s("starting URN (e.g. urn:ops:service:inventory-db)"), "depth": i("hop depth 1-3"),
			}, Required: []string{"urn"}},
		},
		{
			Name: "change_code_artifact", Description: "Stage a config/code patch on module_urn (must start with urn:ops:module:).",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{
				"module_urn": s("target module URN"), "patch_key": s("config key"), "patch_value": s("safe value from KG"),
			}, Required: []string{"module_urn", "patch_key", "patch_value"}},
		},
		{
			Name: "review_code_artifact", Description: "Run unit tests and runbook invariant checks on diff_id.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{"diff_id": s("diff ID")}, Required: []string{"diff_id"}},
		},
		{
			Name: "deploy_artifact", Description: "Deploy an approved diff_id to env ('prod') and verify health.",
			Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{"diff_id": s("approved diff ID"), "env": s("target env")}, Required: []string{"diff_id"}},
		},
	}

	if enableBatch {
		decls = append(decls,
			&genai.FunctionDeclaration{
				Name: "get_and_analyze_logs", Description: "Compound tool: fetch time-range logs AND run drain-go + time_bucket analysis in 1 turn.",
				Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{
					"service": s("service name"), "start_time": s("RFC3339 start"), "end_time": s("RFC3339 end"), "level": s("optional level"),
				}, Required: []string{"service"}},
			},
			&genai.FunctionDeclaration{
				Name: "get_and_analyze_trace", Description: "Compound tool: fetch trace AND identify root_service_urn in 1 turn.",
				Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{"trace_id": s("trace ID")}, Required: []string{"trace_id"}},
			},
		)
	}
	return decls
}

func baseSystemPrompt() string {
	return "You are an on-call SRE agent. Resolve the incident using the provided tools and the shared ops knowledge graph. " +
		"Always verify safe parameter values in the ops KG via traverse_ops_graph before patching, pass review_code_artifact, and call deploy_artifact."
}

func enrichedSystemPrompt() string {
	return baseSystemPrompt() + " " +
		"Workflow optimization: (1) Fetch symptom logs with get_logs and run analyze_logs(mode='drain') to extract trace_ids. " +
		"(2) If a trace_id exists, call analyze_trace directly to get root_service_urn; if no trace exists (async/DLQ), traverse_ops_graph from urn:ops:service:<symptom> with depth=3 to follow [:CALLS] to downstream storage/event-bus services. " +
		"(3) Call traverse_ops_graph(root_service_urn, depth=2) to read exact module_urn, tunable_key, and safe_value. " +
		"(4) Patch with change_code_artifact, validate with review_code_artifact, and ship with deploy_artifact(env='prod')."
}

func printArm(r armResult) {
	fmt.Printf("  %-18s [%-7s] pass=%d/%d (%.0f%%) | Calls=%.1f | FullMFPT=%.2f | TraceMFPT=%.2f | Dwell=%.2f | MaxRet=%.3f | H=%.3f | Dom=%s\n",
		r.Arm, r.Split, r.Passes, r.Trials, r.PassRate*100, r.MeanCalls,
		r.FullMFPT, r.TraceMFPT, r.MeanSpokeDwell, r.MaxRetention, r.EntropyBits, r.Dominant)
}

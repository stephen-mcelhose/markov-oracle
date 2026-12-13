package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stephen-mcelhose/markov-oracle/internal/leanbench"
	leandocker "github.com/stephen-mcelhose/markov-oracle/internal/leanbench/docker"
	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
	leandagrelate "github.com/stephen-mcelhose/markov-oracle/internal/leandag/relate"
	"github.com/stephen-mcelhose/markov-oracle/internal/opsbench"
)

const (
	defaultDBPath     = "experiments/lean-rh-evolution/data/lean_dag.rl"
	defaultDockerfile = "experiments/lean-rh-evolution/Dockerfile.lean4"
	defaultSpecPath   = "experiments/lean-rh-evolution/experiment-spec.md"
)

func main() {
	if err := dispatch(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "leanbench: %v\n", err)
		os.Exit(1)
	}
}

func dispatch(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		printRootUsage()
		return nil
	}
	switch args[0] {
	case "ingest":
		return runIngest(ctx, args[1:])
	case "oracle":
		return dispatchOracle(ctx, args[1:])
	case "dag":
		return dispatchDAG(ctx, args[1:])
	case "eval":
		return dispatchEval(ctx, args[1:])
	default:
		printRootUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printRootUsage() {
	fmt.Print(`leanbench — Lean 4 Proof-Simplification Oracle, DAG & Adaptive Evolution CLI

Usage:
  leanbench <command> [subcommand] [flags]

Commands:
  ingest                     Stream static *.lean corpus -> lean_dag.rl + hotspots
  oracle build-image         Build isolated non-root Docker Lean 4 oracle image
  oracle check               Verify a candidate Lean 4 proof via kernel oracle
  oracle measure             Measure kernel Expr.size, heartbeats & tactics
  oracle reconcile           Export kernel Environment.constants -> upgrade lean_dag.rl
  dag audit                  Run Tier 1-2 structural, acyclicity & anchor audits
  dag hotspots               Rank (proof_lines * in_degree) compression targets
  eval dry-run               Validate spec, Docker oracle, RelateDB & budget (zero LLM cost)
  eval run                   Execute multi-epoch Adaptive vs. Vanilla evolution (Phase 3)
`)
}

func runIngest(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench ingest", flag.ContinueOnError)
	corpusDir := fs.String("corpus", "", "path to Lean 4 src/ directory (treated as untrusted UTF-8 text)")
	corpusName := fs.String("name", "riemann-hypothesis", "corpus name")
	pinnedSHA := fs.String("sha", "", "pinned upstream git commit SHA")
	dbPath := fs.String("db", defaultDBPath, "output isolated RelateDB path")
	minLines := fs.Int("min-proof-lines", 15, "minimum static proof lines for hotspots")
	topN := fs.Int("top", 15, "number of top hotspots to report")
	validateOnly := fs.Bool("validate-only", false, "parse without writing RelateDB")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*corpusDir) == "" {
		return fmt.Errorf("--corpus is required")
	}

	graph, err := leandag.ParseCorpus(*corpusDir, *corpusName, *pinnedSHA)
	if err != nil {
		return err
	}
	hotspots := leandag.RankHotspots(graph, *minLines, *topN)

	out := map[string]any{
		"corpus":        *corpusName,
		"pinned_sha":    *pinnedSHA,
		"db_path":       *dbPath,
		"validate_only": *validateOnly,
		"parsed_counts": map[string]int{
			"modules":       len(graph.Modules),
			"imports":       len(graph.Imports),
			"declarations":  len(graph.Declarations),
			"proofs":        len(graph.Proofs),
			"type_mentions": len(graph.TypeMentions),
			"proof_uses":    len(graph.ProofUses),
		},
		"top_hotspots": hotspots,
	}

	if !*validateOnly {
		store, err := leandagrelate.Open(*dbPath)
		if err != nil {
			return err
		}
		defer store.Close()
		stats, err := store.SaveCorpus(ctx, graph)
		if err != nil {
			return err
		}
		out["persisted"] = stats
	}

	return printJSON(out)
}

func dispatchOracle(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("oracle subcommand required: build-image | check | measure | reconcile")
	}
	switch args[0] {
	case "build-image":
		return runOracleBuildImage(ctx, args[1:])
	case "check":
		return runOracleCheck(ctx, args[1:])
	case "measure":
		return runOracleMeasure(ctx, args[1:])
	case "reconcile":
		return runOracleReconcile(ctx, args[1:])
	default:
		return fmt.Errorf("unknown oracle subcommand %q", args[0])
	}
}

func runOracleBuildImage(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench oracle build-image", flag.ContinueOnError)
	image := fs.String("image", leandocker.DefaultImage, "Docker image tag")
	dockerfile := fs.String("dockerfile", defaultDockerfile, "path to Dockerfile.lean4")
	contextDir := fs.String("context", "experiments/lean-rh-evolution", "Docker build context directory")
	withMathlib := fs.Bool("with-mathlib", false, "include official Mathlib4 cache in build layer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	oracle, err := leandocker.NewOracle(leandocker.Config{Image: *image})
	if err != nil {
		return err
	}
	if err := oracle.Preflight(ctx); err != nil {
		return err
	}
	out, err := oracle.BuildImage(ctx, *contextDir, *dockerfile, *withMathlib)
	fmt.Println(out)
	return err
}

func runOracleCheck(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench oracle check", flag.ContinueOnError)
	image := fs.String("image", leandocker.DefaultImage, "Docker image tag")
	oleanVolume := fs.String("olean-volume", "", "optional read-only named Docker volume mounted at /workspace/rh:ro")
	module := fs.String("module", "", "optional Lean module to import")
	theorem := fs.String("theorem", "", "target theorem name to verify")
	code := fs.String("code", "", "inline candidate Lean 4 proof code")
	codeFile := fs.String("file", "", "path to candidate Lean 4 proof file")
	timeoutSec := fs.Int("timeout", 120, "timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src := *code
	if *codeFile != "" {
		raw, err := os.ReadFile(*codeFile)
		if err != nil {
			return err
		}
		src = string(raw)
	}
	oracle, err := leandocker.NewOracle(leandocker.Config{Image: *image, OleanVolume: *oleanVolume})
	if err != nil {
		return err
	}
	if err := oracle.Preflight(ctx); err != nil {
		return err
	}
	res, err := oracle.CheckProof(ctx, leanbench.ProofCheckRequest{
		Module:        *module,
		TheoremName:   *theorem,
		CandidateCode: src,
		Timeout:       time.Duration(*timeoutSec) * time.Second,
	})
	if err != nil {
		return err
	}
	return printJSON(res)
}

func runOracleMeasure(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench oracle measure", flag.ContinueOnError)
	image := fs.String("image", leandocker.DefaultImage, "Docker image tag")
	oleanVolume := fs.String("olean-volume", "", "optional read-only named Docker volume mounted at /workspace/rh:ro")
	module := fs.String("module", "", "optional Lean module to import")
	theorem := fs.String("theorem", "", "target theorem name")
	code := fs.String("code", "", "inline Lean 4 proof code")
	codeFile := fs.String("file", "", "path to Lean 4 proof file")
	timeoutSec := fs.Int("timeout", 120, "timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src := *code
	if *codeFile != "" {
		raw, err := os.ReadFile(*codeFile)
		if err != nil {
			return err
		}
		src = string(raw)
	}
	oracle, err := leandocker.NewOracle(leandocker.Config{Image: *image, OleanVolume: *oleanVolume})
	if err != nil {
		return err
	}
	if err := oracle.Preflight(ctx); err != nil {
		return err
	}
	res, err := oracle.MeasureComplexity(ctx, leanbench.ComplexityRequest{
		Module:      *module,
		TheoremName: *theorem,
		SourceCode:  src,
		Timeout:     time.Duration(*timeoutSec) * time.Second,
	})
	if err != nil {
		return err
	}
	return printJSON(res)
}

func runOracleReconcile(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench oracle reconcile", flag.ContinueOnError)
	image := fs.String("image", leandocker.DefaultImage, "Docker image tag")
	oleanVolume := fs.String("olean-volume", "", "optional read-only named Docker volume mounted at /workspace/rh:ro")
	module := fs.String("module", "", "Lean module name to export from kernel Environment")
	dbPath := fs.String("db", defaultDBPath, "isolated RelateDB path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*module) == "" {
		return fmt.Errorf("--module is required")
	}
	oracle, err := leandocker.NewOracle(leandocker.Config{Image: *image, OleanVolume: *oleanVolume})
	if err != nil {
		return err
	}
	if err := oracle.Preflight(ctx); err != nil {
		return err
	}
	kgraph, err := oracle.ExportModuleGraph(ctx, *module)
	if err != nil {
		return err
	}
	store, err := leandagrelate.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()

	updated, err := store.ReconcileKernelModule(ctx, kgraph)
	if err != nil {
		return err
	}
	return printJSON(map[string]any{
		"module":               *module,
		"kernel_declarations":  len(kgraph.Declarations),
		"reconciled_in_relate": updated,
	})
}

func dispatchDAG(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("dag subcommand required: audit | hotspots")
	}
	switch args[0] {
	case "audit":
		return runDAGAudit(ctx, args[1:])
	case "hotspots":
		return runDAGHotspots(args[1:])
	default:
		return fmt.Errorf("unknown dag subcommand %q", args[0])
	}
}

func runDAGAudit(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench dag audit", flag.ContinueOnError)
	dbPath := fs.String("db", defaultDBPath, "isolated RelateDB path")
	anchorsCSV := fs.String("anchors", "riemannHypothesis,LFunction_ne_zero_of_half_lt_re,New.zeros_on_line,New.zeta_zeros_on_line", "comma-separated anchor declarations")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, err := leandagrelate.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()

	var anchors []string
	for _, a := range strings.Split(*anchorsCSV, ",") {
		if t := strings.TrimSpace(a); t != "" {
			anchors = append(anchors, t)
		}
	}
	report, err := store.Audit(ctx, anchors)
	if err != nil {
		return err
	}
	return printJSON(report)
}

func runDAGHotspots(args []string) error {
	fs := flag.NewFlagSet("leanbench dag hotspots", flag.ContinueOnError)
	corpusDir := fs.String("corpus", "", "path to Lean 4 src/ directory")
	minLines := fs.Int("min-proof-lines", 15, "minimum proof lines")
	topN := fs.Int("top", 15, "top N hotspots")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*corpusDir) == "" {
		return fmt.Errorf("--corpus is required")
	}
	g, err := leandag.ParseCorpus(*corpusDir, "hotspots", "")
	if err != nil {
		return err
	}
	return printJSON(leandag.RankHotspots(g, *minLines, *topN))
}

func dispatchEval(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("eval subcommand required: dry-run | check-baselines | run")
	}
	switch args[0] {
	case "dry-run":
		return runEvalDryRun(ctx, args[1:])
	case "check-baselines":
		return runEvalCheckBaselines(ctx, args[1:])
	case "run":
		return runEvalRun(ctx, args[1:])
	default:
		return fmt.Errorf("unknown eval subcommand %q", args[0])
	}
}

func runEvalCheckBaselines(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench eval check-baselines", flag.ContinueOnError)
	suiteName := fs.String("suite", "core", "benchmark suite name: core | mathlib")
	image := fs.String("image", leandocker.DefaultImage, "Docker Lean 4 oracle image")
	oleanVolume := fs.String("olean-volume", "", "optional read-only named Docker volume mounted at /workspace/rh:ro")
	if err := fs.Parse(args); err != nil {
		return err
	}
	oracle, err := leandocker.NewOracle(leandocker.Config{Image: *image, OleanVolume: *oleanVolume})
	if err != nil {
		return err
	}
	if err := oracle.Preflight(ctx); err != nil {
		return err
	}
	suite := leanbench.SuiteByName(*suiteName)
	results := make(map[string]leanbench.ProofCheckResult, len(suite))
	for _, th := range suite {
		res, err := oracle.CheckProof(ctx, leanbench.ProofCheckRequest{
			TheoremName:   th.TheoremName,
			CandidateCode: th.BaselineCode,
			Timeout:       120 * time.Second,
		})
		if err != nil {
			return fmt.Errorf("baseline %s: %w", th.ID, err)
		}
		if !res.Verified || res.ExprSize <= 0 {
			return fmt.Errorf("baseline %s (%s) failed verification: %s", th.ID, th.TheoremName, res.Diagnostics)
		}
		results[th.ID] = res
	}
	return printJSON(map[string]any{
		"suite":     *suiteName,
		"image":     *image,
		"baselines": results,
	})
}

func runEvalDryRun(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench eval dry-run", flag.ContinueOnError)
	specPath := fs.String("spec", defaultSpecPath, "path to pre-registered experiment-spec.md")
	dbPath := fs.String("db", defaultDBPath, "isolated RelateDB path")
	image := fs.String("image", leandocker.DefaultImage, "Docker Lean 4 oracle image")
	oleanVolume := fs.String("olean-volume", "", "optional read-only named Docker volume mounted at /workspace/rh:ro")
	model := fs.String("model", "gemini-3.7-flash", "Vertex AI Gemini model ID")
	location := fs.String("location", "global", "Vertex AI location (global required for Gemini 3.x)")
	envFile := fs.String("env-file", "", "optional path to .env file (never printed)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if _, err := os.Stat(*specPath); err != nil {
		return fmt.Errorf("pre-registered spec missing at %q: %w", *specPath, err)
	}

	// Verify Vertex AI env presence without ever printing project ID or secrets.
	_ = dotenv.Load()
	hasProject := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT")) != ""
	if !hasProject && *envFile != "" {
		if raw, err := os.ReadFile(*envFile); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "GOOGLE_CLOUD_PROJECT" && strings.TrimSpace(v) != "" {
					hasProject = true
				}
			}
		}
	}

	oracle, err := leandocker.NewOracle(leandocker.Config{Image: *image, OleanVolume: *oleanVolume})
	if err != nil {
		return err
	}
	dockerOK := oracle.Preflight(ctx) == nil

	store, err := leandagrelate.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()

	audit, err := store.Audit(ctx, []string{"riemannHypothesis", "New.zeros_on_line"})
	if err != nil {
		return err
	}

	preMVP := opsbench.NewPreMVPWeights()
	postMVP := opsbench.NewPostMVPWeights(true)

	return printJSON(map[string]any{
		"status":                    "dry_run_ok",
		"spec_path":                 *specPath,
		"model":                     *model,
		"location":                  *location,
		"vertex_project_configured": hasProject,
		"docker_daemon_ready":       dockerOK,
		"docker_image":              *image,
		"dag_audit":                 audit,
		"pre_mvp_weights":           preMVP.Weights,
		"post_mvp_weights":          postMVP.Weights,
		"llm_calls_made":            0,
	})
}

func runEvalRun(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("leanbench eval run", flag.ContinueOnError)
	dbPath := fs.String("db", defaultDBPath, "isolated RelateDB path")
	image := fs.String("image", leandocker.DefaultImage, "Docker Lean 4 oracle image")
	oleanVolume := fs.String("olean-volume", "", "optional read-only named Docker volume mounted at /workspace/rh:ro")
	suiteName := fs.String("suite", "core", "benchmark suite name: core | mathlib")
	model := fs.String("model", "gemini-3.7-flash", "Vertex AI Gemini model ID")
	location := fs.String("location", "global", "Vertex AI location (global required for Gemini 3.x)")
	envFile := fs.String("env-file", "", "optional path to .env file (never printed)")
	epochs := fs.Int("epochs", 5, "number of evolutionary epochs")
	maxTurns := fs.Int("max-turns", 8, "max tool-calling turns per theorem")
	theoremTimeoutSec := fs.Int("theorem-timeout", 120, "per-theorem / oracle timeout in seconds")
	minEarlyExitComp := fs.Float64("min-early-exit-compression", 0, "minimum compression ratio (0-1) required before early-exiting when baseline >= min-early-exit-baseline")
	minEarlyExitBase := fs.Int("min-early-exit-baseline", 10000, "baseline Expr.size threshold above which min-early-exit-compression applies")
	outPath := fs.String("out", "experiments/lean-rh-evolution/results/phase3_run.json", "output JSON artifact path")
	if err := fs.Parse(args); err != nil {
		return err
	}

	_ = dotenv.Load()
	project := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	if project == "" && *envFile != "" {
		if raw, err := os.ReadFile(*envFile); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "GOOGLE_CLOUD_PROJECT" {
					project = strings.Trim(strings.TrimSpace(v), `"'`)
				}
			}
		}
	}
	if project == "" {
		return fmt.Errorf("GOOGLE_CLOUD_PROJECT is required (set in env or --env-file)")
	}

	oracle, err := leandocker.NewOracle(leandocker.Config{
		Image:          *image,
		OleanVolume:    *oleanVolume,
		DefaultTimeout: time.Duration(*theoremTimeoutSec) * time.Second,
	})
	if err != nil {
		return err
	}
	if err := oracle.Preflight(ctx); err != nil {
		return err
	}

	// Enforce 100% cross-experiment isolation: clone the immutable golden master
	// database into an ephemeral per-run database so no stashed lemmas or SEE_ALSO
	// edges leak across benchmark runs.
	runID := fmt.Sprintf("run_%d", time.Now().UnixNano())
	ephemeralDBDir, err := os.MkdirTemp("", "leanbench-db-"+runID+"-*")
	if err != nil {
		return fmt.Errorf("create ephemeral db dir: %w", err)
	}
	defer os.RemoveAll(ephemeralDBDir)

	ephemeralDBPath := filepath.Join(ephemeralDBDir, "lean_dag.rl")
	if rawMaster, readErr := os.ReadFile(*dbPath); readErr == nil {
		if writeErr := os.WriteFile(ephemeralDBPath, rawMaster, 0o600); writeErr != nil {
			return fmt.Errorf("clone golden master db: %w", writeErr)
		}
	} else {
		return fmt.Errorf("read golden master db %q: %w", *dbPath, readErr)
	}

	store, err := leandagrelate.Open(ephemeralDBPath)
	if err != nil {
		return err
	}
	defer store.Close()

	tb, err := leanbench.NewToolbelt(store, oracle, "")
	if err != nil {
		return err
	}

	report, err := leanbench.RunCalibrationEval(ctx, leanbench.EvalConfig{
		Suite:                   *suiteName,
		Model:                   *model,
		Location:                *location,
		Project:                 project,
		Epochs:                  *epochs,
		MaxTurns:                *maxTurns,
		TurnTimeout:             45 * time.Second,
		TheoremTimeout:          time.Duration(*theoremTimeoutSec) * time.Second,
		MinEarlyExitCompression: *minEarlyExitComp,
		MinEarlyExitBaseline:    *minEarlyExitBase,
	}, tb)
	if err != nil {
		return err
	}

	if *outPath != "" {
		if idx := strings.LastIndex(*outPath, "/"); idx > 0 {
			_ = os.MkdirAll((*outPath)[:idx], 0o755)
		}
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*outPath, raw, 0o644); err != nil {
			return err
		}
	}

	return printJSON(map[string]any{
		"out_path":        *outPath,
		"model":           report.Model,
		"location":        report.Location,
		"epochs":          report.Epochs,
		"stashed_lemmas":  len(report.StashedLemmas),
		"initial_weights": report.InitialWeights,
		"final_weights":   report.FinalWeights,
		"summaries":       report.Summaries,
	})
}

func printJSON(v any) error {
	enc, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(enc))
	return nil
}

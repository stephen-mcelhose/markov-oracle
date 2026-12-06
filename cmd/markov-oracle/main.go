package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/adkagent"
	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/full"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/genai"
)

const (
	defaultDBPath        = "data/markov.rl"
	defaultMarkovDir     = "../markov"
	defaultModelName     = "gemini-2.5-flash"
	defaultVertexRegion  = "us-central1"
	oracleFlagSetAppName = "markov-oracle"
)

var defaultAllowedWebDomains = []string{
	"pkg.go.dev",
	"go.dev",
	"github.com",
	"en.wikipedia.org",
}

type cliConfig struct {
	dbPath         string
	markovDir      string
	modelName      string
	provenancePath string
}

func main() {
	_ = dotenv.Load()
	if err := run(context.Background(), os.Args[1:], os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "markov-oracle: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, errOut io.Writer) error {
	l := full.NewLauncher()

	cfg, remainingArgs, err := parseLeadingFlags(args, errOut)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(errOut, "\nCLI modes:\n  markov-oracle [--session=<id>] \"<prompt>\"\n  markov-oracle train-and-improve --optimize-for=[simple|medium|hard|all] [--split=train|holdout|all] [--mode=oracle|baseline|compare] [--dataset=evals/benchmark_100.json] [--apply-cypher] [--eval-holdout]\n  markov-oracle export-graph [--provenance-db=<path>] [--markdown] [--big] [--direction=LR|TD] [--max-sessions=N]\n")
			fmt.Fprintf(errOut, "\nLauncher modes:\n%s\n", l.CommandLineSyntax())
			return flag.ErrHelp
		}
		return err
	}

	mode := classifyInvocation(remainingArgs)
	if mode == modeExportGraph {
		return runExportGraph(cfg, remainingArgs[1:], os.Stdout, errOut)
	}

	llm, err := buildGeminiModel(ctx, cfg.modelName)
	if err != nil {
		return err
	}

	if mode == modeTrainAndImprove {
		return runTrainAndImprove(ctx, cfg, llm, remainingArgs[1:], os.Stdout, errOut)
	}

	store, err := graph.OpenReadOnly(cfg.dbPath)
	if err != nil {
		return fmt.Errorf("open knowledge graph %q: %w", cfg.dbPath, err)
	}
	defer store.Close()

	codeRunner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: cfg.markovDir,
	})
	if err != nil {
		return fmt.Errorf("configure sandbox runner: %w", err)
	}

	svc, err := tools.NewService(store, codeRunner)
	if err != nil {
		return fmt.Errorf("create oracle tool service: %w", err)
	}
	svc.SetWebFetchPolicy(tools.WebFetchPolicy{
		AllowedDomains: defaultAllowedWebDomains,
	})
	if strings.TrimSpace(cfg.provenancePath) != "" {
		if fileStore, pErr := provenance.NewFileStore(cfg.provenancePath, 5000); pErr == nil {
			svc.SetProvenanceStore(fileStore)
		}
	}

	if mode == modeAdHocPrompt {
		return runAdHocPrompt(ctx, cfg, llm, svc, remainingArgs, os.Stdout, errOut)
	}

	a, err := adkagent.New(adkagent.Config{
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

	launcherCfg := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(a),
	}
	if err := l.Execute(ctx, launcherCfg, remainingArgs); err != nil {
		return fmt.Errorf("%w\n\n%s", err, l.CommandLineSyntax())
	}
	return nil
}

func parseLeadingFlags(args []string, errOut io.Writer) (cliConfig, []string, error) {
	cfg := cliConfig{
		dbPath:         envOrDefault("ORACLE_DB_PATH", defaultDBPath),
		markovDir:      envOrDefault("ORACLE_MARKOV_DIR", defaultMarkovDir),
		modelName:      envOrDefault("GEMINI_MODEL_NAME", defaultModelName),
		provenancePath: envOrDefault("ORACLE_PROVENANCE_PATH", defaultProvenancePath),
	}

	fs := flag.NewFlagSet(oracleFlagSetAppName, flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.StringVar(&cfg.dbPath, "db", cfg.dbPath, "path to read-only Relate knowledge graph (.rl bundle or Parquet directory)")
	fs.StringVar(&cfg.markovDir, "markov", cfg.markovDir, "path to local markov repository checkout")
	fs.StringVar(&cfg.modelName, "model", cfg.modelName, "Gemini model name")
	fs.StringVar(&cfg.provenancePath, "provenance", cfg.provenancePath, "path to persistent JSONL provenance ledger")

	oracleArgs, remaining := splitLeadingOracleFlags(args)
	if err := fs.Parse(oracleArgs); err != nil {
		return cliConfig{}, nil, err
	}
	if extra := fs.Args(); len(extra) > 0 {
		remaining = append(extra, remaining...)
	}
	return cfg, remaining, nil
}

// splitLeadingOracleFlags isolates leading -db, -markov, -model, -provenance,
// and -h/-help flags so any launcher subcommand (console, web api webui, etc.)
// or CLI subcommand (train-and-improve, --session prompt) passes cleanly.
func splitLeadingOracleFlags(args []string) (oracleArgs, remaining []string) {
	for i := 0; i < len(args); {
		a := args[i]
		if a == "--" {
			remaining = append(remaining, args[i+1:]...)
			return oracleArgs, remaining
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			remaining = append(remaining, args[i:]...)
			return oracleArgs, remaining
		}

		trimmed := strings.TrimLeft(a, "-")
		name, _, hasEq := strings.Cut(trimmed, "=")
		switch name {
		case "h", "help":
			oracleArgs = append(oracleArgs, a)
			i++
		case "db", "markov", "model", "provenance":
			if hasEq {
				oracleArgs = append(oracleArgs, a)
				i++
			} else if i+1 < len(args) {
				oracleArgs = append(oracleArgs, a, args[i+1])
				i += 2
			} else {
				oracleArgs = append(oracleArgs, a)
				i++
			}
		default:
			remaining = append(remaining, args[i:]...)
			return oracleArgs, remaining
		}
	}
	return oracleArgs, remaining
}

func buildGeminiModel(ctx context.Context, modelName string) (model.LLM, error) {
	clientCfg, err := geminiClientConfigFromEnv()
	if err != nil {
		return nil, err
	}
	llm, err := gemini.NewModel(ctx, modelName, clientCfg)
	if err != nil {
		return nil, fmt.Errorf("initialize gemini model %q: %w", modelName, err)
	}
	return llm, nil
}

func geminiClientConfigFromEnv() (*genai.ClientConfig, error) {
	if apiKey := firstNonEmptyEnv("GOOGLE_API_KEY", "GEMINI_API_KEY"); apiKey != "" {
		return &genai.ClientConfig{
			APIKey: apiKey,
		}, nil
	}
	if project := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT")); project != "" {
		location := envOrDefault("GOOGLE_CLOUD_LOCATION", defaultVertexRegion)
		return &genai.ClientConfig{
			Backend:  genai.BackendVertexAI,
			Project:  project,
			Location: location,
		}, nil
	}
	return nil, errors.New("missing Gemini credentials: set GOOGLE_API_KEY (or GEMINI_API_KEY) for Gemini API, or GOOGLE_CLOUD_PROJECT (with optional GOOGLE_CLOUD_LOCATION, default us-central1) for Vertex AI")
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

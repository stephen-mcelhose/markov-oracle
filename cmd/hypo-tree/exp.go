package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/stephen-mcelhose/markov-oracle/internal/hypotree"
)

func newExpCmd() *cobra.Command {
	exp := &cobra.Command{
		Use:     "exp",
		Aliases: []string{"experiment"},
		Short:   "Manage experiment tracks, pre-registered nodes, runs, and promotions",
		Long: `Manage the complete lifecycle of a Guided Hypothesis Tree experiment track:

  1. init            [MVP] Scaffold an isolated experiment track folder
  2. pre-register    [MVP] Lock a single-knob hypothesis spec before spend
  3. check-baselines [MVP + Extension] Fail-closed ground-truth baseline gate
  4. dry-run         [MVP] Pre-flight readiness check (0 LLM calls)
  5. run             [MVP + Extension] Execute isolated CoW experiment run
  6. backpropagate   [MVP] Record verdict & metrics into docs/hypothesis-tree.md
  7. diff            [MVP] Compare metrics & stashed artifacts between two runs
  8. export-graph    [MVP] Export interactive D3 HTML, Mermaid, DOT, or D3 JSON
  9. promote         [MVP + Extension] Gated promotion of winning overlay artifacts`,
	}

	exp.AddCommand(
		newExpInitCmd(),
		newExpPreRegisterCmd(),
		newExpCheckBaselinesCmd(),
		newExpDryRunCmd(),
		newExpRunCmd(),
		newExpDiagnoseCmd(),
		newExpGradeCmd(),
		newExpGradeShardedCmd(),
		newExpExportGraphCmd(),
		newExpClusterCorpusCmd(),
		newExpSubdivideClusterCmd(),
		newExpExportClustersCmd(),
		newExpBackpropCmd(),
		newExpDiffCmd(),
		newExpPromoteCmd(),
	)
	return exp
}

func newExpInitCmd() *cobra.Command {
	var (
		baseDir     string
		domain      string
		parentTrack string
		oracleKind  string
		oracleImage string
		dryRun      bool
		force       bool
	)

	cmd := &cobra.Command{
		Use:   "init <slug>",
		Short: "[MVP] Scaffold a new self-contained experiment track directory",
		Long: `Scaffolds experiments/<slug>/ with OVERVIEW.md, README.md, AGENTS.md,
findings.md, docs/{architecture,hypothesis,evals,hypothesis-tree,glossary}.md,
suites/, and results/.

<slug> is the experiment track name (e.g. "lean-rh-evolution"), NOT an individual
hypothesis node. Use --dry-run to preview files without writing.`,
		Example: `  hypo-tree exp init lean-rh-scale3 --domain lean4 --parent experiments/lean-rh-evolution --oracle docker --dry-run
  hypo-tree experiment init go-alloc-opt --domain code --oracle exec`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := hypotree.InitTrack(hypotree.InitRequest{
				BaseDir:     baseDir,
				Slug:        args[0],
				Domain:      hypotree.Domain(domain),
				ParentTrack: parentTrack,
				OracleKind:  oracleKind,
				OracleImage: oracleImage,
				DryRun:      dryRun,
				Force:       force,
			})
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), res)
		},
	}

	cmd.Flags().StringVar(&baseDir, "base-dir", "experiments", "parent directory for experiment tracks")
	cmd.Flags().StringVar(&domain, "domain", string(hypotree.DomainLean4), "experiment domain: lean4 | code | ml | eval")
	cmd.Flags().StringVar(&parentTrack, "parent", "", "ancestor track path in the hypothesis tree")
	cmd.Flags().StringVar(&oracleKind, "oracle", "docker", "oracle boundary kind: docker | exec | http")
	cmd.Flags().StringVar(&oracleImage, "oracle-image", "", "optional container image for docker oracles")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview planned files without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "allow writing into an existing track directory")
	return cmd
}

func newExpPreRegisterCmd() *cobra.Command {
	var (
		expDir        string
		nodeID        string
		hypothesis    string
		knob          string
		heldConstant  []string
		suitePath     string
		falsification string
		dryRun        bool
	)

	cmd := &cobra.Command{
		Use:   "pre-register",
		Short: "[MVP] Render and lock a single-knob experiment-spec-<node>.md before spend",
		Long: `Creates a domain-agnostic pre-registered experiment specification recording:
  - the single independent variable turned (--knob)
  - controlled invariants held strictly constant (--hold)
  - falsifiable hypothesis text (--hypothesis)
  - explicit falsification predicate (--falsification)`,
		Example: `  hypo-tree exp pre-register \
    --exp experiments/lean-rh-evolution \
    --node scale3 \
    --knob "sub_theory=bruhat_cell" \
    --hold "discovery_policy=inline_first" \
    --falsification "heldout_pass_rate < 0.80 || max_retention >= 0.85"`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := hypotree.PreRegister(hypotree.PreRegisterSpec{
				ExpDir:            expDir,
				NodeID:            nodeID,
				Hypothesis:        hypothesis,
				Knob:              knob,
				HeldConstant:      heldConstant,
				SuitePath:         suitePath,
				FalsificationExpr: falsification,
				DryRun:            dryRun,
			})
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), res)
		},
	}

	cmd.Flags().StringVar(&expDir, "exp", "", "path to experiment track directory (required)")
	cmd.Flags().StringVar(&nodeID, "node", "", "hypothesis node ID, e.g. iter1 or scale2 (required)")
	cmd.Flags().StringVar(&hypothesis, "hypothesis", "", "declarative falsifiable hypothesis statement")
	cmd.Flags().StringVar(&knob, "knob", "", "single independent variable turned, e.g. key=val (required)")
	cmd.Flags().StringSliceVar(&heldConstant, "hold", nil, "controlled invariant held constant (repeatable)")
	cmd.Flags().StringVar(&suitePath, "suite", "", "optional declarative suite JSON path")
	cmd.Flags().StringVar(&falsification, "falsification", "", "explicit falsification predicate (required)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "render spec without writing to disk")
	_ = cmd.MarkFlagRequired("exp")
	_ = cmd.MarkFlagRequired("node")
	_ = cmd.MarkFlagRequired("knob")
	_ = cmd.MarkFlagRequired("falsification")
	return cmd
}

func newExpCheckBaselinesCmd() *cobra.Command {
	var (
		expDir    string
		suitePath string
	)

	cmd := &cobra.Command{
		Use:   "check-baselines",
		Short: "[MVP + Extension] Fail-closed ground-truth baseline sanity gate",
		Long: `Validates every baseline item in a declarative JSON suite BEFORE spending
LLM tokens or compute.

  - MVP: StaticSuiteChecker validates JSON schema, unique IDs, non-empty
    baseline_code, and balanced train/heldout splits.
  - Extension Point (hypotree.BaselineChecker): Plug in a live domain oracle
    (Lean 4 Docker kernel check, go test -race, or ML incident evaluator).`,
		Example: `  hypo-tree exp check-baselines --exp experiments/lean-rh-evolution --suite suites/mathlib.json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if expDir != "" {
				if err := hypotree.ValidateDirExists(expDir); err != nil {
					return err
				}
			}
			manifest, err := hypotree.LoadSuite(suitePath)
			if err != nil {
				return err
			}
			rep, err := (hypotree.StaticSuiteChecker{}).CheckBaselines(cmd.Context(), manifest)
			if err != nil {
				return err
			}
			if err := writeJSON(cmd.OutOrStdout(), rep); err != nil {
				return err
			}
			if !rep.Passed {
				return fmt.Errorf("baseline gate failed for suite %q", rep.SuiteName)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&expDir, "exp", "", "optional experiment track directory to validate")
	cmd.Flags().StringVar(&suitePath, "suite", "", "path to declarative JSON suite manifest (required)")
	_ = cmd.MarkFlagRequired("suite")
	return cmd
}

func newExpDryRunCmd() *cobra.Command {
	var (
		expDir    string
		specPath  string
		suitePath string
		dbPath    string
	)

	cmd := &cobra.Command{
		Use:   "dry-run",
		Short: "[MVP] Pre-flight readiness check (0 LLM calls, zero mutations)",
		Long: `Verifies that the experiment track directory, pre-registered spec,
optional declarative suite manifest, and Golden Master DB exist and pass
validation before any paid execution.`,
		Example: `  hypo-tree exp dry-run --exp experiments/lean-rh-evolution --spec experiments/lean-rh-evolution/experiment-spec-scale2.md`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep, err := hypotree.DryRun(cmd.Context(), hypotree.DryRunRequest{
				ExpDir:    expDir,
				SpecPath:  specPath,
				SuitePath: suitePath,
				DBPath:    dbPath,
			}, hypotree.StaticSuiteChecker{})
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), rep)
		},
	}

	cmd.Flags().StringVar(&expDir, "exp", "", "path to experiment track directory (required)")
	cmd.Flags().StringVar(&specPath, "spec", "", "path to pre-registered experiment-spec.md (required)")
	cmd.Flags().StringVar(&suitePath, "suite", "", "optional declarative JSON suite path")
	cmd.Flags().StringVar(&dbPath, "db", "", "optional Golden Master database path")
	_ = cmd.MarkFlagRequired("exp")
	_ = cmd.MarkFlagRequired("spec")
	return cmd
}

func newExpRunCmd() *cobra.Command {
	var (
		expDir   string
		specPath string
		epochs   int
		cowDB    bool
		dbPath   string
		outPath  string
		dryRun   bool
	)

	cmd := &cobra.Command{
		Use:   "run",
		Short: "[MVP + Extension] Execute an experiment node with Copy-on-Write isolation",
		Long: `Prepares an isolated Copy-on-Write (CoW) working overlay and dispatches a
registered domain ExperimentRunner.

  - MVP: Validates track + pre-registered spec, tests CoW DB cloning when
    --cow-db and --db are provided, and emits a dry-run execution plan.
  - Extension Point (hypotree.ExperimentRunner): Plug in domain runners such as
    LeanBenchRunner (cmd/leanbench) or OpsBenchRunner.`,
		Example: `  hypo-tree exp run --exp experiments/lean-rh-evolution --spec experiments/lean-rh-evolution/experiment-spec-scale2.md --epochs 5 --cow-db --dry-run`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep, err := hypotree.DryRun(cmd.Context(), hypotree.DryRunRequest{
				ExpDir:   expDir,
				SpecPath: specPath,
				DBPath:   dbPath,
			}, hypotree.StaticSuiteChecker{})
			if err != nil {
				return err
			}

			cowCloned := false
			if cowDB && dbPath != "" && !dryRun {
				cloned, cleanup, err := hypotree.CloneCoWDB(dbPath)
				if err != nil {
					return err
				}
				defer cleanup()
				cowCloned = cloned != ""
			}

			if dryRun {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"status":     "run_plan_ready",
					"dry_run":    true,
					"preflight":  rep,
					"epochs":     epochs,
					"cow_db":     cowDB,
					"out_path":   outPath,
					"runner_ext": "unregistered (plug hypotree.ExperimentRunner or run cmd/leanbench)",
				})
			}

			return fmt.Errorf("no domain ExperimentRunner registered for live run (cow_ready=%v); pass --dry-run or invoke domain runner (e.g. cmd/leanbench eval run)", cowCloned)
		},
	}

	cmd.Flags().StringVar(&expDir, "exp", "", "path to experiment track directory (required)")
	cmd.Flags().StringVar(&specPath, "spec", "", "path to pre-registered spec (required)")
	cmd.Flags().IntVar(&epochs, "epochs", 5, "number of evolutionary epochs")
	cmd.Flags().BoolVar(&cowDB, "cow-db", true, "clone Golden Master DB into ephemeral CoW overlay")
	cmd.Flags().StringVar(&dbPath, "db", "", "optional Golden Master DB path for CoW cloning")
	cmd.Flags().StringVar(&outPath, "out", "", "target JSON telemetry output path")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate and emit execution plan without running")
	_ = cmd.MarkFlagRequired("exp")
	_ = cmd.MarkFlagRequired("spec")
	return cmd
}

func newExpExportGraphCmd() *cobra.Command {
	var (
		format   string
		outPath  string
		title    string
		baseline bool
	)

	cmd := &cobra.Command{
		Use:   "export-graph <results.json>",
		Short: "[MVP] Export mathematical overlay topology to interactive D3 HTML, Mermaid, DOT, or JSON",
		Long: `Extracts stashed bridge lemmas, target theorem baselines, and evolved proof terms
from a run JSON artifact and renders an interactive or vector graph:
  - html (default): Standalone interactive D3.js force-directed browser visualizer
  - d3-json: Standard {nodes, links} JSON for custom web frontends
  - mermaid: Markdown-compatible flowchart TD with subgraphs
  - dot: Graphviz digraph format for SVG/PDF rendering`,
		Example: `  hypo-tree exp export-graph experiments/lean-rh-evolution/results/scale3_rh_run.json --format html --out overlay.html
  hypo-tree exp export-graph experiments/lean-rh-evolution/results/scale3_rh_run.json --format mermaid`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			outBytes, err := hypotree.ExportOverlayGraph(hypotree.ExportGraphRequest{
				TelemetryJSON:   raw,
				Format:          hypotree.GraphFormat(format),
				IncludeBaseline: baseline,
				Title:           title,
			})
			if err != nil {
				return err
			}

			if outPath != "" {
				if err := os.WriteFile(outPath, outBytes, 0o644); err != nil {
					return err
				}
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"status":      "exported",
					"format":      format,
					"out_path":    outPath,
					"bytes_total": len(outBytes),
				})
			}

			_, err = cmd.OutOrStdout().Write(outBytes)
			return err
		},
	}

	cmd.Flags().StringVar(&format, "format", "html", "output graph format: html | d3-json | mermaid | dot")
	cmd.Flags().StringVar(&outPath, "out", "", "optional destination file path (prints to stdout if omitted)")
	cmd.Flags().StringVar(&title, "title", "", "optional graph visualization title")
	cmd.Flags().BoolVar(&baseline, "include-baseline", true, "include target theorem baseline node references")
	return cmd
}

func newExpBackpropCmd() *cobra.Command {
	var (
		expDir     string
		nodeID     string
		specFile   string
		knob       string
		resultPath string
		verdict    string
		lesson     string
		dryRun     bool
	)

	cmd := &cobra.Command{
		Use:   "backpropagate",
		Short: "[MVP] Record run telemetry & verdict into docs/hypothesis-tree.md",
		Long: `Parses a verbatim run JSON artifact, formats the realized held-out metrics
(PassRate, Compression, Reuse, FullMFPT, MaxRetention, LLM Calls), and appends a
traceable ledger row to <exp>/docs/hypothesis-tree.md.`,
		Example: `  hypo-tree exp backpropagate \
    --exp experiments/lean-rh-evolution \
    --node scale2 \
    --result experiments/lean-rh-evolution/results/scale2_mathlib_run.json \
    --verdict KEEP \
    --lesson "39% fewer LLM calls via Mathlib bridge lemmas" \
    --dry-run`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := hypotree.Backpropagate(hypotree.BackpropRequest{
				ExpDir:     expDir,
				NodeID:     nodeID,
				SpecFile:   specFile,
				Knob:       knob,
				ResultPath: resultPath,
				Verdict:    hypotree.Verdict(verdict),
				Lesson:     lesson,
				DryRun:     dryRun,
			})
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), res)
		},
	}

	cmd.Flags().StringVar(&expDir, "exp", "", "path to experiment track directory (required)")
	cmd.Flags().StringVar(&nodeID, "node", "", "hypothesis node ID (defaults to result filename)")
	cmd.Flags().StringVar(&specFile, "spec", "", "spec filename recorded in ledger")
	cmd.Flags().StringVar(&knob, "knob", "", "knob summary recorded in ledger")
	cmd.Flags().StringVar(&resultPath, "result", "", "path to raw run telemetry JSON (required)")
	cmd.Flags().StringVar(&verdict, "verdict", "", "node merge verdict: KEEP | PRUNE | BRANCH (required)")
	cmd.Flags().StringVar(&lesson, "lesson", "", "concise causal lesson learned")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview ledger row without modifying docs/hypothesis-tree.md")
	_ = cmd.MarkFlagRequired("exp")
	_ = cmd.MarkFlagRequired("result")
	_ = cmd.MarkFlagRequired("verdict")
	return cmd
}

func newExpDiagnoseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diagnose <results.json>",
		Short: "[MVP] Audit trial telemetry for early-exit traps, unused stashes, and exhaustion",
		Long: `Scans a raw experiment JSON artifact for operational anomalies:
  - Early-exit satisfaction traps (turn 1 early-exit with < 80% compression on large baselines)
  - Unused stashed lemmas (discovered during Train but never composed on Held-Out)
  - Search exhaustion plateaus (max turns reached without verified compression)`,
		Example: `  hypo-tree exp diagnose experiments/lean-rh-evolution/results/scale2_mathlib_run.json`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			report, err := hypotree.DiagnoseRunTelemetry(raw)
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), report)
		},
	}
}

func newExpGradeCmd() *cobra.Command {
	var (
		nodeID string
	)

	cmd := &cobra.Command{
		Use:   "grade <results.json>",
		Short: "[MVP] Grade a completed run against H1/H2/H3 bars and render Markdown Scorecard",
		Long: `Evaluates held-out telemetry from a run JSON artifact against standard H1/H2/H3
falsification thresholds, computing exact relative percentage gains, MFPT deltas,
and an honest Markdown scorecard ready for findings.md.`,
		Example: `  hypo-tree exp grade experiments/lean-rh-evolution/results/scale2_iter2_run.json --node scale2-iter2`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			report, err := hypotree.GradeRunTelemetry(hypotree.GradeRequest{
				ResultJSON: raw,
				NodeID:     nodeID,
			})
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), report)
		},
	}

	cmd.Flags().StringVar(&nodeID, "node", "current-node", "hypothesis node identifier")
	return cmd
}

func newExpDiffCmd() *cobra.Command {
	var (
		arm   string
		split string
	)

	cmd := &cobra.Command{
		Use:   "diff <run_a.json> <run_b.json>",
		Short: "[MVP] Compare metrics and stashed artifacts between two run JSONs",
		Long: `Computes exact deltas (run_b - run_a) across PassRate, MeanCompression,
CrossTheoremReuse, FullMFPT, MaxRetention, TotalLLMCalls, and added/removed
stashed artifacts.`,
		Example: `  hypo-tree exp diff \
    experiments/lean-rh-evolution/results/phase3_iter2_run.json \
    experiments/lean-rh-evolution/results/phase3_iter3_run.json`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			rep, err := hypotree.DiffRuns(args[0], args[1], arm, split)
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), rep)
		},
	}

	cmd.Flags().StringVar(&arm, "arm", "adaptive", "experimental arm to compare: adaptive | vanilla")
	cmd.Flags().StringVar(&split, "split", "heldout", "dataset split to compare: heldout | train")
	return cmd
}

func newExpPromoteCmd() *cobra.Command {
	var (
		targetPath string
		dryRun     bool
	)

	cmd := &cobra.Command{
		Use:   "promote <run.json>",
		Short: "[MVP + Extension] Gated promotion of winning overlay artifacts",
		Long: `Evaluates the promotion gate (heldout pass_rate >= 0.80, max_retention < 0.85,
stashed_lemmas > 0) and emits a deterministic promotion manifest.

  - MVP: Enforces the numerical gate and writes a reviewable promotion manifest JSON.
  - Extension Point (hypotree.OverlayPromoter): Merge verified artifacts into
    Golden Master RelateDB, Lean library files, or an automated Git PR.`,
		Example: `  hypo-tree exp promote experiments/lean-rh-evolution/results/phase3_iter3_run.json --dry-run`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			plan, err := hypotree.PlanPromotion(args[0], targetPath, dryRun)
			if err != nil {
				return err
			}
			if err := writeJSON(cmd.OutOrStdout(), plan); err != nil {
				return err
			}
			if !plan.GatePassed {
				return fmt.Errorf("promotion gate blocked: %s", plan.GateReason)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&targetPath, "target", "", "output path for promotion manifest JSON")
	cmd.Flags().BoolVar(&dryRun, "dry-run", true, "evaluate gate and preview promotion plan without writing")
	return cmd
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

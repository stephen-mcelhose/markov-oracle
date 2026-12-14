package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/stephen-mcelhose/markov-oracle/internal/hypotree"
)

// ShardedGradeSummary aggregates scorecards across multiple cluster runs.
type ShardedGradeSummary struct {
	TotalClusters        int                              `json:"total_clusters"`
	TotalTheorems        int                              `json:"total_theorems"`
	MeanCompressionDelta float64                          `json:"mean_compression_delta_pp"`
	MeanMFPTDeltaPct     float64                          `json:"mean_mfpt_delta_pct"`
	PassedClusters       int                              `json:"passed_clusters"`
	AllPassed            bool                             `json:"all_passed"`
	ClusterScorecards    map[string]*hypotree.GradeReport `json:"cluster_scorecards"`
}

func newExpGradeShardedCmd() *cobra.Command {
	var (
		resultsDir string
		specPath   string
		outPath    string
	)

	cmd := &cobra.Command{
		Use:   "grade-sharded",
		Short: "[Track B.1/B.2] Aggregate and grade results across multiple cluster worker runs",
		Long: `Scans a results directory containing cluster_*_run.json files, evaluates each
against the pre-registered experiment specification (e.g. experiment-spec-scale4.md),
and emits a comprehensive multi-cluster scorecard.`,
		Example: `  hypo-tree exp grade-sharded --results-dir experiments/lean-rh-evolution/results/scale4 --spec experiments/lean-rh-evolution/experiment-spec-scale4.md
  hypo-tree exp grade-sharded --results-dir experiments/lean-rh-evolution/results`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if resultsDir == "" {
				resultsDir = "experiments/lean-rh-evolution/results"
			}
			if specPath == "" {
				specPath = "experiments/lean-rh-evolution/experiment-spec-scale4.md"
			}

			files, err := filepath.Glob(filepath.Join(resultsDir, "*_run.json"))
			if err != nil || len(files) == 0 {
				return fmt.Errorf("no result JSON files found in %q", resultsDir)
			}

			specData, err := os.ReadFile(specPath)
			if err != nil {
				return fmt.Errorf("read spec file %q: %w", specPath, err)
			}

			summary := ShardedGradeSummary{
				TotalClusters:     len(files),
				ClusterScorecards: make(map[string]*hypotree.GradeReport),
			}

			var totalCompDelta float64
			var totalMFPTDelta float64
			var totalTheorems int
			allPassed := true

			for _, f := range files {
				resData, err := os.ReadFile(f)
				if err != nil {
					continue
				}

				nodeID := strings.TrimSuffix(filepath.Base(f), ".json")
				report, err := hypotree.GradeRunTelemetry(hypotree.GradeRequest{
					SpecContent: specData,
					ResultJSON:  resData,
					NodeID:      nodeID,
				})
				if err != nil {
					continue
				}

				summary.ClusterScorecards[nodeID] = &report
				totalTheorems += report.AdaptiveHeldout.Trials + report.VanillaHeldout.Trials
				totalCompDelta += report.CompressionDeltaPP
				totalMFPTDelta += report.MFPTDeltaPct
				if report.OverallVerdict == hypotree.VerdictKeep {
					summary.PassedClusters++
				} else {
					allPassed = false
				}
			}

			if summary.TotalClusters > 0 {
				summary.MeanCompressionDelta = totalCompDelta / float64(summary.TotalClusters)
				summary.MeanMFPTDeltaPct = totalMFPTDelta / float64(summary.TotalClusters)
				summary.TotalTheorems = totalTheorems
				summary.AllPassed = allPassed
			}

			if outPath != "" {
				raw, err := json.MarshalIndent(summary, "", "  ")
				if err != nil {
					return err
				}
				if err := os.WriteFile(outPath, raw, 0o644); err != nil {
					return err
				}
			}

			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(summary)
		},
	}

	cmd.Flags().StringVar(&resultsDir, "results-dir", "experiments/lean-rh-evolution/results", "Directory containing cluster result JSONs")
	cmd.Flags().StringVar(&specPath, "spec", "experiments/lean-rh-evolution/experiment-spec-scale4.md", "Path to pre-registered experiment spec")
	cmd.Flags().StringVar(&outPath, "out", "", "Optional output path for grade summary JSON")

	return cmd
}

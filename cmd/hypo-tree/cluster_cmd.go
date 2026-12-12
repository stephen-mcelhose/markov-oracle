package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
)

func newExpClusterCorpusCmd() *cobra.Command {
	var (
		corpusPath      string
		clusterCount    int
		minHotspotScore int
		trainCount      int
		heldOutCount    int
		outDir          string
	)

	cmd := &cobra.Command{
		Use:   "cluster-corpus",
		Short: "[Track B.1] Partition the full Lean 4 proof DAG into K mathematical sub-theory clusters",
		Long: `Analyzes the entire 2,209-module / 24,618-declaration Lean 4 proof-DAG in the corpus,
ranks candidate theorem hotspots by proof lines * in-degree, groups modules by mathematical
domain namespaces, and generates declarative benchmark suite manifests (suites/clusters/cluster_*.json).`,
		Example: `  hypo-tree exp cluster-corpus --corpus /Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src --clusters 8 --out-dir experiments/lean-rh-evolution/suites/clusters
  hypo-tree exp cluster-corpus --corpus experiments/lean-rh-evolution/suites/rh.json --clusters 4`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if corpusPath == "" {
				return fmt.Errorf("--corpus path MUST be provided")
			}
			if outDir == "" {
				outDir = "experiments/lean-rh-evolution/suites/clusters"
			}

			// Parse static corpus
			corpus, err := leandag.ParseCorpus(corpusPath, "riemann-hypothesis", "")
			if err != nil {
				return fmt.Errorf("parse corpus: %w", err)
			}

			cfg := leandag.ClusterConfig{
				ClusterCount:    clusterCount,
				MinHotspotScore: minHotspotScore,
				TrainTheorems:   trainCount,
				HeldOutTheorems: heldOutCount,
			}

			report, err := leandag.ClusterGraph(corpus, cfg)
			if err != nil {
				return fmt.Errorf("cluster graph: %w", err)
			}

			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return fmt.Errorf("mkdir out-dir: %w", err)
			}

			// Write suite JSON for each cluster
			for _, c := range report.Clusters {
				suiteFile := filepath.Join(outDir, fmt.Sprintf("%s.json", c.Name))
				c.SuitePath = suiteFile

				data, err := json.MarshalIndent(c.Suite, "", "  ")
				if err != nil {
					return fmt.Errorf("marshal suite %s: %w", c.Name, err)
				}
				if err := os.WriteFile(suiteFile, data, 0o644); err != nil {
					return fmt.Errorf("write suite %s: %w", suiteFile, err)
				}
			}

			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(report)
		},
	}

	cmd.Flags().StringVar(&corpusPath, "corpus", "/Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src", "Path to Lean 4 source root or file")
	cmd.Flags().IntVar(&clusterCount, "clusters", 8, "Number of mathematical sub-theory clusters (K)")
	cmd.Flags().IntVar(&minHotspotScore, "min-hotspot-score", 20, "Minimum hotspot score (proof_lines * in_degree)")
	cmd.Flags().IntVar(&trainCount, "train", 3, "Number of Train theorems per cluster suite")
	cmd.Flags().IntVar(&heldOutCount, "heldout", 3, "Number of Held-Out theorems per cluster suite")
	cmd.Flags().StringVar(&outDir, "out-dir", "experiments/lean-rh-evolution/suites/clusters", "Output directory for cluster benchmark suite manifests")

	return cmd
}

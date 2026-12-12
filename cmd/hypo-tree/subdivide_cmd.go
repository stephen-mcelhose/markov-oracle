package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
)

func newExpSubdivideClusterCmd() *cobra.Command {
	var (
		corpusPath      string
		parentSuitePath string
		subClusterCount int
		minHotspotScore int
		trainCount      int
		heldOutCount    int
		outDir          string
	)

	cmd := &cobra.Command{
		Use:   "subdivide-cluster <parent_suite.json>",
		Short: "[Recursive Partitioning] Recursively subdivide a cluster suite into N fine-grained sub-clusters",
		Long: `Applies recursive hierarchical graph clustering "all the way down".
Given a parent cluster suite (or a specific mathematical namespace subtree), it isolates the constituent
modules and declarations, re-scores local graph centrality and dependency edges, and generates N
fine-grained child suites (e.g. cluster_001 -> cluster_001_sub001..sub008).`,
		Example: `  hypo-tree exp subdivide-cluster experiments/lean-rh-evolution/suites/clusters/cluster_001_Spanning_RemainingTerms.json --clusters 8 --out-dir experiments/lean-rh-evolution/suites/clusters/c001_sub
  hypo-tree exp subdivide-cluster experiments/lean-rh-evolution/suites/clusters/cluster_002_Spanning_Unfolding.json --clusters 64 --out-dir experiments/lean-rh-evolution/suites/clusters/c002_sub`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			parentSuitePath = args[0]
			if corpusPath == "" {
				corpusPath = "/Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src"
			}
			if outDir == "" {
				base := strings.TrimSuffix(filepath.Base(parentSuitePath), ".json")
				outDir = filepath.Join("experiments/lean-rh-evolution/suites/clusters", base+"_sub")
			}

			// 1. Read parent suite to identify domain scope
			parentData, err := os.ReadFile(parentSuitePath)
			if err != nil {
				return fmt.Errorf("read parent suite %q: %w", parentSuitePath, err)
			}
			var parentReport map[string]any
			if err := json.Unmarshal(parentData, &parentReport); err != nil {
				return fmt.Errorf("parse parent suite: %w", err)
			}

			// 2. Parse full corpus
			corpus, err := leandag.ParseCorpus(corpusPath, "riemann-hypothesis", "")
			if err != nil {
				return fmt.Errorf("parse corpus: %w", err)
			}

			// 3. Subdivide hierarchically
			cfg := leandag.ClusterConfig{
				ClusterCount:    subClusterCount,
				MinHotspotScore: minHotspotScore,
				TrainTheorems:   trainCount,
				HeldOutTheorems: heldOutCount,
			}

			report, err := leandag.SubdivideSuite(corpus, parentSuitePath, cfg)
			if err != nil {
				return fmt.Errorf("subdivide suite: %w", err)
			}

			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return fmt.Errorf("mkdir out-dir: %w", err)
			}

			// 4. Write child suites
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

	cmd.Flags().StringVar(&corpusPath, "corpus", "/Users/stephen.mcelhose.ext/repos/riemann-hypothesis/src", "Path to Lean 4 source root")
	cmd.Flags().IntVar(&subClusterCount, "clusters", 8, "Number of fine-grained sub-clusters to generate")
	cmd.Flags().IntVar(&minHotspotScore, "min-hotspot-score", 10, "Minimum hotspot score for sub-cluster theorems")
	cmd.Flags().IntVar(&trainCount, "train", 2, "Train theorems per sub-cluster")
	cmd.Flags().IntVar(&heldOutCount, "heldout", 2, "Held-out theorems per sub-cluster")
	cmd.Flags().StringVar(&outDir, "out-dir", "", "Output directory for subdivided suites")

	return cmd
}

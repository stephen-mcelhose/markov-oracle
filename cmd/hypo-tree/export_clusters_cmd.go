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

func newExpExportClustersCmd() *cobra.Command {
	var (
		clustersDir string
		format      string
		outPath     string
	)

	cmd := &cobra.Command{
		Use:   "export-clusters",
		Short: "[Track B.1] Export macro-level sub-theory cluster topology (HTML, DOT, Mermaid, JSON)",
		Long: `Renders the global partitioned structure of all mathematical sub-theories across the 2,209 modules,
showing cluster sizes, primary domain topics, train/heldout theorem targets, and cross-cluster bridges.`,
		Example: `  hypo-tree exp export-clusters --clusters-dir experiments/lean-rh-evolution/suites/clusters --format html --out /tmp/clusters.html
  hypo-tree exp export-clusters --format mermaid`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if clustersDir == "" {
				clustersDir = "experiments/lean-rh-evolution/suites/clusters"
			}

			files, err := filepath.Glob(filepath.Join(clustersDir, "cluster_*.json"))
			if err != nil || len(files) == 0 {
				return fmt.Errorf("no cluster suite files found in %q", clustersDir)
			}

			var suites []hypotree.SuiteManifest
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				var sm hypotree.SuiteManifest
				if err := json.Unmarshal(data, &sm); err == nil {
					suites = append(suites, sm)
				}
			}

			switch strings.ToLower(format) {
			case "html":
				html := renderClustersHTML(suites)
				if outPath != "" {
					if err := os.WriteFile(outPath, []byte(html), 0o644); err != nil {
						return fmt.Errorf("write html: %w", err)
					}
					return printExportSummary(cmd, len(suites), "html", outPath)
				}
				cmd.Println(html)
			case "dot":
				dot := renderClustersDOT(suites)
				if outPath != "" {
					if err := os.WriteFile(outPath, []byte(dot), 0o644); err != nil {
						return fmt.Errorf("write dot: %w", err)
					}
					return printExportSummary(cmd, len(suites), "dot", outPath)
				}
				cmd.Println(dot)
			case "mermaid":
				mmd := renderClustersMermaid(suites)
				if outPath != "" {
					if err := os.WriteFile(outPath, []byte(mmd), 0o644); err != nil {
						return fmt.Errorf("write mermaid: %w", err)
					}
					return printExportSummary(cmd, len(suites), "mermaid", outPath)
				}
				cmd.Println(mmd)
			default:
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(suites)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&clustersDir, "clusters-dir", "experiments/lean-rh-evolution/suites/clusters", "Directory containing cluster_*.json manifests")
	cmd.Flags().StringVar(&format, "format", "html", "Export format: html, dot, mermaid, json")
	cmd.Flags().StringVar(&outPath, "out", "", "Optional output file path")

	return cmd
}

func printExportSummary(cmd *cobra.Command, count int, format, path string) error {
	res := map[string]any{
		"clusters_total": count,
		"format":         format,
		"out_path":       path,
		"status":         "exported",
	}
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func renderClustersMermaid(suites []hypotree.SuiteManifest) string {
	var sb strings.Builder
	sb.WriteString("%% Macro-Level Sub-Theory Topology (2,209 Modules / 24,618 Declarations)\n")
	sb.WriteString("flowchart TD\n")
	for idx, s := range suites {
		cID := fmt.Sprintf("Cluster%d", idx+1)
		sb.WriteString(fmt.Sprintf("    subgraph %s[\"%s (%d Tasks)\"]\n", cID, s.SuiteName, len(s.Items)))
		for _, item := range s.Items {
			nodeID := fmt.Sprintf("%s_%s", cID, sanitizeNodeID(item.ID))
			sb.WriteString(fmt.Sprintf("        %s[\"%s: %s<br/>(%s)\"]\n", nodeID, item.ID, item.Name, item.Tier))
		}
		sb.WriteString("    end\n")
	}
	return sb.String()
}

func renderClustersDOT(suites []hypotree.SuiteManifest) string {
	var sb strings.Builder
	sb.WriteString("digraph CorpusClusters {\n")
	sb.WriteString("  rankdir=LR;\n")
	sb.WriteString("  node [shape=box, style=filled, fontname=\"Courier\"];\n")
	for idx, s := range suites {
		sb.WriteString(fmt.Sprintf("  subgraph cluster_%d {\n", idx+1))
		sb.WriteString(fmt.Sprintf("    label=\"%s\";\n", s.SuiteName))
		sb.WriteString("    style=rounded; color=\"#0969da\"; fillcolor=\"#f6f8fa\";\n")
		for _, item := range s.Items {
			nodeID := fmt.Sprintf("n_%d_%s", idx+1, sanitizeNodeID(item.ID))
			color := "#dafbe1"
			if item.Split == "heldout" {
				color = "#fff8c5"
			}
			sb.WriteString(fmt.Sprintf("    %s [label=\"%s\\n%s\", fillcolor=\"%s\"];\n", nodeID, item.ID, item.Name, color))
		}
		sb.WriteString("  }\n")
	}
	return sb.String() + "}\n"
}

func renderClustersHTML(suites []hypotree.SuiteManifest) string {
	suitesJSON, _ := json.Marshal(suites)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Macro-Level Mathematical Sub-Theory Topology (2,209 Modules)</title>
<script src="https://d3js.org/d3.v7.min.js"></script>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, monospace; margin: 0; background: #0d1117; color: #c9d1d9; }
  #header { padding: 16px 24px; background: #161b22; border-bottom: 1px solid #30363d; display: flex; justify-content: space-between; align-items: center; }
  h1 { margin: 0; font-size: 1.15rem; color: #58a6ff; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(360px, 1fr)); gap: 16px; padding: 24px; }
  .card { background: #161b22; border: 1px solid #30363d; border-radius: 8px; padding: 16px; }
  .card h2 { margin-top: 0; font-size: 1rem; color: #7ee787; border-bottom: 1px solid #21262d; padding-bottom: 8px; }
  .item { font-size: 0.85rem; margin: 6px 0; padding: 6px 8px; background: #0d1117; border-radius: 4px; border-left: 3px solid #8957e5; }
  .item.heldout { border-left-color: #d29922; }
  .badge { display: inline-block; font-size: 0.7rem; padding: 2px 6px; border-radius: 10px; background: #21262d; margin-left: 6px; }
</style>
</head>
<body>
<div id="header">
  <h1>🌌 Macro-Level Mathematical Sub-Theories (2,209 Modules / 24,618 Decls)</h1>
  <div><span class="badge" style="background:#238636;color:white;">%d Sub-Theory Clusters</span></div>
</div>
<div class="grid">
%s
</div>
<script>
  const data = %s;
  console.log("Loaded corpus cluster suites:", data);
</script>
</body>
</html>`, len(suites), renderHTMLCards(suites), string(suitesJSON))
}

func renderHTMLCards(suites []hypotree.SuiteManifest) string {
	var sb strings.Builder
	for _, s := range suites {
		sb.WriteString(fmt.Sprintf("<div class=\"card\"><h2>📦 %s</h2>\n", s.SuiteName))
		for _, it := range s.Items {
			cls := "item"
			if it.Split == "heldout" {
				cls += " heldout"
			}
			sb.WriteString(fmt.Sprintf("<div class=\"%s\"><strong>%s</strong> [%s]: %s <span class=\"badge\">%s</span></div>\n",
				cls, it.ID, it.Split, it.Name, it.Tier))
		}
		sb.WriteString("</div>\n")
	}
	return sb.String()
}

func sanitizeNodeID(id string) string {
	return strings.ReplaceAll(strings.ReplaceAll(id, ".", "_"), "-", "_")
}

package hypotree

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"
)

// GraphFormat defines the supported graph visualization export formats.
type GraphFormat string

const (
	FormatHTML    GraphFormat = "html"
	FormatD3JSON  GraphFormat = "d3-json"
	FormatMermaid GraphFormat = "mermaid"
	FormatDOT     GraphFormat = "dot"
)

// IsValid reports whether f is a supported graph export format.
func (f GraphFormat) IsValid() bool {
	switch f {
	case FormatHTML, FormatD3JSON, FormatMermaid, FormatDOT:
		return true
	default:
		return false
	}
}

// GraphNode captures a vertex in the mathematical overlay topology.
type GraphNode struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Group        string   `json:"group"` // "corpus_anchor", "target_theorem", "stashed_overlay", "evolved_proof"
	TheoremID    string   `json:"theorem_id,omitempty"`
	TheoremName  string   `json:"theorem_name,omitempty"`
	Signature    string   `json:"signature,omitempty"`
	ExprSize     int      `json:"expr_size,omitempty"`
	BaselineSize int      `json:"baseline_size,omitempty"`
	Compression  float64  `json:"compression,omitempty"`
	ReusedCount  int      `json:"reused_count,omitempty"`
	ReusedBy     []string `json:"reused_by,omitempty"`
	ProvesURN    string   `json:"proves_urn,omitempty"`
	Color        string   `json:"color,omitempty"`
	Radius       int      `json:"radius,omitempty"`
	Description  string   `json:"description,omitempty"`
}

// GraphLink captures a directed dependency, proof, or composition edge.
type GraphLink struct {
	Source string  `json:"source"`
	Target string  `json:"target"`
	Type   string  `json:"type"` // "PROVES_ANCHOR", "REUSES_LEMMA", "SIMPLIFIES_TARGET", "SUB_THEORY_OF"
	Label  string  `json:"label"`
	Color  string  `json:"color,omitempty"`
	Width  float64 `json:"width,omitempty"`
}

// GraphStats summarizes high-level metrics for the visualization header and legend.
type GraphStats struct {
	TotalNodes        int     `json:"total_nodes"`
	TotalLinks        int     `json:"total_links"`
	TargetCount       int     `json:"target_count"`
	StashedCount      int     `json:"stashed_count"`
	EvolvedCount      int     `json:"evolved_count"`
	AnchorCount       int     `json:"anchor_count"`
	MeanCompression   float64 `json:"mean_compression"`
	CrossTheoremReuse float64 `json:"cross_theorem_reuse"`
}

// GraphTopology is the standard D3 force-directed schema {nodes, links, stats}.
type GraphTopology struct {
	Nodes []GraphNode `json:"nodes"`
	Links []GraphLink `json:"links"`
	Stats GraphStats  `json:"stats"`
}

// ExportGraphRequest configures overlay graph extraction.
type ExportGraphRequest struct {
	TelemetryJSON   []byte
	Format          GraphFormat
	IncludeBaseline bool
	Title           string
}

// ExportOverlayGraph extracts mathematical overlay nodes and links from a run
// JSON artifact and renders them in the requested visualization format.
func ExportOverlayGraph(req ExportGraphRequest) ([]byte, error) {
	if !req.Format.IsValid() {
		return nil, fmt.Errorf("hypotree/export-graph: unsupported format %q (use html, d3-json, mermaid, or dot)", req.Format)
	}

	topo, err := BuildGraphTopology(req.TelemetryJSON, req.IncludeBaseline)
	if err != nil {
		return nil, err
	}

	title := req.Title
	if strings.TrimSpace(title) == "" {
		title = "Optimal Mathematical Overlay: RelateDB Proof-DAG × Evolved Lean 4 Abstractions"
	}

	switch req.Format {
	case FormatD3JSON:
		return json.MarshalIndent(topo, "", "  ")
	case FormatMermaid:
		return []byte(RenderMermaidDAG(topo, title)), nil
	case FormatDOT:
		return []byte(RenderGraphvizDOT(topo, title)), nil
	case FormatHTML:
		return RenderD3HTML(topo, title)
	default:
		return nil, fmt.Errorf("hypotree/export-graph: unhandled format %q", req.Format)
	}
}

type telemetryStash struct {
	Name         string `json:"name"`
	Signature    string `json:"signature,omitempty"`
	UsageExample string `json:"usage_example,omitempty"`
	Code         string `json:"code,omitempty"`
	ProvesURN    string `json:"proves_urn,omitempty"`
}

type telemetryTrial struct {
	Epoch            int      `json:"epoch"`
	Arm              string   `json:"arm"`
	TheoremID        string   `json:"theorem_id"`
	Split            string   `json:"split"`
	TheoremName      string   `json:"theorem_name"`
	BaselineExprSize int      `json:"baseline_expr_size"`
	BestExprSize     int      `json:"best_expr_size"`
	CompressionRatio float64  `json:"compression_ratio"`
	Verified         bool     `json:"verified"`
	ReusedStashed    bool     `json:"reused_stashed"`
	StashedUsed      []string `json:"stashed_used,omitempty"`
	ToolCalls        int      `json:"tool_calls"`
	LLMCalls         int      `json:"llm_calls"`
	BestCode         string   `json:"best_code,omitempty"`
}

// BuildGraphTopology extracts golden master corpus anchors, target theorems,
// stashed bridge lemmas, and evolved proofs into a connected 4-tier DAG.
func BuildGraphTopology(rawJSON []byte, includeBaseline bool) (GraphTopology, error) {
	var tel struct {
		Model         string            `json:"model"`
		Epochs        int               `json:"epochs"`
		StashedLemmas []telemetryStash  `json:"stashed_lemmas"`
		Summaries     []ArmSplitSummary `json:"summaries"`
		Trials        []telemetryTrial  `json:"trials"`
	}
	if err := json.Unmarshal(rawJSON, &tel); err != nil {
		return GraphTopology{}, fmt.Errorf("hypotree/export-graph: parse telemetry json: %w", err)
	}

	var topo GraphTopology
	nodeSet := make(map[string]bool)

	// Maps for aggregation
	stashedUsage := make(map[string]int)
	stashedReusedBy := make(map[string][]string)
	bestTrialPerTh := make(map[string]telemetryTrial)

	for _, t := range tel.Trials {
		if strings.EqualFold(t.Arm, "adaptive") {
			cur, ok := bestTrialPerTh[t.TheoremID]
			if !ok || (t.Verified && t.BestExprSize > 0 && (cur.BestExprSize <= 0 || t.BestExprSize < cur.BestExprSize)) {
				bestTrialPerTh[t.TheoremID] = t
			}
			if t.ReusedStashed {
				for _, s := range tel.StashedLemmas {
					// Infer lemma reuse from code or stashed list
					if strings.Contains(t.BestCode, s.Name) || len(t.StashedUsed) > 0 {
						stashedUsage[s.Name]++
						targetLabel := fmt.Sprintf("%s (%s)", t.TheoremID, cleanThName(t.TheoremName))
						if !containsStr(stashedReusedBy[s.Name], targetLabel) {
							stashedReusedBy[s.Name] = append(stashedReusedBy[s.Name], targetLabel)
						}
					}
				}
			}
		}
	}

	// 1. Tier 1: Corpus Background Anchors (RelateDB Golden Master URNs)
	for _, s := range tel.StashedLemmas {
		urn := s.ProvesURN
		if urn == "" {
			urn = "urn:lean:decl:New.Reduction.Lattice"
		}
		anchorID := "corpus:" + urn
		shortURN := cleanURN(urn)
		if !nodeSet[anchorID] {
			nodeSet[anchorID] = true
			topo.Nodes = append(topo.Nodes, GraphNode{
				ID:          anchorID,
				Label:       shortURN,
				Group:       "corpus_anchor",
				Description: fmt.Sprintf("RelateDB Corpus Anchor: %s", urn),
				Color:       "#0969da", // Deep Navy Blue
				Radius:      16,
			})
			topo.Stats.AnchorCount++
		}
	}

	// 2. Tier 2: Stashed Bridge Lemma Nodes (Discovered Abstractions in Overlay)
	for _, s := range tel.StashedLemmas {
		nodeID := "overlay:" + s.Name
		if !nodeSet[nodeID] {
			nodeSet[nodeID] = true
			reusedTimes := stashedUsage[s.Name]
			topo.Nodes = append(topo.Nodes, GraphNode{
				ID:          nodeID,
				Label:       "★ " + s.Name,
				Group:       "stashed_overlay",
				Signature:   s.Signature,
				ReusedCount: reusedTimes,
				ReusedBy:    stashedReusedBy[s.Name],
				ProvesURN:   s.ProvesURN,
				Description: fmt.Sprintf("Stashed Bridge Lemma: Reused %dx across held-out reduction targets", reusedTimes),
				Color:       "#2da44e", // Emerald Green
				Radius:      18,
			})
			topo.Stats.StashedCount++

			// Edge: Stashed Lemma -> Proves Corpus Anchor
			if s.ProvesURN != "" {
				anchorID := "corpus:" + s.ProvesURN
				topo.Links = append(topo.Links, GraphLink{
					Source: nodeID,
					Target: anchorID,
					Type:   "PROVES_ANCHOR",
					Label:  "PROVES",
					Color:  "#2da44e",
					Width:  2.5,
				})
			}
		}
	}

	// 3. Tier 3 & 4: Target Theorems (Gold) and Consolidated Evolved Proofs (Purple)
	var orderedIDs []string
	for _, t := range tel.Trials {
		if strings.EqualFold(t.Arm, "adaptive") && !containsStr(orderedIDs, t.TheoremID) {
			orderedIDs = append(orderedIDs, t.TheoremID)
		}
	}

	for _, thID := range orderedIDs {
		t, ok := bestTrialPerTh[thID]
		if !ok {
			continue
		}

		targetID := "target:" + t.TheoremID
		thName := cleanThName(t.TheoremName)
		if !nodeSet[targetID] {
			nodeSet[targetID] = true
			topo.Nodes = append(topo.Nodes, GraphNode{
				ID:           targetID,
				Label:        fmt.Sprintf("%s: %s", t.TheoremID, thName),
				Group:        "target_theorem",
				TheoremID:    t.TheoremID,
				TheoremName:  t.TheoremName,
				BaselineSize: t.BaselineExprSize,
				Description:  fmt.Sprintf("Target Theorem: Baseline Expr.size = %s nodes", formatNum(t.BaselineExprSize)),
				Color:        "#d4a72c", // Gold / Amber
				Radius:       14,
			})
			topo.Stats.TargetCount++
		}

		// Consolidated Best Evolved Proof for this Theorem
		if t.Verified && t.BestExprSize > 0 && t.BestExprSize < t.BaselineExprSize {
			proofID := "proof:" + t.TheoremID
			if !nodeSet[proofID] {
				nodeSet[proofID] = true
				topo.Nodes = append(topo.Nodes, GraphNode{
					ID:           proofID,
					Label:        fmt.Sprintf("QED %s (-%.1f%%)", t.TheoremID, t.CompressionRatio*100),
					Group:        "evolved_proof",
					TheoremID:    t.TheoremID,
					TheoremName:  t.TheoremName,
					ExprSize:     t.BestExprSize,
					BaselineSize: t.BaselineExprSize,
					Compression:  t.CompressionRatio,
					Description:  fmt.Sprintf("Evolved Kernel Proof: %s -> %s nodes (-%.1f%% compression)", formatNum(t.BaselineExprSize), formatNum(t.BestExprSize), t.CompressionRatio*100),
					Color:        "#8250df", // Purple
					Radius:       13,
				})
				topo.Stats.EvolvedCount++

				// Edge: Evolved Proof -> Simplifies Target Theorem
				topo.Links = append(topo.Links, GraphLink{
					Source: proofID,
					Target: targetID,
					Type:   "SIMPLIFIES_TARGET",
					Label:  fmt.Sprintf("-%d nodes (-%.1f%%)", t.BaselineExprSize-t.BestExprSize, t.CompressionRatio*100),
					Color:  "#8250df",
					Width:  2.0,
				})
			}

			// Edge: Evolved Proof -> Reuses Stashed Lemma
			for _, s := range tel.StashedLemmas {
				if strings.Contains(t.BestCode, s.Name) || (t.ReusedStashed && t.Split == "heldout") {
					stashID := "overlay:" + s.Name
					topo.Links = append(topo.Links, GraphLink{
						Source: proofID,
						Target: stashID,
						Type:   "REUSES_LEMMA",
						Label:  "REUSES",
						Color:  "#2da44e",
						Width:  2.5,
					})
				}
			}
		}
	}

	topo.Stats.TotalNodes = len(topo.Nodes)
	topo.Stats.TotalLinks = len(topo.Links)
	for _, s := range tel.Summaries {
		if strings.EqualFold(s.Arm, "adaptive") && (strings.EqualFold(s.Split, "heldout") || strings.EqualFold(s.Split, "held_out")) {
			topo.Stats.MeanCompression = s.MeanCompression
			topo.Stats.CrossTheoremReuse = s.CrossTheoremReuse
		}
	}

	return topo, nil
}

// RenderMermaidDAG renders a Mermaid flowchart diagram with explicit subgraphs and edge styles.
func RenderMermaidDAG(topo GraphTopology, title string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%%%% %s\n", title))
	b.WriteString("flowchart TD\n")

	var anchors, stashed, targets, evolved []GraphNode
	for _, n := range topo.Nodes {
		switch n.Group {
		case "corpus_anchor":
			anchors = append(anchors, n)
		case "stashed_overlay":
			stashed = append(stashed, n)
		case "target_theorem":
			targets = append(targets, n)
		case "evolved_proof":
			evolved = append(evolved, n)
		}
	}

	if len(anchors) > 0 {
		b.WriteString("    subgraph Tier1[\"RelateDB Corpus Anchors\"]\n")
		for _, a := range anchors {
			safeID := sanitizeID(a.ID)
			b.WriteString(fmt.Sprintf("        %s[\"⚓ %s\"]\n", safeID, a.Label))
		}
		b.WriteString("    end\n\n")
	}

	if len(stashed) > 0 {
		b.WriteString("    subgraph Tier2[\"Discovered Bridge Lemmas (Overlay)\"]\n")
		for _, s := range stashed {
			safeID := sanitizeID(s.ID)
			b.WriteString(fmt.Sprintf("        %s[\"%s<br/>(Reused: %dx)\"]\n", safeID, s.Label, s.ReusedCount))
		}
		b.WriteString("    end\n\n")
	}

	if len(targets) > 0 {
		b.WriteString("    subgraph Tier3[\"Target Theorems\"]\n")
		for _, t := range targets {
			safeID := sanitizeID(t.ID)
			b.WriteString(fmt.Sprintf("        %s[\"%s<br/>(Base: %d)\"]\n", safeID, t.Label, t.BaselineSize))
		}
		b.WriteString("    end\n\n")
	}

	if len(evolved) > 0 {
		b.WriteString("    subgraph Tier4[\"Evolved Proof Terms (QED)\"]\n")
		for _, e := range evolved {
			safeID := sanitizeID(e.ID)
			b.WriteString(fmt.Sprintf("        %s[\"%s<br/>(%d nodes)\"]\n", safeID, e.Label, e.ExprSize))
		}
		b.WriteString("    end\n\n")
	}

	for _, l := range topo.Links {
		src := sanitizeID(l.Source)
		tgt := sanitizeID(l.Target)
		b.WriteString(fmt.Sprintf("    %s -->|\"%s\"| %s\n", src, l.Label, tgt))
	}

	b.WriteString("\n    classDef anchor fill:#ddf4ff,stroke:#0969da,stroke-width:2px;\n")
	b.WriteString("    classDef stashed fill:#dafbe1,stroke:#2da44e,stroke-width:2px;\n")
	b.WriteString("    classDef target fill:#fff8c5,stroke:#d4a72c,stroke-width:2px;\n")
	b.WriteString("    classDef evolved fill:#fbefff,stroke:#8250df,stroke-width:2px;\n")

	for _, a := range anchors {
		b.WriteString(fmt.Sprintf("    class %s anchor;\n", sanitizeID(a.ID)))
	}
	for _, s := range stashed {
		b.WriteString(fmt.Sprintf("    class %s stashed;\n", sanitizeID(s.ID)))
	}
	for _, t := range targets {
		b.WriteString(fmt.Sprintf("    class %s target;\n", sanitizeID(t.ID)))
	}
	for _, e := range evolved {
		b.WriteString(fmt.Sprintf("    class %s evolved;\n", sanitizeID(e.ID)))
	}

	return b.String()
}

// RenderGraphvizDOT renders a Graphviz DOT format digraph.
func RenderGraphvizDOT(topo GraphTopology, title string) string {
	var b strings.Builder
	b.WriteString("digraph OverlayTopology {\n")
	b.WriteString(fmt.Sprintf("    label=\"%s\";\n", title))
	b.WriteString("    rankdir=TB;\n")
	b.WriteString("    node [shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=10];\n")
	b.WriteString("    edge [fontname=\"Helvetica\", fontsize=8];\n\n")

	for _, n := range topo.Nodes {
		safeID := sanitizeID(n.ID)
		fillColor := "#ddf4ff"
		switch n.Group {
		case "stashed_overlay":
			fillColor = "#dafbe1"
		case "target_theorem":
			fillColor = "#fff8c5"
		case "evolved_proof":
			fillColor = "#fbefff"
		}
		b.WriteString(fmt.Sprintf("    %s [label=\"%s\", fillcolor=\"%s\"];\n", safeID, n.Label, fillColor))
	}

	b.WriteString("\n")
	for _, l := range topo.Links {
		src := sanitizeID(l.Source)
		tgt := sanitizeID(l.Target)
		b.WriteString(fmt.Sprintf("    %s -> %s [label=\"%s\"];\n", src, tgt, l.Label))
	}

	b.WriteString("}\n")
	return b.String()
}

// RenderD3HTML renders a self-contained interactive D3.js force-directed HTML page.
func RenderD3HTML(topo GraphTopology, title string) ([]byte, error) {
	d3JSON, err := json.Marshal(topo)
	if err != nil {
		return nil, fmt.Errorf("hypotree/export-graph: marshal d3 json: %w", err)
	}

	tmpl, err := template.New("d3_graph").Parse(d3HTMLTemplate)
	if err != nil {
		return nil, fmt.Errorf("hypotree/export-graph: parse template: %w", err)
	}

	var buf bytes.Buffer
	data := struct {
		Title      string
		D3Data     template.JS
		Nodes      int
		Links      int
		MeanComp   float64
		ReuseRate  float64
		StashCount int
	}{
		Title:      title,
		D3Data:     template.JS(string(d3JSON)),
		Nodes:      topo.Stats.TotalNodes,
		Links:      topo.Stats.TotalLinks,
		MeanComp:   topo.Stats.MeanCompression * 100,
		ReuseRate:  topo.Stats.CrossTheoremReuse * 100,
		StashCount: topo.Stats.StashedCount,
	}

	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("hypotree/export-graph: execute template: %w", err)
	}

	return buf.Bytes(), nil
}

func sanitizeID(id string) string {
	r := strings.NewReplacer(":", "_", "-", "_", ".", "_", "@", "_", " ", "_", "(", "", ")", "", "*", "", "★", "")
	return r.Replace(id)
}

func cleanURN(urn string) string {
	parts := strings.Split(urn, ":")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return urn
}

func cleanThName(name string) string {
	name = strings.TrimPrefix(name, "rh")
	name = strings.TrimPrefix(name, "m")
	name = strings.TrimPrefix(name, "c")
	name = strings.TrimPrefix(name, "r")
	if len(name) > 1 && name[0] >= '1' && name[0] <= '9' && name[1] == '_' {
		name = name[2:]
	}
	return strings.ReplaceAll(name, "_", " ")
}

func formatNum(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 1000000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%.2fM", float64(n)/1000000)
}

func containsStr(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

const d3HTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>{{.Title}}</title>
  <script src="https://d3js.org/d3.v7.min.js"></script>
  <style>
    body {
      margin: 0;
      padding: 0;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
      background: #0d1117;
      color: #e6edf3;
      overflow: hidden;
    }
    #header {
      position: absolute;
      top: 16px;
      left: 20px;
      z-index: 10;
      background: rgba(22, 27, 34, 0.92);
      backdrop-filter: blur(12px);
      padding: 14px 22px;
      border-radius: 10px;
      border: 1px solid #30363d;
      box-shadow: 0 8px 24px rgba(0,0,0,0.5);
      max-width: 480px;
    }
    #header h1 {
      margin: 0 0 6px 0;
      font-size: 15px;
      font-weight: 600;
      color: #58a6ff;
      line-height: 1.3;
    }
    #header .metrics-badge {
      display: inline-flex;
      gap: 12px;
      margin-top: 6px;
      font-size: 11px;
      color: #8b949e;
    }
    .badge-item b {
      color: #7ee787;
    }
    #legend {
      position: absolute;
      bottom: 24px;
      left: 20px;
      z-index: 10;
      background: rgba(22, 27, 34, 0.92);
      backdrop-filter: blur(12px);
      padding: 14px 18px;
      border-radius: 10px;
      border: 1px solid #30363d;
      font-size: 12px;
      box-shadow: 0 8px 24px rgba(0,0,0,0.5);
    }
    .legend-title {
      font-weight: 600;
      color: #8b949e;
      text-transform: uppercase;
      font-size: 10px;
      letter-spacing: 0.5px;
      margin-bottom: 8px;
    }
    .legend-item {
      display: flex;
      align-items: center;
      margin-bottom: 8px;
    }
    .legend-item:last-child { margin-bottom: 0; }
    .legend-dot {
      width: 14px;
      height: 14px;
      border-radius: 50%;
      margin-right: 10px;
      border: 1.5px solid #fff;
    }
    #tooltip {
      position: absolute;
      display: none;
      background: #161b22;
      border: 1px solid #58a6ff;
      border-radius: 8px;
      padding: 12px 16px;
      font-size: 12px;
      pointer-events: none;
      z-index: 100;
      max-width: 360px;
      box-shadow: 0 12px 32px rgba(0,0,0,0.8);
      line-height: 1.45;
    }
    #tooltip .tt-title {
      font-weight: 600;
      color: #58a6ff;
      font-size: 13px;
      margin-bottom: 6px;
    }
    #tooltip .tt-desc {
      color: #c9d1d9;
      margin-bottom: 6px;
    }
    #tooltip .tt-sig {
      font-family: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace;
      color: #7ee787;
      background: #0d1117;
      padding: 6px 8px;
      border-radius: 6px;
      margin-top: 6px;
      font-size: 11px;
      white-space: pre-wrap;
      word-break: break-all;
      border: 1px solid #30363d;
    }
    #tooltip .tt-reused {
      margin-top: 6px;
      font-size: 11px;
      color: #e3b341;
    }
    svg {
      width: 100vw;
      height: 100vh;
      cursor: grab;
    }
    svg:active {
      cursor: grabbing;
    }
    .link-label {
      font-size: 9px;
      fill: #8b949e;
      text-anchor: middle;
      pointer-events: none;
    }
    .node text {
      fill: #e6edf3;
      font-size: 11px;
      font-weight: 500;
      text-shadow: 0 1px 4px #000, 0 0 8px #000;
      pointer-events: none;
    }
  </style>
</head>
<body>
  <div id="header">
    <h1>{{.Title}}</h1>
    <div class="metrics-badge">
      <span class="badge-item">Compression: <b>{{printf "%.1f" .MeanComp}}%</b></span>
      <span class="badge-item">Cross-Theorem Reuse: <b>{{printf "%.1f" .ReuseRate}}%</b></span>
      <span class="badge-item">Stashed Bridge Lemmas: <b>{{.StashCount}}</b></span>
    </div>
  </div>

  <div id="legend">
    <div class="legend-title">Overlay Topology Tiers</div>
    <div class="legend-item"><div class="legend-dot" style="background:#0969da"></div><span>1. RelateDB Corpus Anchor</span></div>
    <div class="legend-item"><div class="legend-dot" style="background:#2da44e"></div><span>2. Stashed Bridge Lemma (Overlay)</span></div>
    <div class="legend-item"><div class="legend-dot" style="background:#8250df"></div><span>3. Evolved Proof Term (QED)</span></div>
    <div class="legend-item"><div class="legend-dot" style="background:#d4a72c"></div><span>4. Target Reduction Theorem</span></div>
  </div>

  <div id="tooltip"></div>
  <svg id="canvas"></svg>

  <script>
    const data = {{.D3Data}};
    const width = window.innerWidth;
    const height = window.innerHeight;

    const svg = d3.select("#canvas")
      .attr("viewBox", [0, 0, width, height]);

    const g = svg.append("g");

    svg.call(d3.zoom()
      .extent([[0, 0], [width, height]])
      .scaleExtent([0.1, 8])
      .on("zoom", ({transform}) => g.attr("transform", transform)));

    const simulation = d3.forceSimulation(data.nodes)
      .force("link", d3.forceLink(data.links).id(d => d.id).distance(130))
      .force("charge", d3.forceManyBody().strength(-450))
      .force("center", d3.forceCenter(width / 2, height / 2))
      .force("collision", d3.forceCollide().radius(d => (d.radius || 15) + 20));

    // Arrow markers
    svg.append("defs").selectAll("marker")
      .data(["PROVES_ANCHOR", "REUSES_LEMMA", "SIMPLIFIES_TARGET"])
      .join("marker")
      .attr("id", d => "arrow-" + d)
      .attr("viewBox", "0 -5 10 10")
      .attr("refX", 26)
      .attr("refY", 0)
      .attr("markerWidth", 6)
      .attr("markerHeight", 6)
      .attr("orient", "auto")
      .append("path")
      .attr("fill", d => d === "PROVES_ANCHOR" || d === "REUSES_LEMMA" ? "#2da44e" : d === "SIMPLIFIES_TARGET" ? "#8250df" : "#0969da")
      .attr("d", "M0,-5L10,0L0,5");

    const linkGroup = g.append("g");
    const link = linkGroup.selectAll("line")
      .data(data.links)
      .join("line")
      .attr("stroke", d => d.color || "#30363d")
      .attr("stroke-width", d => d.width || 1.5)
      .attr("stroke-opacity", 0.8)
      .attr("marker-end", d => "url(#arrow-" + d.type + ")");

    const linkLabel = linkGroup.selectAll(".link-label")
      .data(data.links)
      .join("text")
      .attr("class", "link-label")
      .text(d => d.label);

    const tooltip = d3.select("#tooltip");

    const node = g.append("g")
      .selectAll(".node")
      .data(data.nodes)
      .join("g")
      .attr("class", "node")
      .call(d3.drag()
        .on("start", dragstarted)
        .on("drag", dragged)
        .on("end", dragended))
      .on("mouseover", (event, d) => {
        let content = '<div class="tt-title">' + d.label + '</div>';
        if (d.description) content += '<div class="tt-desc">' + d.description + '</div>';
        if (d.reused_by && d.reused_by.length > 0) {
          content += '<div class="tt-reused">⚡ Reused by: <b>' + d.reused_by.join(', ') + '</b></div>';
        }
        if (d.signature) {
          content += '<div class="tt-sig">' + d.signature + '</div>';
        }
        tooltip.html(content)
          .style("left", (event.pageX + 18) + "px")
          .style("top", (event.pageY - 24) + "px")
          .style("display", "block");
      })
      .on("mouseout", () => tooltip.style("display", "none"));

    node.append("circle")
      .attr("r", d => d.radius || 14)
      .attr("fill", d => d.color || "#0969da")
      .attr("stroke", "#ffffff")
      .attr("stroke-width", 2.0);

    node.append("text")
      .attr("x", d => (d.radius || 14) + 6)
      .attr("y", 4)
      .text(d => d.label);

    simulation.on("tick", () => {
      link
        .attr("x1", d => d.source.x)
        .attr("y1", d => d.source.y)
        .attr("x2", d => d.target.x)
        .attr("y2", d => d.target.y);

      linkLabel
        .attr("x", d => (d.source.x + d.target.x) / 2)
        .attr("y", d => (d.source.y + d.target.y) / 2 - 4);

      node.attr("transform", d => ` + "`translate(${d.x},${d.y})`" + `);
    });

    function dragstarted(event, d) {
      if (!event.active) simulation.alphaTarget(0.3).restart();
      d.fx = d.x;
      d.fy = d.y;
    }

    function dragged(event, d) {
      d.fx = event.x;
      d.fy = event.y;
    }

    function dragended(event, d) {
      if (!event.active) simulation.alphaTarget(0);
      d.fx = null;
      d.fy = null;
    }
  </script>
</body>
</html>`

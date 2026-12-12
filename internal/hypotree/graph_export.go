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
	ID           string  `json:"id"`
	Label        string  `json:"label"`
	Group        string  `json:"group"` // "golden_master", "stashed_overlay", "evolved_proof"
	TheoremID    string  `json:"theorem_id,omitempty"`
	Signature    string  `json:"signature,omitempty"`
	ExprSize     int     `json:"expr_size,omitempty"`
	BaselineSize int     `json:"baseline_size,omitempty"`
	Compression  float64 `json:"compression,omitempty"`
	ReusedCount  int     `json:"reused_count,omitempty"`
	Color        string  `json:"color,omitempty"`
}

// GraphLink captures a directed dependency, proof, or composition edge.
type GraphLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type"` // "PROVES", "COMPOSED_WITH", "SIMPLIFIES"
	Label  string `json:"label"`
}

// GraphTopology is the standard D3 force-directed schema {nodes, links}.
type GraphTopology struct {
	Nodes []GraphNode `json:"nodes"`
	Links []GraphLink `json:"links"`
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
		title = "Markov-Oracle: Optimal Mathematical Overlay Topology"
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

// BuildGraphTopology extracts golden master targets, stashed bridge lemmas,
// and evolved proofs from run telemetry JSON bytes.
func BuildGraphTopology(rawJSON []byte, includeBaseline bool) (GraphTopology, error) {
	var tel struct {
		Model         string            `json:"model"`
		Epochs        int               `json:"epochs"`
		StashedLemmas []StashedArtifact `json:"stashed_lemmas"`
		Trials        []rawTrial        `json:"trials"`
	}
	if err := json.Unmarshal(rawJSON, &tel); err != nil {
		return GraphTopology{}, fmt.Errorf("hypotree/export-graph: parse telemetry json: %w", err)
	}

	var topo GraphTopology
	nodeSet := make(map[string]bool)
	stashedUsage := make(map[string]int)

	// Count stashed lemma reuse across all adaptive trials
	for _, t := range tel.Trials {
		if strings.EqualFold(t.Arm, "adaptive") {
			for _, u := range t.StashedUsed {
				stashedUsage[u]++
			}
		}
	}

	// 1. Add Stashed Bridge Lemma nodes (green)
	for _, s := range tel.StashedLemmas {
		nodeID := "overlay:" + s.Name
		if !nodeSet[nodeID] {
			nodeSet[nodeID] = true
			topo.Nodes = append(topo.Nodes, GraphNode{
				ID:          nodeID,
				Label:       "★ " + s.Name,
				Group:       "stashed_overlay",
				Signature:   s.Signature,
				ReusedCount: stashedUsage[s.Name],
				Color:       "#28a745", // Green
			})
		}
	}

	// 2. Add Target Theorems and Evolved Proof nodes
	for _, t := range tel.Trials {
		if !strings.EqualFold(t.Arm, "adaptive") {
			continue
		}

		targetID := "target:" + t.TheoremID
		if !nodeSet[targetID] {
			nodeSet[targetID] = true
			topo.Nodes = append(topo.Nodes, GraphNode{
				ID:           targetID,
				Label:        t.TheoremID,
				Group:        "golden_master",
				TheoremID:    t.TheoremID,
				BaselineSize: t.BaselineExprSize,
				Color:        "#007bff", // Blue
			})
		}

		// Best evolved proof node for this trial
		if t.Verified && t.BestExprSize > 0 && t.BestExprSize < t.BaselineExprSize {
			proofID := fmt.Sprintf("proof:e%d_%s", t.Epoch, t.TheoremID)
			if !nodeSet[proofID] {
				nodeSet[proofID] = true
				topo.Nodes = append(topo.Nodes, GraphNode{
					ID:           proofID,
					Label:        fmt.Sprintf("QED e%d (%d)", t.Epoch, t.BestExprSize),
					Group:        "evolved_proof",
					TheoremID:    t.TheoremID,
					ExprSize:     t.BestExprSize,
					BaselineSize: t.BaselineExprSize,
					Compression:  t.CompressionRatio,
					Color:        "#6f42c1", // Purple
				})

				// Edge: Evolved Proof -> Simplifies Target Theorem
				topo.Links = append(topo.Links, GraphLink{
					Source: proofID,
					Target: targetID,
					Type:   "SIMPLIFIES",
					Label:  fmt.Sprintf("%.1f%%", t.CompressionRatio*100),
				})
			}

			// Edge: Evolved Proof -> Reuses Stashed Lemma
			for _, st := range t.StashedUsed {
				stashID := "overlay:" + st
				topo.Links = append(topo.Links, GraphLink{
					Source: proofID,
					Target: stashID,
					Type:   "COMPOSED_WITH",
					Label:  "reuses",
				})
			}
		}
	}

	return topo, nil
}

// RenderMermaidDAG renders a Mermaid flowchart diagram from graph topology.
func RenderMermaidDAG(topo GraphTopology, title string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%%%% %s\n", title))
	b.WriteString("flowchart TD\n")

	var golden, stashed, evolved []GraphNode
	for _, n := range topo.Nodes {
		switch n.Group {
		case "golden_master":
			golden = append(golden, n)
		case "stashed_overlay":
			stashed = append(stashed, n)
		case "evolved_proof":
			evolved = append(evolved, n)
		}
	}

	if len(golden) > 0 {
		b.WriteString("    subgraph GoldenMaster[\"Golden Master Targets\"]\n")
		for _, g := range golden {
			safeID := sanitizeID(g.ID)
			b.WriteString(fmt.Sprintf("        %s[\"%s<br/>(Base: %d)\"]\n", safeID, g.Label, g.BaselineSize))
		}
		b.WriteString("    end\n\n")
	}

	if len(stashed) > 0 {
		b.WriteString("    subgraph Overlay[\"Stashed Bridge Lemmas\"]\n")
		for _, s := range stashed {
			safeID := sanitizeID(s.ID)
			b.WriteString(fmt.Sprintf("        %s[\"%s<br/>(Reused: %dx)\"]\n", safeID, s.Label, s.ReusedCount))
		}
		b.WriteString("    end\n\n")
	}

	if len(evolved) > 0 {
		b.WriteString("    subgraph Evolved[\"Evolved Proof Terms\"]\n")
		for _, e := range evolved {
			safeID := sanitizeID(e.ID)
			b.WriteString(fmt.Sprintf("        %s[\"%s<br/>(Comp: %.1f%%)\"]\n", safeID, e.Label, e.Compression*100))
		}
		b.WriteString("    end\n\n")
	}

	for _, l := range topo.Links {
		src := sanitizeID(l.Source)
		tgt := sanitizeID(l.Target)
		b.WriteString(fmt.Sprintf("    %s -->|\"%s\"| %s\n", src, l.Label, tgt))
	}

	b.WriteString("\n    classDef golden fill:#e7f1ff,stroke:#007bff,stroke-width:2px;\n")
	b.WriteString("    classDef stashed fill:#d4edda,stroke:#28a745,stroke-width:2px;\n")
	b.WriteString("    classDef evolved fill:#f3e8fd,stroke:#6f42c1,stroke-width:2px;\n")

	for _, g := range golden {
		b.WriteString(fmt.Sprintf("    class %s golden;\n", sanitizeID(g.ID)))
	}
	for _, s := range stashed {
		b.WriteString(fmt.Sprintf("    class %s stashed;\n", sanitizeID(s.ID)))
	}
	for _, e := range evolved {
		b.WriteString(fmt.Sprintf("    class %s evolved;\n", sanitizeID(e.ID)))
	}

	return b.String()
}

// RenderGraphvizDOT renders Graphviz DOT format digraph.
func RenderGraphvizDOT(topo GraphTopology, title string) string {
	var b strings.Builder
	b.WriteString("digraph OverlayTopology {\n")
	b.WriteString(fmt.Sprintf("    label=\"%s\";\n", title))
	b.WriteString("    rankdir=TB;\n")
	b.WriteString("    node [shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=10];\n")
	b.WriteString("    edge [fontname=\"Helvetica\", fontsize=8];\n\n")

	for _, n := range topo.Nodes {
		safeID := sanitizeID(n.ID)
		fillColor := "#e7f1ff"
		if n.Group == "stashed_overlay" {
			fillColor = "#d4edda"
		} else if n.Group == "evolved_proof" {
			fillColor = "#f3e8fd"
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
		Title  string
		D3Data template.JS
		Nodes  int
		Links  int
	}{
		Title:  title,
		D3Data: template.JS(string(d3JSON)),
		Nodes:  len(topo.Nodes),
		Links:  len(topo.Links),
	}

	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("hypotree/export-graph: execute template: %w", err)
	}

	return buf.Bytes(), nil
}

func sanitizeID(id string) string {
	r := strings.NewReplacer(":", "_", "-", "_", ".", "_", "@", "_", " ", "_")
	return r.Replace(id)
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
      background: #0f141c;
      color: #e6edf3;
      overflow: hidden;
    }
    #header {
      position: absolute;
      top: 16px;
      left: 20px;
      z-index: 10;
      background: rgba(22, 27, 34, 0.85);
      backdrop-filter: blur(8px);
      padding: 12px 20px;
      border-radius: 8px;
      border: 1px solid #30363d;
      box-shadow: 0 4px 12px rgba(0,0,0,0.4);
    }
    #header h1 {
      margin: 0 0 4px 0;
      font-size: 16px;
      font-weight: 600;
      color: #58a6ff;
    }
    #header p {
      margin: 0;
      font-size: 12px;
      color: #8b949e;
    }
    #legend {
      position: absolute;
      bottom: 20px;
      left: 20px;
      z-index: 10;
      background: rgba(22, 27, 34, 0.85);
      backdrop-filter: blur(8px);
      padding: 12px 16px;
      border-radius: 8px;
      border: 1px solid #30363d;
      font-size: 12px;
    }
    .legend-item {
      display: flex;
      align-items: center;
      margin-bottom: 6px;
    }
    .legend-item:last-child { margin-bottom: 0; }
    .legend-dot {
      width: 12px;
      height: 12px;
      border-radius: 50%;
      margin-right: 8px;
    }
    #tooltip {
      position: absolute;
      display: none;
      background: #161b22;
      border: 1px solid #58a6ff;
      border-radius: 6px;
      padding: 10px 14px;
      font-size: 12px;
      pointer-events: none;
      z-index: 100;
      max-width: 320px;
      box-shadow: 0 8px 24px rgba(0,0,0,0.6);
      line-height: 1.4;
    }
    #tooltip .tt-title {
      font-weight: 600;
      color: #58a6ff;
      margin-bottom: 4px;
    }
    #tooltip .tt-sig {
      font-family: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace;
      color: #7ee787;
      background: #0d1117;
      padding: 4px 6px;
      border-radius: 4px;
      margin-top: 4px;
      white-space: pre-wrap;
      word-break: break-all;
    }
    svg {
      width: 100vw;
      height: 100vh;
      cursor: grab;
    }
    svg:active {
      cursor: grabbing;
    }
    .link {
      stroke: #30363d;
      stroke-opacity: 0.8;
      stroke-width: 1.5px;
    }
    .node text {
      fill: #e6edf3;
      font-size: 11px;
      font-weight: 500;
      text-shadow: 0 1px 4px #000;
      pointer-events: none;
    }
  </style>
</head>
<body>
  <div id="header">
    <h1>{{.Title}}</h1>
    <p>{{.Nodes}} Nodes · {{.Links}} Overlay Links · Drag nodes, scroll to zoom</p>
  </div>

  <div id="legend">
    <div class="legend-item"><div class="legend-dot" style="background:#007bff"></div><span>Golden Master Target</span></div>
    <div class="legend-item"><div class="legend-dot" style="background:#28a745"></div><span>Stashed Bridge Lemma</span></div>
    <div class="legend-item"><div class="legend-dot" style="background:#6f42c1"></div><span>Evolved Proof Term</span></div>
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
      .force("link", d3.forceLink(data.links).id(d => d.id).distance(100))
      .force("charge", d3.forceManyBody().strength(-350))
      .force("center", d3.forceCenter(width / 2, height / 2))
      .force("collision", d3.forceCollide().radius(30));

    // Arrow markers
    svg.append("defs").selectAll("marker")
      .data(["SIMPLIFIES", "COMPOSED_WITH"])
      .join("marker")
      .attr("id", d => "arrow-" + d)
      .attr("viewBox", "0 -5 10 10")
      .attr("refX", 22)
      .attr("refY", 0)
      .attr("markerWidth", 6)
      .attr("markerHeight", 6)
      .attr("orient", "auto")
      .append("path")
      .attr("fill", d => d === "COMPOSED_WITH" ? "#28a745" : "#58a6ff")
      .attr("d", "M0,-5L10,0L0,5");

    const link = g.append("g")
      .selectAll("line")
      .data(data.links)
      .join("line")
      .attr("class", "link")
      .attr("stroke", d => d.type === "COMPOSED_WITH" ? "#28a745" : "#388bfd")
      .attr("marker-end", d => "url(#arrow-" + d.type + ")");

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
        if (d.group === "golden_master") {
          content += '<div>Baseline Expr.size: <b>' + (d.baseline_size || 0).toLocaleString() + '</b></div>';
        } else if (d.group === "stashed_overlay") {
          content += '<div>Reused in Held-Out: <b>' + (d.reused_count || 0) + ' times</b></div>';
          if (d.signature) content += '<div class="tt-sig">' + d.signature + '</div>';
        } else if (d.group === "evolved_proof") {
          content += '<div>Kernel Expr.size: <b>' + (d.expr_size || 0).toLocaleString() + '</b></div>';
          content += '<div>Compression: <b>' + ((d.compression || 0) * 100).toFixed(1) + '%</b></div>';
        }
        tooltip.html(content)
          .style("left", (event.pageX + 15) + "px")
          .style("top", (event.pageY - 20) + "px")
          .style("display", "block");
      })
      .on("mouseout", () => tooltip.style("display", "none"));

    node.append("circle")
      .attr("r", d => d.group === "stashed_overlay" ? 14 : d.group === "golden_master" ? 12 : 9)
      .attr("fill", d => d.color || "#007bff")
      .attr("stroke", "#ffffff")
      .attr("stroke-width", 1.5);

    node.append("text")
      .attr("x", 16)
      .attr("y", 4)
      .text(d => d.label);

    simulation.on("tick", () => {
      link
        .attr("x1", d => d.source.x)
        .attr("y1", d => d.source.y)
        .attr("x2", d => d.target.x)
        .attr("y2", d => d.target.y);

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

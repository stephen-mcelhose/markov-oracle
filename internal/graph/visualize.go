package graph

import (
	"fmt"
	"sort"
	"strings"

	relate "github.com/relatedb/relate/clients/go"
)

// ExportTopologyMermaid queries a Relate knowledge graph (and optional Relate
// provenance database) and renders learned [:SEE_ALSO] shortcuts alongside
// (Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol) provenance edges as a
// Mermaid flowchart for inspection and demos.
func ExportTopologyMermaid(dbPath, provenanceDBPath string) (string, error) {
	shortcuts, err := ListOptimizerShortcuts(dbPath)
	if err != nil {
		return "", fmt.Errorf("graph: list shortcuts for visualization: %w", err)
	}

	var b strings.Builder
	b.WriteString("flowchart LR\n")

	routers, _ := ListTopicRouters(dbPath)
	if len(routers) > 0 {
		b.WriteString("  subgraph CoreRouters[\"Hub-and-Spoke (:TopicRouter) Core Hubs\"]\n")
		for _, rt := range routers {
			rid := mermaidID(rt.ID)
			fmt.Fprintf(&b, "    %s{{%q}}\n", rid, "Hub: "+rt.Name)
			for _, sym := range rt.Symbols {
				fmt.Fprintf(&b, "    %s -->|ROUTES_TO| %s[%q]\n", rid, mermaidID(sym), shortURN(sym))
			}
		}
		b.WriteString("  end\n")
	}

	if len(shortcuts) > 0 {
		sort.Slice(shortcuts, func(i, j int) bool {
			if shortcuts[i].Weight != shortcuts[j].Weight {
				return shortcuts[i].Weight > shortcuts[j].Weight
			}
			if shortcuts[i].FromEntity != shortcuts[j].FromEntity {
				return shortcuts[i].FromEntity < shortcuts[j].FromEntity
			}
			return shortcuts[i].ToEntity < shortcuts[j].ToEntity
		})
		b.WriteString("  subgraph LearnedShortcuts[\"Learned [:SEE_ALSO] Shortcuts\"]\n")
		for _, sc := range shortcuts {
			fromID := mermaidID(sc.FromEntity)
			toID := mermaidID(sc.ToEntity)
			fmt.Fprintf(&b, "    %s[%q] -->|\"SEE_ALSO (w=%.1f)\"| %s[%q]\n",
				fromID, shortURN(sc.FromEntity), sc.Weight, toID, shortURN(sc.ToEntity))
		}
		b.WriteString("  end\n")
	}

	if strings.TrimSpace(provenanceDBPath) != "" {
		db, openErr := relate.OpenReadOnly(provenanceDBPath)
		if openErr == nil {
			trajs, lErr := LoadTrajectories(db)
			db.Close()
			if lErr == nil && len(trajs) > 0 {
				b.WriteString("  subgraph Provenance[\"Relate Tool-Call Provenance\"]\n")
				maxSessions := len(trajs)
				if maxSessions > 10 {
					maxSessions = 10
				}
				for _, tr := range trajs[:maxSessions] {
					sid := mermaidID("sess_" + tr.SessionID)
					fmt.Fprintf(&b, "    %s([%q])\n", sid, tr.SessionID)
					for _, c := range tr.Calls {
						cid := mermaidID(fmt.Sprintf("call_%s_%d", tr.SessionID, c.Seq))
						label := fmt.Sprintf("%d:%s (%s)", c.Seq, c.ToolName, c.Status)
						fmt.Fprintf(&b, "    %s --> %s[%q]\n", sid, cid, label)
						for _, u := range c.TouchedURNs {
							fmt.Fprintf(&b, "    %s -. TOUCHED .-> %s[%q]\n", cid, mermaidID(u), shortURN(u))
						}
					}
				}
				b.WriteString("  end\n")
			}
		}
	}

	if len(routers) == 0 && len(shortcuts) == 0 && strings.TrimSpace(provenanceDBPath) == "" {
		b.WriteString("  Empty[\"No learned [:SEE_ALSO] shortcuts yet — run train-and-improve --apply-cypher\"]\n")
	}
	return b.String(), nil
}

func mermaidID(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return "n_" + b.String()
}

func shortURN(urn string) string {
	const prefix = "urn:markov:"
	if strings.HasPrefix(urn, prefix) {
		return strings.TrimPrefix(urn, prefix)
	}
	return urn
}

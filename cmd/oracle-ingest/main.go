package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
)

func main() {
	_ = dotenv.Load()
	markovDir := flag.String("markov", "../markov", "path to markov repository root")
	rulesFlag := flag.String("rules", "", "comma-separated directories of optional workspace rules")
	outURI := flag.String("out", "data/markov.rl", "output Relate database URI (.rl bundle or Parquet directory)")
	rawMode := flag.Bool("raw", false, "build raw unoptimized knowledge graph without (:TopicRouter) hubs, (:Fact) nodes, or preserved shortcuts")
	flag.Parse()

	if err := run(*markovDir, parseCommaDirs(*rulesFlag), *outURI, *rawMode); err != nil {
		fmt.Fprintf(os.Stderr, "oracle-ingest: %v\n", err)
		os.Exit(1)
	}
}

func parseCommaDirs(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	dirs := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			dirs = append(dirs, trimmed)
		}
	}
	return dirs
}

func run(markovDir string, ruleDirs []string, outURI string, rawMode bool) error {
	surfacePath := filepath.Join(markovDir, "docs", "surface", "surface.jsonld")
	surface, err := schema.ParseSurfaceFile(surfacePath)
	if err != nil {
		return fmt.Errorf("parse surface %q: %w", surfacePath, err)
	}

	bundle, err := kb.LoadBundle(markovDir, ruleDirs, surface)
	if err != nil {
		return fmt.Errorf("load knowledge bundle from %q: %w", markovDir, err)
	}

	// Preserve any previously learned oracle_optimizer [:SEE_ALSO] edges so
	// running `make ingest` does not wipe accumulated graph optimizations unless -raw is set.
	var preservedShortcuts []selfimprove.GraphReorganizationSuggestion
	if outURI != ":memory:" {
		if !rawMode {
			if _, statErr := os.Stat(outURI); statErr == nil {
				if existing, lErr := graph.ListOptimizerShortcuts(outURI); lErr == nil {
					for _, sc := range existing {
						preservedShortcuts = append(preservedShortcuts, selfimprove.GraphReorganizationSuggestion{
							FromEntity:   sc.FromEntity,
							ToEntity:     sc.ToEntity,
							ProposedEdge: "SEE_ALSO",
							Params:       map[string]any{"weight": sc.Weight},
						})
					}
				}
			}
		}
		parent := filepath.Dir(outURI)
		if parent != "" && parent != "." {
			if err := os.MkdirAll(parent, 0o755); err != nil {
				return fmt.Errorf("create output directory %q: %w", parent, err)
			}
		}
	}

	db, err := relate.Open(outURI)
	if err != nil {
		return fmt.Errorf("open relate db %q: %w", outURI, err)
	}

	stats, err := graph.LoadKnowledgeGraph(db, surface, bundle)
	if err != nil {
		db.Close()
		return fmt.Errorf("load knowledge graph: %w", err)
	}

	replayed := 0
	var ro *graph.ReadStore
	if outURI == ":memory:" {
		defer db.Close()
		ro = graph.NewReadStoreFromDB(db)
	} else {
		db.Close()
		if len(preservedShortcuts) > 0 {
			if n, rErr := graph.ApplyShortcutSuggestions(outURI, preservedShortcuts); rErr == nil {
				replayed = n
			}
		}
		if !rawMode {
			// Idempotently seed Hub-and-Spoke (:TopicRouter) core hubs and (:Fact) pitfalls.
			_, _ = graph.ApplyTopicRouters(outURI, graph.DefaultTopicRouters())
			_, _ = graph.ApplyOperationalFacts(outURI, graph.DefaultEmpiricalFacts())
		}

		ro, err = graph.OpenReadOnly(outURI)
		if err != nil {
			return fmt.Errorf("reopen read-only %q: %w", outURI, err)
		}
		defer ro.Close()
	}

	counts, err := ro.GraphCounts()
	if err != nil {
		return fmt.Errorf("verify graph counts: %w", err)
	}

	fmt.Printf("Ingested markov knowledge graph into %s\n", outURI)
	var totalNodes int64
	for _, label := range graph.PrimaryLabels() {
		n := counts[label]
		totalNodes += n
		fmt.Printf("  %-18s %d\n", label+":", n)
	}
	fmt.Printf("  %-18s %d (loaded: %d)\n", "TotalNodes:", totalNodes, stats.TotalNodes())
	fmt.Printf("  %-18s %d (loaded: %d, preserved shortcuts: %d)\n", "Edges:", counts["Edges"], stats.Edges, replayed)

	return nil
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
	leandagrelate "github.com/stephen-mcelhose/markov-oracle/internal/leandag/relate"
)

type ingestReport struct {
	Corpus       string            `json:"corpus"`
	PinnedSHA    string            `json:"pinned_sha"`
	DBPath       string            `json:"db_path"`
	ValidateOnly bool              `json:"validate_only"`
	ParsedCounts map[string]int    `json:"parsed_counts"`
	Persisted    leandag.SaveStats `json:"persisted,omitempty"`
	TopHotspots  []leandag.Hotspot `json:"top_hotspots"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "leandag-ingest: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("leandag-ingest", flag.ContinueOnError)
	corpusDir := fs.String("corpus", "", "path to Lean 4 src/ directory (treated strictly as untrusted UTF-8 text)")
	corpusName := fs.String("name", "riemann-hypothesis", "corpus identifier recorded on :Module nodes")
	pinnedSHA := fs.String("sha", "", "pinned upstream git commit SHA")
	dbPath := fs.String("db", "experiments/lean-rh-evolution/data/lean_dag.rl", "output isolated RelateDB path")
	minLines := fs.Int("min-proof-lines", 15, "minimum static proof lines for hotspot ranking")
	topN := fs.Int("top", 20, "number of top (proof_lines * in_degree) hotspots to emit")
	validateOnly := fs.Bool("validate-only", false, "parse and profile hotspots without writing RelateDB")
	outJSON := fs.String("out-json", "", "optional path to write structured JSON report")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *corpusDir == "" {
		return fmt.Errorf("--corpus is required")
	}

	graph, err := leandag.ParseCorpus(*corpusDir, *corpusName, *pinnedSHA)
	if err != nil {
		return err
	}

	hotspots := leandag.RankHotspots(graph, *minLines, *topN)

	report := ingestReport{
		Corpus:       *corpusName,
		PinnedSHA:    *pinnedSHA,
		DBPath:       *dbPath,
		ValidateOnly: *validateOnly,
		ParsedCounts: map[string]int{
			"modules":       len(graph.Modules),
			"imports":       len(graph.Imports),
			"declarations":  len(graph.Declarations),
			"proofs":        len(graph.Proofs),
			"type_mentions": len(graph.TypeMentions),
			"proof_uses":    len(graph.ProofUses),
			"attributes":    len(graph.Attributes),
		},
		TopHotspots: hotspots,
	}

	if !*validateOnly {
		store, err := leandagrelate.Open(*dbPath)
		if err != nil {
			return err
		}
		defer store.Close()

		stats, err := store.SaveCorpus(context.Background(), graph)
		if err != nil {
			return err
		}
		report.Persisted = stats
	}

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if *outJSON != "" {
		if err := os.WriteFile(*outJSON, encoded, 0o644); err != nil {
			return err
		}
	}
	fmt.Println(string(encoded))
	return nil
}

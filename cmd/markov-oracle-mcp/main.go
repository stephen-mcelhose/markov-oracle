package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/mcpserver"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
)

const (
	defaultDBPath         = "data/markov.rl"
	defaultMarkovDir      = "../markov"
	defaultProvenancePath = "data/provenance.jsonl"
)

var defaultAllowedWebDomains = []string{
	"pkg.go.dev",
	"go.dev",
	"github.com",
	"en.wikipedia.org",
}

func main() {
	_ = dotenv.Load()
	// Reserve stdout strictly for MCP JSON-RPC frames.
	log.SetOutput(os.Stderr)
	flag.CommandLine.SetOutput(os.Stderr)

	dbPath := flag.String("db", envOrDefault("ORACLE_DB_PATH", defaultDBPath), "path to read-only Relate database (.rl bundle or Parquet directory)")
	markovDir := flag.String("markov", envOrDefault("ORACLE_MARKOV_DIR", defaultMarkovDir), "path to local markov repository checkout")
	provenancePath := flag.String("provenance", envOrDefault("ORACLE_PROVENANCE_PATH", defaultProvenancePath), "path to persistent JSONL provenance ledger")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, *dbPath, *markovDir, *provenancePath); err != nil {
		fmt.Fprintf(os.Stderr, "markov-oracle-mcp: %v\n", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func run(ctx context.Context, dbPath, markovDir, provenancePath string) error {
	store, err := graph.OpenReadOnly(dbPath)
	if err != nil {
		return fmt.Errorf("open read-only graph %q: %w", dbPath, err)
	}
	defer store.Close()

	runner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	if err != nil {
		return fmt.Errorf("init sandbox runner %q: %w", markovDir, err)
	}

	svc, err := tools.NewService(store, runner)
	if err != nil {
		return fmt.Errorf("init tools service: %w", err)
	}
	svc.SetWebFetchPolicy(tools.WebFetchPolicy{
		AllowedDomains: defaultAllowedWebDomains,
	})
	if strings.TrimSpace(provenancePath) != "" {
		if fileStore, pErr := provenance.NewFileStore(provenancePath, 5000); pErr == nil {
			svc.SetProvenanceStore(fileStore)
		}
	}

	err = mcpserver.RunStdio(ctx, svc)
	if err != nil && errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}

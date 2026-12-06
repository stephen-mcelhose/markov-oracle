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

	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/mcpserver"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
)

const (
	defaultDBPath    = "data/markov.rl"
	defaultMarkovDir = "../markov"
)

func main() {
	// Reserve stdout strictly for MCP JSON-RPC frames.
	log.SetOutput(os.Stderr)
	flag.CommandLine.SetOutput(os.Stderr)

	dbPath := flag.String("db", envOrDefault("ORACLE_DB_PATH", defaultDBPath), "path to read-only Relate database (.rl bundle or Parquet directory)")
	markovDir := flag.String("markov", envOrDefault("ORACLE_MARKOV_DIR", defaultMarkovDir), "path to local markov repository checkout")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, *dbPath, *markovDir); err != nil {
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

func run(ctx context.Context, dbPath, markovDir string) error {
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

	err = mcpserver.RunStdio(ctx, svc)
	if err != nil && errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}

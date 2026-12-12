package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "hypo-tree",
		Short: "Guided Hypothesis-Tree & Autonomous Experiment Coordinator",
		Long: `hypo-tree coordinates falsifiable, single-knob research experiments across
a persistent Guided Hypothesis Tree (HTR).

It separates MVP governance primitives (track scaffolding, pre-registration,
declarative suite validation, Copy-on-Write DB isolation, backpropagation,
run diffing, and gated promotion) from pluggable domain extension points
(Lean 4 Docker kernel oracle, Go test runners, ML evaluators, and Golden Master
merge adapters).`,
		SilenceUsage: true,
	}

	root.AddCommand(newExpCmd())
	return root
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "hypo-tree: %v\n", err)
		os.Exit(1)
	}
}

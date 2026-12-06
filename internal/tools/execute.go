package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
)

// RunMarkovGoInput defines the request DTO for RunMarkovGo.
type RunMarkovGoInput struct {
	Code              string   `json:"code" jsonschema:"Complete Go source for package main to execute in the sandbox against the local markov module."`
	Symbols           []string `json:"symbols,omitempty" jsonschema:"Optional markov symbol URNs or names whose PROVES invariants are automatically collected and verified against emitted witnesses."`
	ClaimedInvariants []string `json:"claimed_invariants,omitempty" jsonschema:"Optional additional invariant IDs or checker names to verify against emitted witnesses."`
}

// RunMarkovGoOutput summarizes sandbox compilation, execution, rule linting,
// and numerical invariant verification.
type RunMarkovGoOutput struct {
	ExitCode       int                       `json:"exit_code"`
	Stdout         string                    `json:"stdout"`
	Stderr         string                    `json:"stderr"`
	Truncated      bool                      `json:"truncated"`
	DurationMs     int64                     `json:"duration_ms"`
	RuleViolations []sandbox.RuleViolation   `json:"rule_violations,omitempty"`
	Verdicts       []verify.InvariantVerdict `json:"verdicts,omitempty"`
	Verified       bool                      `json:"verified"`
	Warnings       []string                  `json:"warnings,omitempty"`
}

// RunMarkovGo enriches a Go snippet with graph-sourced anti-terms and symbol
// PROVES invariants, then runs and verifies it through the configured CodeRunner.
func (s *Service) RunMarkovGo(ctx context.Context, in RunMarkovGoInput) (out RunMarkovGoOutput, retErr error) {
	start := time.Now()
	var resolvedURNs []string
	defer func() {
		status := provenance.StatusCommitted
		errMsg := ""
		if retErr != nil {
			status = provenance.StatusError
			errMsg = retErr.Error()
		} else if out.Verified {
			status = provenance.StatusVerified
		} else if out.ExitCode != 0 {
			status = provenance.StatusError
			trimmedErr := strings.TrimSpace(out.Stderr)
			if len(trimmedErr) > 300 {
				trimmedErr = trimmedErr[:300]
			}
			errMsg = fmt.Sprintf("exit %d: %s", out.ExitCode, trimmedErr)
		}
		s.provenance.Record(provenance.ToolCallRecord{
			SessionID:   provenance.SessionIDFromContext(ctx),
			ToolName:    "run_markov_go",
			Status:      status,
			TouchedURNs: resolvedURNs,
			Duration:    time.Since(start),
			Error:       errMsg,
		})
	}()

	ctx = effectiveContext(ctx)
	if err := ctx.Err(); err != nil {
		return RunMarkovGoOutput{}, err
	}
	if strings.TrimSpace(in.Code) == "" {
		return RunMarkovGoOutput{}, fmt.Errorf("%w: code MUST be non-empty", ErrInvalidInput)
	}

	var warnings []string

	antiTerms, err := s.reader.AllAntiTerms()
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("failed to load anti-terms from graph: %v", err))
		antiTerms = nil
	}

	var symbolInvs []string
	seenURN := make(map[string]struct{}, len(in.Symbols))
	for _, sym := range trimNonEmpty(in.Symbols) {
		card, symErr := s.reader.OperatorContext(sym)
		if symErr != nil {
			warnings = append(warnings, fmt.Sprintf("symbol %q could not be resolved for invariants: %v", sym, symErr))
			continue
		}
		if card == nil {
			continue
		}
		if card.ID != "" {
			if _, dup := seenURN[card.ID]; !dup {
				seenURN[card.ID] = struct{}{}
				resolvedURNs = append(resolvedURNs, card.ID)
			}
		}
		for _, inv := range card.Invariants {
			if inv.ID != "" {
				symbolInvs = append(symbolInvs, inv.ID)
			}
		}
	}

	mergedInvariants := dedupSortedStrings(symbolInvs, in.ClaimedInvariants)

	res, runErr := s.runner.Run(ctx, sandbox.RunRequest{
		Code:              in.Code,
		AntiTerms:         antiTerms,
		ClaimedInvariants: mergedInvariants,
	})

	out = RunMarkovGoOutput{
		Warnings: warnings,
	}
	if res != nil {
		out.ExitCode = res.ExitCode
		out.Stdout = res.Stdout
		out.Stderr = res.Stderr
		out.Truncated = res.Truncated
		out.DurationMs = res.Duration.Milliseconds()
		out.RuleViolations = res.RuleViolations
		out.Verdicts = res.Verdicts
		out.Verified = res.Verified
	}
	if runErr != nil {
		return out, runErr
	}
	if res == nil {
		return out, errors.New("tools: code runner returned nil result")
	}
	return out, nil
}

package provenance

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxLedgerLineBytes = 4 * 1024 * 1024

// NewFileStore initializes a Store backed by an append-only JSONL ledger at
// path. Existing records in path are replayed into memory on startup so
// cross-session trajectories survive process restarts.
func NewFileStore(path string, maxHistory int) (*Store, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, fmt.Errorf("provenance: ledger path must be non-empty")
	}
	if err := os.MkdirAll(filepath.Dir(trimmed), 0o755); err != nil {
		return nil, fmt.Errorf("provenance: create ledger directory: %w", err)
	}

	s := NewStore(maxHistory)
	if err := s.replayLedger(trimmed); err != nil {
		return nil, err
	}
	s.ledgerPath = trimmed
	return s, nil
}

func (s *Store) replayLedger(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("provenance: open ledger %q: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLedgerLineBytes)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec ToolCallRecord
		if uErr := json.Unmarshal([]byte(line), &rec); uErr != nil {
			return fmt.Errorf("provenance: parse ledger %q line %d: %w", path, lineNo, uErr)
		}
		s.recordInMemory(rec)
	}
	if sErr := scanner.Err(); sErr != nil {
		return fmt.Errorf("provenance: scan ledger %q: %w", path, sErr)
	}
	return nil
}

// appendToLedger writes rec as a single JSON line to s.ledgerPath.
// Caller MUST hold s.mu.
func (s *Store) appendToLedger(rec ToolCallRecord) (retErr error) {
	if s.ledgerPath == "" {
		return nil
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("provenance: marshal ledger record: %w", err)
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(s.ledgerPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("provenance: open ledger %q for append: %w", s.ledgerPath, err)
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("provenance: close ledger %q: %w", s.ledgerPath, closeErr)
		}
	}()
	if _, err := f.Write(raw); err != nil {
		return fmt.Errorf("provenance: append ledger %q: %w", s.ledgerPath, err)
	}
	return nil
}

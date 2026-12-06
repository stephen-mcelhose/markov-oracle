package provenance

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NewFileStore initializes a Store backed by an append-only JSONL ledger at
// path. Existing records in path are replayed into memory on startup so
// cross-session trajectories survive process restarts.
func NewFileStore(path string, maxHistory int) (*Store, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, fmt.Errorf("provenance: ledger path MUST be non-empty")
	}
	if err := os.MkdirAll(filepath.Dir(trimmed), 0o755); err != nil {
		return nil, fmt.Errorf("provenance: create ledger directory: %w", err)
	}

	s := NewStore(maxHistory)

	if f, err := os.Open(trimmed); err == nil {
		scanner := bufio.NewScanner(f)
		// Allow large tool call records (up to 4 MiB per line).
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var rec ToolCallRecord
			if uErr := json.Unmarshal([]byte(line), &rec); uErr != nil {
				_ = f.Close()
				return nil, fmt.Errorf("provenance: parse ledger %q line %d: %w", trimmed, lineNo, uErr)
			}
			s.recordInMemory(rec)
		}
		if sErr := scanner.Err(); sErr != nil {
			_ = f.Close()
			return nil, fmt.Errorf("provenance: scan ledger %q: %w", trimmed, sErr)
		}
		_ = f.Close()
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("provenance: open ledger %q: %w", trimmed, err)
	}

	s.ledgerPath = trimmed
	return s, nil
}

// appendToLedger writes rec as a single JSON line to s.ledgerPath.
// Caller MUST hold s.mu.
func (s *Store) appendToLedger(rec ToolCallRecord) {
	if s.ledgerPath == "" {
		return
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(s.ledgerPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(raw)
	_ = f.Close()
}

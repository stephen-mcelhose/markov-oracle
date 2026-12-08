package provenance

import (
	"context"
	"strings"
	"sync"
	"time"
)

type sessionIDKey struct{}

// WithSessionID attaches a session identifier to ctx so downstream tool calls
// record provenance against distinct session trajectories instead of conflating
// all executions into "default".
func WithSessionID(ctx context.Context, sessionID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	trimmed := strings.TrimSpace(sessionID)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, sessionIDKey{}, trimmed)
}

// SessionIDFromContext extracts a session identifier previously attached via
// WithSessionID, returning "" when unset.
func SessionIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(sessionIDKey{}).(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// CallStatus represents the terminal state of a single tool invocation.
type CallStatus string

const (
	StatusCommitted  CallStatus = "committed"
	StatusRead       CallStatus = "read"
	StatusRolledBack CallStatus = "rolled_back"
	StatusVerified   CallStatus = "verified"
	StatusError      CallStatus = "error"

	defaultMaxHistory         = 1000
	defaultMaxSessions        = 500
	defaultMaxCallsPerSession = 500
)

// Valid reports whether s is one of the five closed CallStatus values.
func (s CallStatus) Valid() bool {
	switch s {
	case StatusCommitted, StatusRead, StatusRolledBack, StatusVerified, StatusError:
		return true
	default:
		return false
	}
}

// ToolCallRecord captures the provenance of a single tool invocation,
// tracking what knowledge nodes were touched (read or generated).
type ToolCallRecord struct {
	SessionID   string        `json:"session_id"`
	Seq         int           `json:"seq"`
	ToolName    string        `json:"tool_name"`
	Intent      string        `json:"intent,omitempty"`
	Status      CallStatus    `json:"status"`
	TouchedURNs []string      `json:"touched_urns,omitempty"`
	Duration    time.Duration `json:"duration"`
	Timestamp   time.Time     `json:"timestamp"`
	Error       string        `json:"error,omitempty"`
}

// SessionTrajectory groups an ordered sequence of tool call records.
type SessionTrajectory struct {
	SessionID string           `json:"session_id"`
	StartTime time.Time        `json:"start_time"`
	EndTime   time.Time        `json:"end_time"`
	Calls     []ToolCallRecord `json:"calls"`
	Success   bool             `json:"success"`
}

// Store maintains a bounded, thread-safe audit log of tool execution provenance,
// optionally backed by an append-only JSONL ledger for cross-session persistence.
type Store struct {
	mu                 sync.RWMutex
	trajectories       map[string]*SessionTrajectory
	sessionOrder       []string
	history            []ToolCallRecord
	maxHistory         int
	maxSessions        int
	maxCallsPerSession int
	ledgerPath         string
	lastWriteErr       error
}

// NewStore initializes a thread-safe provenance store with bounded history and session capacity.
func NewStore(maxHistory int) *Store {
	if maxHistory <= 0 {
		maxHistory = defaultMaxHistory
	}
	return &Store{
		trajectories:       make(map[string]*SessionTrajectory),
		maxHistory:         maxHistory,
		maxSessions:        defaultMaxSessions,
		maxCallsPerSession: defaultMaxCallsPerSession,
	}
}

// Record appends a tool call to the session trajectory, global history, and
// durable ledger (when configured via NewFileStore). Any ledger write failure
// is retained and inspectable via LastWriteError.
func (s *Store) Record(rec ToolCallRecord) {
	_ = s.RecordErr(rec)
}

// RecordErr appends a tool call to the session trajectory, global history, and
// durable ledger (when configured via NewFileStore), returning any ledger write error.
func (s *Store) RecordErr(rec ToolCallRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	normalized := s.recordInMemory(rec)
	err := s.appendToLedger(normalized)
	s.lastWriteErr = err
	return err
}

// LastWriteError returns the error from the most recent durable ledger append, if any.
func (s *Store) LastWriteError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastWriteErr
}

// recordInMemory appends rec to bounded in-memory trajectories and history.
// Caller MUST hold s.mu.
func (s *Store) recordInMemory(rec ToolCallRecord) ToolCallRecord {
	rec = cloneRecord(rec)
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now().UTC()
	}

	sessionID := strings.TrimSpace(rec.SessionID)
	if sessionID == "" {
		sessionID = "default"
	}
	rec.SessionID = sessionID

	traj, ok := s.trajectories[sessionID]
	if !ok {
		if len(s.sessionOrder) >= s.maxSessions {
			evict := s.sessionOrder[0]
			s.sessionOrder = s.sessionOrder[1:]
			delete(s.trajectories, evict)
		}
		traj = &SessionTrajectory{
			SessionID: sessionID,
			StartTime: rec.Timestamp,
		}
		s.trajectories[sessionID] = traj
		s.sessionOrder = append(s.sessionOrder, sessionID)
	}

	if rec.Seq <= 0 {
		rec.Seq = len(traj.Calls) + 1
	}

	traj.EndTime = rec.Timestamp
	traj.Calls = append(traj.Calls, rec)
	if len(traj.Calls) > s.maxCallsPerSession {
		traj.Calls = traj.Calls[len(traj.Calls)-s.maxCallsPerSession:]
	}
	if rec.Status == StatusVerified {
		traj.Success = true
	}

	s.history = append(s.history, rec)
	if len(s.history) > s.maxHistory {
		s.history = s.history[len(s.history)-s.maxHistory:]
	}
	return rec
}

// Trajectories returns a deterministic copy of all recorded session trajectories
// in insertion order.
func (s *Store) Trajectories() []SessionTrajectory {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]SessionTrajectory, 0, len(s.sessionOrder))
	for _, sid := range s.sessionOrder {
		t, ok := s.trajectories[sid]
		if !ok {
			continue
		}
		copied := *t
		copied.Calls = make([]ToolCallRecord, len(t.Calls))
		for i, c := range t.Calls {
			copied.Calls[i] = cloneRecord(c)
		}
		out = append(out, copied)
	}
	return out
}

// History returns the most recent tool call records.
func (s *Store) History(limit int) []ToolCallRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 || limit > len(s.history) {
		limit = len(s.history)
	}
	start := len(s.history) - limit
	out := make([]ToolCallRecord, limit)
	for i, c := range s.history[start:] {
		out[i] = cloneRecord(c)
	}
	return out
}

func cloneRecord(rec ToolCallRecord) ToolCallRecord {
	if len(rec.TouchedURNs) > 0 {
		rec.TouchedURNs = append([]string(nil), rec.TouchedURNs...)
	}
	return rec
}

package graph

import (
	"fmt"
	"sort"
	"strings"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
)

// ApplyProvenanceSchema creates unique constraints for Session and ToolCall
// provenance nodes in a writable Relate database.
func ApplyProvenanceSchema(conn *relate.Connection) error {
	if conn == nil {
		return fmt.Errorf("%w: nil connection", ErrInvalidInput)
	}
	stmts := []string{
		"CREATE CONSTRAINT uq_session_id IF NOT EXISTS FOR (n:Session) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT uq_toolcall_id IF NOT EXISTS FOR (n:ToolCall) REQUIRE n.id IS UNIQUE",
	}
	for _, stmt := range stmts {
		if _, err := conn.Query(stmt); err != nil {
			return fmt.Errorf("graph: apply provenance schema: %w", err)
		}
	}
	return nil
}

// PersistTrajectory writes a SessionTrajectory into a writable Relate database
// using the (Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Entity) pattern.
func PersistTrajectory(db *relate.Database, traj provenance.SessionTrajectory) error {
	if db == nil {
		return fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	sid := strings.TrimSpace(traj.SessionID)
	if sid == "" {
		return fmt.Errorf("%w: session_id MUST be non-empty", ErrInvalidInput)
	}

	conn, err := db.Connect()
	if err != nil {
		return fmt.Errorf("graph: connect for provenance write: %w", err)
	}
	defer conn.Close()

	if err := ApplyProvenanceSchema(conn); err != nil {
		return err
	}

	createdAt := traj.StartTime
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	_, err = conn.QueryParams(
		"MERGE (s:Session {id: $session_id}) SET s.app = 'markov-oracle', s.created_at = $ts RETURN s.id",
		map[string]any{
			"session_id": sid,
			"ts":         createdAt.UTC().Format(time.RFC3339Nano),
		},
	)
	if err != nil {
		return fmt.Errorf("graph: persist session %q: %w", sid, err)
	}

	for i, call := range traj.Calls {
		seq := call.Seq
		if seq <= 0 {
			seq = i + 1
		}
		callID := fmt.Sprintf("%s:%d", sid, seq)
		ts := call.Timestamp
		if ts.IsZero() {
			ts = time.Now().UTC()
		}
		_, err = conn.QueryParams(
			"MATCH (s:Session {id: $session_id}) "+
				"MERGE (c:ToolCall {id: $call_id}) "+
				"SET c.seq = $seq, c.tool = $tool, c.intent = $intent, c.status = $status, c.duration_ms = $dur, c.ts = $ts "+
				"MERGE (s)-[:HAS_CALL]->(c) RETURN c.id",
			map[string]any{
				"session_id": sid,
				"call_id":    callID,
				"seq":        seq,
				"tool":       call.ToolName,
				"intent":     call.Intent,
				"status":     string(call.Status),
				"dur":        call.Duration.Milliseconds(),
				"ts":         ts.UTC().Format(time.RFC3339Nano),
			},
		)
		if err != nil {
			return fmt.Errorf("graph: persist tool call %q: %w", callID, err)
		}

		for _, urn := range call.TouchedURNs {
			trimmed := strings.TrimSpace(urn)
			if trimmed == "" {
				continue
			}
			_, _ = conn.QueryParams(
				"MATCH (c:ToolCall {id: $call_id}), (target {id: $urn}) MERGE (c)-[:TOUCHED]->(target) RETURN count(target)",
				map[string]any{
					"call_id": callID,
					"urn":     trimmed,
				},
			)
		}
	}
	return nil
}

// LoadTrajectories aggregates historical cross-session trajectories from a
// Relate database ordered deterministically by session_id and call seq.
func LoadTrajectories(db *relate.Database) ([]provenance.SessionTrajectory, error) {
	if db == nil {
		return nil, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	conn, err := db.Connect()
	if err != nil {
		return nil, fmt.Errorf("graph: connect for provenance read: %w", err)
	}
	defer conn.Close()

	res, err := conn.Query(
		"MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall) " +
			"RETURN s.id AS session_id, c.id AS call_id, c.seq AS seq, c.tool AS tool, c.intent AS intent, c.status AS status, c.duration_ms AS duration_ms, c.ts AS ts " +
			"ORDER BY s.id, c.seq",
	)
	if err != nil {
		return nil, fmt.Errorf("graph: query session trajectories: %w", err)
	}

	// Collect TOUCHED URNs per ToolCall id.
	touchedByCall := make(map[string][]string)
	tRes, tErr := conn.Query(
		"MATCH (c:ToolCall)-[:TOUCHED]->(n) RETURN c.id AS call_id, n.id AS urn",
	)
	if tErr == nil && tRes != nil {
		for _, row := range tRes.Rows {
			if len(row) < 2 {
				continue
			}
			cid := asString(row[0])
			urn := asString(row[1])
			if cid != "" && urn != "" {
				touchedByCall[cid] = append(touchedByCall[cid], urn)
			}
		}
		for cid := range touchedByCall {
			sort.Strings(touchedByCall[cid])
		}
	}

	bySession := make(map[string]*provenance.SessionTrajectory)
	var sessionIDs []string

	for _, row := range res.Rows {
		if len(row) < 8 {
			continue
		}
		sid := asString(row[0])
		if sid == "" {
			continue
		}
		traj, ok := bySession[sid]
		if !ok {
			traj = &provenance.SessionTrajectory{SessionID: sid}
			bySession[sid] = traj
			sessionIDs = append(sessionIDs, sid)
		}
		cid := asString(row[1])
		seq := int(asInt64(row[2]))
		toolName := asString(row[3])
		intent := asString(row[4])
		statusStr := asString(row[5])
		durMs := asInt64(row[6])
		tsStr := asString(row[7])
		ts, _ := time.Parse(time.RFC3339Nano, tsStr)

		rec := provenance.ToolCallRecord{
			SessionID:   sid,
			Seq:         seq,
			ToolName:    toolName,
			Intent:      intent,
			Status:      provenance.CallStatus(statusStr),
			TouchedURNs: touchedByCall[cid],
			Duration:    time.Duration(durMs) * time.Millisecond,
			Timestamp:   ts,
		}
		if traj.StartTime.IsZero() && !ts.IsZero() {
			traj.StartTime = ts
		}
		if !ts.IsZero() {
			traj.EndTime = ts
		}
		if rec.Status == provenance.StatusVerified {
			traj.Success = true
		}
		traj.Calls = append(traj.Calls, rec)
	}

	sort.Strings(sessionIDs)
	out := make([]provenance.SessionTrajectory, 0, len(sessionIDs))
	for _, sid := range sessionIDs {
		out = append(out, *bySession[sid])
	}
	return out, nil
}

// PersistTrajectoriesToFile opens (or creates) a writable Relate database at dbPath
// and persists all provided SessionTrajectories as (Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Entity).
func PersistTrajectoriesToFile(dbPath string, trajs []provenance.SessionTrajectory) error {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == "" || len(trajs) == 0 {
		return nil
	}
	db, err := relate.Open(trimmed)
	if err != nil {
		return fmt.Errorf("graph: open provenance db %q: %w", trimmed, err)
	}
	defer db.Close()

	for _, traj := range trajs {
		if len(traj.Calls) == 0 {
			continue
		}
		if err := PersistTrajectory(db, traj); err != nil {
			return err
		}
	}
	return nil
}

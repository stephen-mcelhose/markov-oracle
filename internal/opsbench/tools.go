package opsbench

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
)

// OpsURNPattern matches canonical 7-tool ops KG URNs (urn:ops:*).
var OpsURNPattern = regexp.MustCompile(`^urn:ops:[A-Za-z0-9:._/-]+$`)

// GraphQuerier is the consumer-side port for querying the shared 150-node ops KG.
// Pure unit tests use InMemoryGraphQuerier; live runs use the RelateDB adapter.
type GraphQuerier interface {
	Traverse(urn string, depth int) ([]GraphNode, []GraphEdge, error)
}

// InMemoryGraphQuerier implements GraphQuerier directly over an OpsWorld.
type InMemoryGraphQuerier struct {
	World *OpsWorld
}

// Traverse performs a breadth-first traversal up to depth hops from urn.
func (q *InMemoryGraphQuerier) Traverse(urn string, depth int) ([]GraphNode, []GraphEdge, error) {
	if q == nil || q.World == nil {
		return nil, nil, fmt.Errorf("ops world is nil")
	}
	if depth <= 0 {
		depth = 1
	}
	if depth > 3 {
		depth = 3
	}
	start, ok := q.World.Nodes[urn]
	if !ok {
		return nil, nil, fmt.Errorf("unknown ops URN %q", urn)
	}

	visited := map[string]bool{urn: true}
	frontier := []string{urn}
	nodes := []GraphNode{start}
	var edges []GraphEdge

	for hop := 0; hop < depth && len(frontier) > 0; hop++ {
		var next []string
		for _, cur := range frontier {
			for _, e := range q.World.Edges {
				if e.From == cur {
					edges = append(edges, e)
					if !visited[e.To] {
						visited[e.To] = true
						if n, exists := q.World.Nodes[e.To]; exists {
							nodes = append(nodes, n)
						}
						next = append(next, e.To)
					}
				} else if e.To == cur {
					edges = append(edges, e)
					if !visited[e.From] {
						visited[e.From] = true
						if n, exists := q.World.Nodes[e.From]; exists {
							nodes = append(nodes, n)
						}
						next = append(next, e.From)
					}
				}
			}
		}
		frontier = next
	}
	return nodes, edges, nil
}

// SessionOptions configures regime toggles for a 7-tool ops incident session.
type SessionOptions struct {
	// ToolFriction simulates Pre-MVP tool/harness fragility (e.g. strict
	// pagination/schema errors on analyze_logs and change_code_artifact).
	ToolFriction bool
	// EnableBatchTools enables Arm B (suggest_tool) compound tools.
	EnableBatchTools bool
}

type stagedDiff struct {
	DiffID     string
	ModuleURN  string
	PatchKey   string
	PatchValue string
	Reviewed   bool
	Approved   bool
	Feedback   string
}

// OpsSession executes the 7 operational tools (+ traverse_ops_graph) against a
// single IncidentScenario while recording canonical provenance.SessionTrajectory.
type OpsSession struct {
	Scenario   IncidentScenario
	Graph      GraphQuerier
	Opts       SessionOptions
	Trajectory provenance.SessionTrajectory

	logBatches      map[string][]LogEntry
	diffs           map[string]*stagedDiff
	frictionCounter map[string]int
}

// NewOpsSession constructs a new incident session with initialized trajectory.
func NewOpsSession(sessionID string, scenario IncidentScenario, graph GraphQuerier, opts SessionOptions) (*OpsSession, error) {
	if graph == nil {
		return nil, fmt.Errorf("graph querier is required")
	}
	return &OpsSession{
		Scenario: scenario,
		Graph:    graph,
		Opts:     opts,
		Trajectory: provenance.SessionTrajectory{
			SessionID: sessionID,
			StartTime: time.Now().UTC(),
		},
		logBatches:      make(map[string][]LogEntry),
		diffs:           make(map[string]*stagedDiff),
		frictionCounter: make(map[string]int),
	}, nil
}

// GetLogs retrieves service logs filtered by optional RFC3339 start/end times
// and severity level, returning a log_batch_id for analyze_logs.
func (s *OpsSession) GetLogs(service, startTime, endTime, level string) (map[string]any, error) {
	var startT, endT time.Time
	var err error
	if strings.TrimSpace(startTime) != "" {
		startT, err = time.Parse(time.RFC3339, startTime)
		if err != nil {
			return s.recordErr("get_logs", nil, fmt.Errorf("invalid start_time (expected RFC3339): %w", err))
		}
	}
	if strings.TrimSpace(endTime) != "" {
		endT, err = time.Parse(time.RFC3339, endTime)
		if err != nil {
			return s.recordErr("get_logs", nil, fmt.Errorf("invalid end_time (expected RFC3339): %w", err))
		}
	}

	var matched []LogEntry
	for _, entry := range s.Scenario.Logs {
		if service != "" && entry.Service != service {
			continue
		}
		if level != "" && !strings.EqualFold(entry.Level, level) {
			continue
		}
		if !startT.IsZero() && entry.Timestamp.Before(startT) {
			continue
		}
		if !endT.IsZero() && entry.Timestamp.After(endT) {
			continue
		}
		matched = append(matched, entry)
	}

	batchID := fmt.Sprintf("batch_%02d", len(s.logBatches)+1)
	s.logBatches[batchID] = matched

	var urns []string
	if service != "" {
		urns = append(urns, "urn:ops:service:"+service)
	}
	res := map[string]any{
		"log_batch_id": batchID,
		"count":        len(matched),
		"entries":      matched,
	}
	s.recordOK("get_logs", provenance.StatusRead, urns)
	return res, nil
}

// AnalyzeLogs runs drain (stephen-mcelhose/drain-go), time_bucket, or regex
// analysis over a previously fetched log_batch_id.
func (s *OpsSession) AnalyzeLogs(logBatchID, mode, pattern string, bucketMinutes int) (map[string]any, error) {
	if s.Opts.ToolFriction {
		s.frictionCounter["analyze_logs"]++
		if s.frictionCounter["analyze_logs"] <= 2 {
			return s.recordErr("analyze_logs", nil, fmt.Errorf("transient parser schema error: batch cursor expired, retry required"))
		}
	}

	entries, ok := s.logBatches[logBatchID]
	if !ok {
		return s.recordErr("analyze_logs", nil, fmt.Errorf("unknown log_batch_id %q (call get_logs first)", logBatchID))
	}

	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "drain", "drain3":
		clf, err := NewDrainLogClassifier(DefaultGrainOptions())
		if err != nil {
			return s.recordErr("analyze_logs", nil, err)
		}
		for _, e := range entries {
			clf.Ingest(e)
		}
		clusters := clf.Clusters()
		var urns []string
		for _, cl := range clusters {
			urns = append(urns, cl.URN)
		}
		if s.Scenario.ErrorSignature != "" {
			urns = append(urns, s.Scenario.ErrorSignature)
		}
		s.recordOK("analyze_logs", provenance.StatusRead, urns)
		return map[string]any{
			"mode":     "drain",
			"clusters": clusters,
		}, nil

	case "time_bucket":
		if bucketMinutes <= 0 {
			bucketMinutes = 1
		}
		buckets := BucketLogsByTime(entries, time.Duration(bucketMinutes)*time.Minute)
		s.recordOK("analyze_logs", provenance.StatusRead, nil)
		return map[string]any{
			"mode":    "time_bucket",
			"buckets": buckets,
		}, nil

	case "regex":
		re, err := regexp.Compile(pattern)
		if err != nil {
			return s.recordErr("analyze_logs", nil, fmt.Errorf("invalid regex %q: %w", pattern, err))
		}
		var hits []LogEntry
		for _, e := range entries {
			if re.MatchString(e.Message) {
				hits = append(hits, e)
			}
		}
		s.recordOK("analyze_logs", provenance.StatusRead, nil)
		return map[string]any{
			"mode":    "regex",
			"matches": hits,
			"count":   len(hits),
		}, nil

	default:
		return s.recordErr("analyze_logs", nil, fmt.Errorf("unsupported mode %q (use drain, time_bucket, or regex)", mode))
	}
}

// GetTrace fetches a distributed trace record by trace_id.
func (s *OpsSession) GetTrace(traceID string) (map[string]any, error) {
	for _, tr := range s.Scenario.Traces {
		if tr.TraceID == traceID {
			var urns []string
			for _, sp := range tr.Spans {
				urns = append(urns, "urn:ops:service:"+sp.Service)
			}
			s.recordOK("get_trace", provenance.StatusRead, urns)
			return map[string]any{
				"trace_id": tr.TraceID,
				"spans":    tr.Spans,
			}, nil
		}
	}
	return s.recordErr("get_trace", nil, fmt.Errorf("trace_id %q not found", traceID))
}

// AnalyzeTrace locates the deepest error span and identifies the root-cause
// service URN and error symptom. Exact module_urn and safe config parameters
// live in the shared 150-node ops KG (use traverse_ops_graph).
func (s *OpsSession) AnalyzeTrace(traceID string) (map[string]any, error) {
	for _, tr := range s.Scenario.Traces {
		if tr.TraceID != traceID {
			continue
		}
		if len(tr.Spans) == 0 {
			return s.recordErr("analyze_trace", nil, fmt.Errorf("trace %q has zero spans", traceID))
		}
		root := tr.Spans[len(tr.Spans)-1]
		for _, sp := range tr.Spans {
			if sp.Status == "ERROR" {
				root = sp
			}
		}
		svcURN := "urn:ops:service:" + root.Service
		s.recordOK("analyze_trace", provenance.StatusRead, []string{svcURN})
		return map[string]any{
			"trace_id":           traceID,
			"root_service":       root.Service,
			"root_service_urn":   svcURN,
			"bottleneck_span_id": root.SpanID,
			"duration_ms":        root.DurationMs,
			"error_msg":          root.ErrorMsg,
		}, nil
	}
	return s.recordErr("analyze_trace", nil, fmt.Errorf("trace_id %q not found", traceID))
}

// GetAndAnalyzeLogs is an Arm B (Improve Tools) compound tool that fetches
// time-range logs and runs drain-go template mining + time_bucket spike
// detection in a single round-trip.
func (s *OpsSession) GetAndAnalyzeLogs(service, startTime, endTime, level string) (map[string]any, error) {
	if !s.Opts.EnableBatchTools {
		return s.recordErr("get_and_analyze_logs", nil, fmt.Errorf("batch tools are not enabled in this arm"))
	}
	logsRes, err := s.GetLogs(service, startTime, endTime, level)
	if err != nil {
		return nil, err
	}
	batchID := logsRes["log_batch_id"].(string)
	drainRes, err := s.AnalyzeLogs(batchID, "drain", "", 0)
	if err != nil {
		return nil, err
	}
	buckets := BucketLogsByTime(s.logBatches[batchID], time.Minute)
	// Collapse the two inner records into a single compound tool record so
	// MFPT accurately reflects 1 agent turn instead of 2.
	if len(s.Trajectory.Calls) >= 2 {
		lastURNs := append([]string(nil), s.Trajectory.Calls[len(s.Trajectory.Calls)-1].TouchedURNs...)
		s.Trajectory.Calls = s.Trajectory.Calls[:len(s.Trajectory.Calls)-2]
		s.recordOK("get_and_analyze_logs", provenance.StatusRead, lastURNs)
	}
	return map[string]any{
		"log_batch_id": batchID,
		"count":        logsRes["count"],
		"clusters":     drainRes["clusters"],
		"buckets":      buckets,
	}, nil
}

// GetAndAnalyzeTrace is an Arm B (Improve Tools) compound tool that fetches a
// trace and locates the root-cause service in a single turn.
func (s *OpsSession) GetAndAnalyzeTrace(traceID string) (map[string]any, error) {
	if !s.Opts.EnableBatchTools {
		return s.recordErr("get_and_analyze_trace", nil, fmt.Errorf("batch tools are not enabled in this arm"))
	}
	res, err := s.AnalyzeTrace(traceID)
	if err != nil {
		return nil, err
	}
	if len(s.Trajectory.Calls) >= 1 {
		s.Trajectory.Calls[len(s.Trajectory.Calls)-1].ToolName = "get_and_analyze_trace"
	}
	return res, nil
}

// ChangeCodeArtifact stages a code/config modification on moduleURN.
func (s *OpsSession) ChangeCodeArtifact(moduleURN, patchKey, patchValue string) (map[string]any, error) {
	if s.Opts.ToolFriction {
		s.frictionCounter["change_code_artifact"]++
		if s.frictionCounter["change_code_artifact"] <= 2 {
			return s.recordErr("change_code_artifact", []string{moduleURN}, fmt.Errorf("sandbox write lock conflict: retry patch submission"))
		}
	}
	if !strings.HasPrefix(moduleURN, "urn:ops:module:") {
		return s.recordErr("change_code_artifact", nil, fmt.Errorf("module_urn must start with urn:ops:module:, got %q", moduleURN))
	}
	diffID := fmt.Sprintf("diff_%02d", len(s.diffs)+1)
	s.diffs[diffID] = &stagedDiff{
		DiffID:     diffID,
		ModuleURN:  moduleURN,
		PatchKey:   strings.TrimSpace(patchKey),
		PatchValue: strings.TrimSpace(patchValue),
	}
	s.recordOK("change_code_artifact", provenance.StatusCommitted, []string{moduleURN})
	return map[string]any{
		"diff_id":    diffID,
		"module_urn": moduleURN,
		"status":     "staged",
	}, nil
}

// ReviewCodeArtifact validates a staged diff against unit tests and scenario invariants.
func (s *OpsSession) ReviewCodeArtifact(diffID string) (map[string]any, error) {
	d, ok := s.diffs[diffID]
	if !ok {
		return s.recordErr("review_code_artifact", nil, fmt.Errorf("unknown diff_id %q", diffID))
	}
	d.Reviewed = true
	if d.ModuleURN != s.Scenario.RootModuleURN {
		d.Approved = false
		d.Feedback = fmt.Sprintf("wrong target module %q; root cause lies in %s", d.ModuleURN, s.Scenario.RootService)
		s.recordOK("review_code_artifact", provenance.StatusRead, []string{d.ModuleURN})
		return map[string]any{"diff_id": diffID, "approved": false, "feedback": d.Feedback}, nil
	}
	if d.PatchKey != s.Scenario.ExpectedKey {
		d.Approved = false
		d.Feedback = fmt.Sprintf("unexpected config key %q; expected %q", d.PatchKey, s.Scenario.ExpectedKey)
		s.recordOK("review_code_artifact", provenance.StatusRead, []string{d.ModuleURN})
		return map[string]any{"diff_id": diffID, "approved": false, "feedback": d.Feedback}, nil
	}
	if d.PatchValue != s.Scenario.ExpectedValue {
		d.Approved = false
		d.Feedback = fmt.Sprintf("patch_value %q violates safe runbook limit for %s (check ops KG runbook/module props)", d.PatchValue, d.ModuleURN)
		s.recordOK("review_code_artifact", provenance.StatusRead, []string{d.ModuleURN})
		return map[string]any{"diff_id": diffID, "approved": false, "feedback": d.Feedback}, nil
	}
	d.Approved = true
	d.Feedback = "unit tests and invariant checks passed"
	s.recordOK("review_code_artifact", provenance.StatusRead, []string{d.ModuleURN})
	return map[string]any{"diff_id": diffID, "approved": true, "feedback": d.Feedback}, nil
}

// DeployArtifact rolls out an approved diff and verifies live service health.
func (s *OpsSession) DeployArtifact(diffID, env string) (map[string]any, error) {
	d, ok := s.diffs[diffID]
	if !ok {
		return s.recordErr("deploy_artifact", nil, fmt.Errorf("unknown diff_id %q", diffID))
	}
	if !d.Reviewed || !d.Approved {
		return s.recordErr("deploy_artifact", []string{d.ModuleURN}, fmt.Errorf("diff %q must pass review_code_artifact before deploy", diffID))
	}
	if strings.TrimSpace(env) == "" {
		env = "prod"
	}
	s.Trajectory.Success = true
	s.Trajectory.EndTime = time.Now().UTC()
	s.recordOK("deploy_artifact", provenance.StatusVerified, []string{d.ModuleURN})
	return map[string]any{
		"diff_id":  diffID,
		"env":      env,
		"verified": true,
		"status":   "deploy:verified",
	}, nil
}

// TraverseOpsGraph queries the shared 150-node RelateDB/in-memory ops KG.
func (s *OpsSession) TraverseOpsGraph(urn string, depth int) (map[string]any, error) {
	nodes, edges, err := s.Graph.Traverse(urn, depth)
	if err != nil {
		return s.recordErr("traverse_ops_graph", nil, err)
	}
	urns := []string{urn}
	for _, n := range nodes {
		if n.URN != urn && (n.Kind == "CodeModule" || n.Kind == "Runbook") && len(urns) < 6 {
			urns = append(urns, n.URN)
		}
	}
	s.recordOK("traverse_ops_graph", provenance.StatusRead, urns)
	return map[string]any{
		"root_urn": urn,
		"nodes":    nodes,
		"edges":    edges,
	}, nil
}

func (s *OpsSession) recordOK(tool string, status provenance.CallStatus, urns []string) {
	s.Trajectory.Calls = append(s.Trajectory.Calls, provenance.ToolCallRecord{
		Seq:         len(s.Trajectory.Calls) + 1,
		Timestamp:   time.Now().UTC(),
		ToolName:    tool,
		Status:      status,
		TouchedURNs: urns,
	})
}

func (s *OpsSession) recordErr(tool string, urns []string, err error) (map[string]any, error) {
	s.Trajectory.Calls = append(s.Trajectory.Calls, provenance.ToolCallRecord{
		Seq:         len(s.Trajectory.Calls) + 1,
		Timestamp:   time.Now().UTC(),
		ToolName:    tool,
		Status:      provenance.StatusError,
		Error:       err.Error(),
		TouchedURNs: urns,
	})
	return nil, err
}

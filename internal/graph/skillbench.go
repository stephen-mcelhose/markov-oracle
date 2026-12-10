package graph

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"gopkg.in/yaml.v3"
)

const (
	skillBenchAppName        = "skillbench"
	skillBenchTaskURNPrefix  = "urn:skillbench:task:"
	skillBenchSkillURNPrefix = "urn:skillbench:skill:"
	skillBenchStepURNPrefix  = "urn:skillbench:step:"
)

var (
	reYAMLFrontmatter = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---`)
	reFencedYAMLBlock = regexp.MustCompile("(?s)```yaml\\r?\\n(.*?)\\r?\\n```")
)

// SkillBenchIngestStats summarizes nodes and edges written during trial ingestion.
type SkillBenchIngestStats struct {
	Sessions     int `json:"sessions"`
	ToolCalls    int `json:"tool_calls"`
	TouchedEdges int `json:"touched_edges"`
}

// SkillBenchSkillStats summarizes AIP skill catalog nodes and edges written to RelateDB.
type SkillBenchSkillStats struct {
	Skills          int `json:"skills"`
	Steps           int `json:"steps"`
	DependencyEdges int `json:"dependency_edges"`
}

// ApplySkillBenchSchema creates idempotent unique constraints and lookup indexes
// for SkillBench tasks, AIP skill graphs, artifacts, and provenance sessions.
func ApplySkillBenchSchema(conn *relate.Connection) error {
	if conn == nil {
		return fmt.Errorf("%w: nil connection", ErrInvalidInput)
	}
	if err := ApplyProvenanceSchema(conn); err != nil {
		return err
	}

	stmts := []string{
		"CREATE CONSTRAINT uq_sb_task_id IF NOT EXISTS FOR (n:Task) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT uq_sb_skill_id IF NOT EXISTS FOR (n:Skill) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT uq_sb_skillstep_id IF NOT EXISTS FOR (n:SkillStep) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT uq_sb_artifact_id IF NOT EXISTS FOR (n:Artifact) REQUIRE n.id IS UNIQUE",
		"CREATE INDEX idx_sb_task_category IF NOT EXISTS FOR (n:Task) ON (n.category)",
		"CREATE INDEX idx_sb_task_difficulty IF NOT EXISTS FOR (n:Task) ON (n.difficulty)",
		"CREATE INDEX idx_sb_session_mode IF NOT EXISTS FOR (n:Session) ON (n.mode)",
		"CREATE INDEX idx_sb_session_task IF NOT EXISTS FOR (n:Session) ON (n.task)",
	}
	for _, stmt := range stmts {
		if _, err := conn.Query(stmt); err != nil {
			return fmt.Errorf("graph: apply skillbench schema: %w", err)
		}
	}
	return nil
}

// IngestSkillBenchTaxonomy loads a SkillsBench task-taxonomy.csv into (:Task) nodes.
func IngestSkillBenchTaxonomy(db *relate.Database, csvPath string) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	trimmed := strings.TrimSpace(csvPath)
	if trimmed == "" {
		return 0, fmt.Errorf("%w: taxonomy csv path MUST be non-empty", ErrInvalidInput)
	}

	rows, err := readTaxonomyCSV(trimmed)
	if err != nil {
		return 0, err
	}

	conn, err := db.Connect()
	if err != nil {
		return 0, fmt.Errorf("graph: connect for taxonomy ingest: %w", err)
	}
	defer conn.Close()

	if err := ApplySkillBenchSchema(conn); err != nil {
		return 0, err
	}

	for _, row := range rows {
		_, err := conn.QueryParams(
			"MERGE (t:Task {id: $id}) "+
				"SET t.name = $name, t.difficulty = $difficulty, t.category = $category, "+
				"t.subcategory = $subcategory, t.task_type = $task_type, t.skill_type = $skill_type "+
				"RETURN t.id",
			map[string]any{
				"id":          skillBenchTaskURNPrefix + row.task,
				"name":        row.task,
				"difficulty":  row.difficulty,
				"category":    row.category,
				"subcategory": row.subcategory,
				"task_type":   row.taskType,
				"skill_type":  row.skillType,
			},
		)
		if err != nil {
			return 0, fmt.Errorf("graph: persist task %q: %w", row.task, err)
		}
	}
	return len(rows), nil
}

// IngestSkillBenchSkills walks generated-skills/<task>/<mode>/<skill>/SKILL.md
// and persists AIP procedure graphs as (:Task)-[:USES_SKILL]->(:Skill)-[:HAS_STEP]->(:SkillStep)
// with (:SkillStep)-[:DEPENDS_ON]->(:SkillStep) edges derived from explicit depends_on
// and output->input dataflow bindings.
func IngestSkillBenchSkills(db *relate.Database, skillsRoot string) (SkillBenchSkillStats, error) {
	if db == nil {
		return SkillBenchSkillStats{}, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	trimmed := strings.TrimSpace(skillsRoot)
	if trimmed == "" {
		return SkillBenchSkillStats{}, fmt.Errorf("%w: skills root MUST be non-empty", ErrInvalidInput)
	}

	specs, err := discoverAIPSkillDocs(trimmed)
	if err != nil {
		return SkillBenchSkillStats{}, err
	}

	conn, err := db.Connect()
	if err != nil {
		return SkillBenchSkillStats{}, fmt.Errorf("graph: connect for skill ingest: %w", err)
	}
	defer conn.Close()

	if err := ApplySkillBenchSchema(conn); err != nil {
		return SkillBenchSkillStats{}, err
	}

	var stats SkillBenchSkillStats
	for _, spec := range specs {
		deps, err := persistAIPSkillSpec(conn, spec)
		if err != nil {
			return SkillBenchSkillStats{}, err
		}
		stats.Skills++
		stats.Steps += len(spec.steps)
		stats.DependencyEdges += deps
	}
	return stats, nil
}

// IngestSkillBenchRun persists a batch of parsed SkillBench trials into a
// writable RelateDB using the SkillBench provenance schema.
func IngestSkillBenchRun(db *relate.Database, trials []provenance.SkillBenchTrial) (SkillBenchIngestStats, error) {
	if db == nil {
		return SkillBenchIngestStats{}, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	var total SkillBenchIngestStats
	for _, tr := range trials {
		st, err := PersistSkillBenchTrial(db, tr)
		if err != nil {
			return SkillBenchIngestStats{}, err
		}
		total.Sessions += st.Sessions
		total.ToolCalls += st.ToolCalls
		total.TouchedEdges += st.TouchedEdges
	}
	return total, nil
}

// PersistSkillBenchTrial writes one SkillBenchTrial into RelateDB, ensuring
// (:Task), (:Skill), and (:Artifact) targets are MERGEd so zero [:TOUCHED] edges drop.
func PersistSkillBenchTrial(db *relate.Database, trial provenance.SkillBenchTrial) (SkillBenchIngestStats, error) {
	if db == nil {
		return SkillBenchIngestStats{}, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	sid := strings.TrimSpace(trial.Trajectory.SessionID)
	if sid == "" {
		return SkillBenchIngestStats{}, fmt.Errorf("%w: session_id MUST be non-empty", ErrInvalidInput)
	}

	conn, err := db.Connect()
	if err != nil {
		return SkillBenchIngestStats{}, fmt.Errorf("graph: connect for skillbench trial write: %w", err)
	}
	defer conn.Close()

	if err := ApplySkillBenchSchema(conn); err != nil {
		return SkillBenchIngestStats{}, err
	}

	if err := upsertSkillBenchSession(conn, trial, sid); err != nil {
		return SkillBenchIngestStats{}, err
	}

	stats := SkillBenchIngestStats{Sessions: 1}
	for i, call := range trial.Trajectory.Calls {
		touched, err := upsertSkillBenchToolCall(conn, sid, i, call)
		if err != nil {
			return SkillBenchIngestStats{}, err
		}
		stats.ToolCalls++
		stats.TouchedEdges += touched
	}
	return stats, nil
}

// LoadSkillBenchTrials reads SkillBench trials back from a dedicated RelateDB
// with full session metadata, ordered calls, and touched URNs.
func LoadSkillBenchTrials(db *relate.Database) ([]provenance.SkillBenchTrial, error) {
	if db == nil {
		return nil, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	conn, err := db.Connect()
	if err != nil {
		return nil, fmt.Errorf("graph: connect for skillbench read: %w", err)
	}
	defer conn.Close()

	sessRes, err := conn.Query(
		"MATCH (s:Session) WHERE s.app = 'skillbench' " +
			"RETURN s.id, s.task, s.mode, s.model, s.agent, s.trial_index, s.reward, s.has_reward, s.success, s.partial, s.error, s.created_at " +
			"ORDER BY s.id",
	)
	if err != nil {
		return nil, fmt.Errorf("graph: query skillbench sessions: %w", err)
	}

	touchedByCall := loadTouchedURNsByCall(conn)
	callsBySession, err := loadCallsBySession(conn, touchedByCall)
	if err != nil {
		return nil, err
	}

	out := make([]provenance.SkillBenchTrial, 0, len(sessRes.Rows))
	for _, row := range sessRes.Rows {
		if len(row) < 12 {
			continue
		}
		sid := asString(row[0])
		if sid == "" {
			continue
		}
		calls := callsBySession[sid]
		startTS, _ := time.Parse(time.RFC3339Nano, asString(row[11]))
		endTS := startTS
		if len(calls) > 0 && !calls[len(calls)-1].Timestamp.IsZero() {
			endTS = calls[len(calls)-1].Timestamp
		}

		var rewardPtr *float64
		if asBool(row[7]) {
			r := asFloat64Value(row[6])
			rewardPtr = &r
		}

		out = append(out, provenance.SkillBenchTrial{
			Task:       asString(row[1]),
			Mode:       asString(row[2]),
			Model:      asString(row[3]),
			Agent:      asString(row[4]),
			TrialIndex: int(asInt64(row[5])),
			Reward:     rewardPtr,
			Partial:    asBool(row[9]),
			Error:      asString(row[10]),
			Trajectory: provenance.SessionTrajectory{
				SessionID: sid,
				StartTime: startTS,
				EndTime:   endTS,
				Calls:     calls,
				Success:   asBool(row[8]),
			},
		})
	}
	return out, nil
}

func upsertSkillBenchSession(conn *relate.Connection, trial provenance.SkillBenchTrial, sid string) error {
	createdAt := trial.Trajectory.StartTime
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	rewardVal := 0.0
	hasReward := false
	if trial.Reward != nil {
		rewardVal = *trial.Reward
		hasReward = true
	}

	taskName := strings.TrimSpace(trial.Task)
	if taskName == "" {
		taskName = "unknown"
	}
	taskURN := skillBenchTaskURNPrefix + taskName

	_, err := conn.QueryParams(
		"MERGE (t:Task {id: $task_id}) ON CREATE SET t.name = $task_name "+
			"MERGE (s:Session {id: $session_id}) "+
			"SET s.app = $app, s.task = $task_name, s.mode = $mode, s.model = $model, "+
			"s.agent = $agent, s.trial_index = $trial_index, s.reward = $reward, "+
			"s.has_reward = $has_reward, s.success = $success, s.partial = $partial, "+
			"s.error = $err, s.created_at = $ts "+
			"MERGE (s)-[:EVALUATES]->(t) RETURN s.id",
		map[string]any{
			"task_id":     taskURN,
			"task_name":   taskName,
			"session_id":  sid,
			"app":         skillBenchAppName,
			"mode":        trial.Mode,
			"model":       trial.Model,
			"agent":       trial.Agent,
			"trial_index": trial.TrialIndex,
			"reward":      rewardVal,
			"has_reward":  hasReward,
			"success":     trial.Trajectory.Success,
			"partial":     trial.Partial,
			"err":         trial.Error,
			"ts":          createdAt.UTC().Format(time.RFC3339Nano),
		},
	)
	if err != nil {
		return fmt.Errorf("graph: persist skillbench session %q: %w", sid, err)
	}
	return nil
}

func upsertSkillBenchToolCall(conn *relate.Connection, sid string, idx int, call provenance.ToolCallRecord) (int, error) {
	seq := call.Seq
	if seq <= 0 {
		seq = idx + 1
	}
	callID := fmt.Sprintf("%s:%d", sid, seq)
	ts := call.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	_, err := conn.QueryParams(
		"MATCH (s:Session {id: $session_id}) "+
			"MERGE (c:ToolCall {id: $call_id}) "+
			"SET c.seq = $seq, c.tool = $tool, c.intent = $intent, c.status = $status, "+
			"c.duration_ms = $dur, c.ts = $ts, c.error = $err "+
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
			"err":        call.Error,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("graph: persist skillbench tool call %q: %w", callID, err)
	}

	touchedCount := 0
	for _, urn := range call.TouchedURNs {
		trimmed := strings.TrimSpace(urn)
		if trimmed == "" {
			continue
		}
		if err := linkTouchedSkillBenchTarget(conn, callID, trimmed); err != nil {
			return touchedCount, err
		}
		touchedCount++
	}
	return touchedCount, nil
}

func linkTouchedSkillBenchTarget(conn *relate.Connection, callID, urn string) error {
	var cypher string
	name := urn
	switch {
	case strings.HasPrefix(urn, skillBenchSkillURNPrefix):
		name = strings.TrimPrefix(urn, skillBenchSkillURNPrefix)
		cypher = "MATCH (c:ToolCall {id: $call_id}) MERGE (target:Skill {id: $urn}) ON CREATE SET target.name = $name MERGE (c)-[:TOUCHED]->(target) RETURN target.id"
	case strings.HasPrefix(urn, skillBenchStepURNPrefix):
		name = strings.TrimPrefix(urn, skillBenchStepURNPrefix)
		cypher = "MATCH (c:ToolCall {id: $call_id}) MERGE (target:SkillStep {id: $urn}) ON CREATE SET target.name = $name MERGE (c)-[:TOUCHED]->(target) RETURN target.id"
	default:
		name = strings.TrimPrefix(urn, "urn:skillbench:file:")
		cypher = "MATCH (c:ToolCall {id: $call_id}) MERGE (target:Artifact {id: $urn}) ON CREATE SET target.path = $name MERGE (c)-[:TOUCHED]->(target) RETURN target.id"
	}
	if _, err := conn.QueryParams(cypher, map[string]any{
		"call_id": callID,
		"urn":     urn,
		"name":    name,
	}); err != nil {
		return fmt.Errorf("graph: link touched urn %q for call %q: %w", urn, callID, err)
	}
	return nil
}

func loadTouchedURNsByCall(conn *relate.Connection) map[string][]string {
	out := make(map[string][]string)
	res, err := conn.Query("MATCH (c:ToolCall)-[:TOUCHED]->(n) RETURN c.id, n.id")
	if err != nil || res == nil {
		return out
	}
	for _, row := range res.Rows {
		if len(row) < 2 {
			continue
		}
		cid := asString(row[0])
		urn := asString(row[1])
		if cid != "" && urn != "" {
			out[cid] = append(out[cid], urn)
		}
	}
	for cid := range out {
		sort.Strings(out[cid])
	}
	return out
}

func loadCallsBySession(conn *relate.Connection, touchedByCall map[string][]string) (map[string][]provenance.ToolCallRecord, error) {
	res, err := conn.Query(
		"MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall) WHERE s.app = 'skillbench' " +
			"RETURN s.id, c.id, c.seq, c.tool, c.intent, c.status, c.duration_ms, c.ts, c.error " +
			"ORDER BY s.id, c.seq",
	)
	if err != nil {
		return nil, fmt.Errorf("graph: query skillbench tool calls: %w", err)
	}

	out := make(map[string][]provenance.ToolCallRecord)
	for _, row := range res.Rows {
		if len(row) < 9 {
			continue
		}
		sid := asString(row[0])
		cid := asString(row[1])
		ts, _ := time.Parse(time.RFC3339Nano, asString(row[7]))
		out[sid] = append(out[sid], provenance.ToolCallRecord{
			SessionID:   sid,
			Seq:         int(asInt64(row[2])),
			ToolName:    asString(row[3]),
			Intent:      asString(row[4]),
			Status:      provenance.CallStatus(asString(row[5])),
			TouchedURNs: touchedByCall[cid],
			Duration:    time.Duration(asInt64(row[6])) * time.Millisecond,
			Timestamp:   ts,
			Error:       asString(row[8]),
		})
	}
	return out, nil
}

type taxonomyRow struct {
	task        string
	difficulty  string
	category    string
	subcategory string
	taskType    string
	skillType   string
}

func readTaxonomyCSV(path string) ([]taxonomyRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("graph: open taxonomy csv %q: %w", path, err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("graph: parse taxonomy csv %q: %w", path, err)
	}
	if len(records) < 2 {
		return nil, nil
	}

	colIdx := make(map[string]int, len(records[0]))
	for i, h := range records[0] {
		colIdx[strings.TrimSpace(strings.ToLower(h))] = i
	}
	getCol := func(row []string, key string) string {
		idx, ok := colIdx[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	var out []taxonomyRow
	for _, rec := range records[1:] {
		task := getCol(rec, "task")
		if task == "" {
			continue
		}
		out = append(out, taxonomyRow{
			task:        task,
			difficulty:  getCol(rec, "difficulty"),
			category:    getCol(rec, "category"),
			subcategory: getCol(rec, "subcategory"),
			taskType:    getCol(rec, "task_type"),
			skillType:   getCol(rec, "skill_type"),
		})
	}
	return out, nil
}

type aipSkillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

type aipProcedureDoc struct {
	Purpose string        `yaml:"purpose"`
	Steps   []aipStepSpec `yaml:"steps"`
}

type aipStepSpec struct {
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Script      string      `yaml:"script"`
	DependsOn   []string    `yaml:"depends_on"`
	Inputs      []aipIOPort `yaml:"inputs"`
	Outputs     []aipIOPort `yaml:"outputs"`
}

type aipIOPort struct {
	Name string `yaml:"name"`
}

type parsedAIPSkill struct {
	task        string
	mode        string
	name        string
	description string
	steps       []aipStepSpec
}

func discoverAIPSkillDocs(root string) ([]parsedAIPSkill, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || d.Name() != "SKILL.md" {
			return nil
		}
		// Skip archived source copies like source/ORIGINAL_SKILL.md (already filtered by exact name).
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("graph: walk skills root %q: %w", root, err)
	}
	sort.Strings(paths)

	var out []parsedAIPSkill
	for _, p := range paths {
		spec, ok := parseAIPSkillFile(root, p)
		if !ok {
			continue
		}
		out = append(out, spec)
	}
	return out, nil
}

func parseAIPSkillFile(root, path string) (parsedAIPSkill, bool) {
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return parsedAIPSkill{}, false
	}
	raw := string(rawBytes)

	var fm aipSkillFrontmatter
	if m := reYAMLFrontmatter.FindStringSubmatch(raw); len(m) == 2 {
		_ = yaml.Unmarshal([]byte(m[1]), &fm)
	}

	var proc aipProcedureDoc
	if m := reFencedYAMLBlock.FindStringSubmatch(raw); len(m) == 2 {
		_ = yaml.Unmarshal([]byte(m[1]), &proc)
	}

	rel, err := filepath.Rel(root, path)
	if err != nil {
		return parsedAIPSkill{}, false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	task := ""
	mode := "aip"
	skillName := strings.TrimSpace(fm.Name)
	if len(parts) >= 4 {
		task = parts[0]
		mode = parts[1]
		if skillName == "" {
			skillName = parts[2]
		}
	} else if len(parts) >= 2 && skillName == "" {
		skillName = parts[len(parts)-2]
	}
	if skillName == "" {
		return parsedAIPSkill{}, false
	}

	return parsedAIPSkill{
		task:        task,
		mode:        mode,
		name:        skillName,
		description: strings.TrimSpace(fm.Description),
		steps:       proc.Steps,
	}, true
}

func persistAIPSkillSpec(conn *relate.Connection, spec parsedAIPSkill) (int, error) {
	skillURN := skillBenchSkillURNPrefix + spec.name
	_, err := conn.QueryParams(
		"MERGE (sk:Skill {id: $id}) SET sk.name = $name, sk.mode = $mode, sk.description = $desc RETURN sk.id",
		map[string]any{
			"id":   skillURN,
			"name": spec.name,
			"mode": spec.mode,
			"desc": spec.description,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("graph: persist skill %q: %w", spec.name, err)
	}

	if spec.task != "" {
		taskURN := skillBenchTaskURNPrefix + spec.task
		if _, err := conn.QueryParams(
			"MERGE (t:Task {id: $tid}) ON CREATE SET t.name = $tname "+
				"WITH t MATCH (sk:Skill {id: $sid}) MERGE (t)-[:USES_SKILL]->(sk) RETURN sk.id",
			map[string]any{
				"tid":   taskURN,
				"tname": spec.task,
				"sid":   skillURN,
			},
		); err != nil {
			return 0, fmt.Errorf("graph: link task %q -> skill %q: %w", spec.task, spec.name, err)
		}
	}

	outputProducer := make(map[string]string)
	stepURNs := make(map[string]string, len(spec.steps))

	for i, st := range spec.steps {
		stepName := strings.TrimSpace(st.Name)
		if stepName == "" {
			stepName = fmt.Sprintf("step-%d", i+1)
		}
		stepURN := fmt.Sprintf("%s%s/%s", skillBenchStepURNPrefix, spec.name, stepName)
		stepURNs[stepName] = stepURN
		for _, outPort := range st.Outputs {
			if pname := strings.TrimSpace(outPort.Name); pname != "" {
				outputProducer[pname] = stepURN
			}
		}

		if _, err := conn.QueryParams(
			"MATCH (sk:Skill {id: $sid}) "+
				"MERGE (st:SkillStep {id: $id}) "+
				"SET st.name = $name, st.seq = $seq, st.script = $script, st.description = $desc "+
				"MERGE (sk)-[:HAS_STEP]->(st) RETURN st.id",
			map[string]any{
				"sid":    skillURN,
				"id":     stepURN,
				"name":   stepName,
				"seq":    i + 1,
				"script": strings.TrimSpace(st.Script),
				"desc":   strings.TrimSpace(st.Description),
			},
		); err != nil {
			return 0, fmt.Errorf("graph: persist skill step %q: %w", stepURN, err)
		}
	}

	depEdges := 0
	for i, st := range spec.steps {
		stepName := strings.TrimSpace(st.Name)
		if stepName == "" {
			stepName = fmt.Sprintf("step-%d", i+1)
		}
		currURN := stepURNs[stepName]
		deps := make(map[string]struct{})
		for _, d := range st.DependsOn {
			if targetURN, ok := stepURNs[strings.TrimSpace(d)]; ok && targetURN != currURN {
				deps[targetURN] = struct{}{}
			}
		}
		for _, inPort := range st.Inputs {
			if prodURN, ok := outputProducer[strings.TrimSpace(inPort.Name)]; ok && prodURN != currURN {
				deps[prodURN] = struct{}{}
			}
		}

		var sortedDeps []string
		for u := range deps {
			sortedDeps = append(sortedDeps, u)
		}
		sort.Strings(sortedDeps)

		for _, depURN := range sortedDeps {
			if _, err := conn.QueryParams(
				"MATCH (a:SkillStep {id: $from_id}), (b:SkillStep {id: $to_id}) "+
					"MERGE (a)-[:DEPENDS_ON]->(b) RETURN b.id",
				map[string]any{
					"from_id": currURN,
					"to_id":   depURN,
				},
			); err != nil {
				return depEdges, fmt.Errorf("graph: link step dep %q -> %q: %w", currURN, depURN, err)
			}
			depEdges++
		}
	}
	return depEdges, nil
}

func asBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func asFloat64Value(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	case int:
		return float64(n)
	default:
		return 0
	}
}

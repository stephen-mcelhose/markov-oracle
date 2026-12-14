package provenance

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	skillBenchURNPrefixSkill = "urn:skillbench:skill:"
	skillBenchURNPrefixFile  = "urn:skillbench:file:"
	skillBenchDefaultMode    = "unknown"
	skillBenchPassThreshold  = 1.0
	maxScannerLineBytes      = 4 * 1024 * 1024
)

var (
	// ErrInvalidSkillBenchDir indicates a missing or malformed SkillBench trial or campaign directory.
	ErrInvalidSkillBenchDir = errors.New("provenance: invalid skillbench directory")

	reToolCallIDMillis = regexp.MustCompile(`^([A-Za-z0-9_.-]+)__.*_(\d{10,16})_\d+$`)
	reActivatedSkill   = regexp.MustCompile(`Skill \*\*([A-Za-z0-9._-]+)\*\* activated`)
	reQuotedSkillTitle = regexp.MustCompile(`^"([A-Za-z0-9._-]+)"\s*:`)
	reSkillsPathName   = regexp.MustCompile(`/skills/([A-Za-z0-9._-]+)`)
	reWritingToFile    = regexp.MustCompile(`^Writing to\s+([^\s]+)`)
	reTrialIndexPath   = regexp.MustCompile(`__t(\d+)$`)
	reUnixPathToken    = regexp.MustCompile(`(/[A-Za-z0-9._/-]+/[A-Za-z0-9_-]+\.[A-Za-z0-9]{1,8})(?:[^A-Za-z0-9._/-]|$)`)
)

// SkillBenchParseOptions controls how ACP trajectory events are normalized.
type SkillBenchParseOptions struct {
	// DetectSoftErrors inspects run_shell_command output text for bash syntax
	// errors, Python tracebacks, and non-zero failure signatures even when ACP
	// reports status="completed".
	DetectSoftErrors bool
}

// DefaultSkillBenchParseOptions returns the recommended parser configuration
// with soft shell-error detection enabled.
func DefaultSkillBenchParseOptions() SkillBenchParseOptions {
	return SkillBenchParseOptions{
		DetectSoftErrors: true,
	}
}

// SkillBenchTrial bundles a parsed SessionTrajectory with authoritative
// SkillBench trial metadata and event accounting.
type SkillBenchTrial struct {
	TrialDir       string            `json:"trial_dir"`
	Task           string            `json:"task"`
	Mode           string            `json:"mode"`
	Model          string            `json:"model"`
	Agent          string            `json:"agent"`
	TrialIndex     int               `json:"trial_index"`
	RolloutName    string            `json:"rollout_name"`
	Reward         *float64          `json:"reward,omitempty"`
	Error          string            `json:"error,omitempty"`
	Partial        bool              `json:"partial_trajectory"`
	ParsedEvents   int               `json:"parsed_events"`
	SkippedEvents  int               `json:"skipped_events"`
	SoftErrorCalls int               `json:"soft_error_calls"`
	Trajectory     SessionTrajectory `json:"trajectory"`
}

type acpEvent struct {
	Type       string           `json:"type"`
	ToolCallID string           `json:"tool_call_id"`
	Kind       string           `json:"kind"`
	Title      string           `json:"title"`
	Status     string           `json:"status"`
	Content    []acpContentItem `json:"content"`
}

type acpContentItem struct {
	Type    string          `json:"type"`
	Content *acpContentBody `json:"content"`
}

type acpContentBody struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type skillBenchResultFile struct {
	TaskName          string         `json:"task_name"`
	RolloutName       string         `json:"rollout_name"`
	Rewards           map[string]any `json:"rewards"`
	Agent             string         `json:"agent"`
	Model             string         `json:"model"`
	Error             string         `json:"error"`
	PartialTrajectory bool           `json:"partial_trajectory"`
	StartedAt         string         `json:"started_at"`
	FinishedAt        string         `json:"finished_at"`
}

// LoadSkillBenchRun walks rootDir for SkillBench trials anchored strictly on
// `trajectory/acp_trajectory.jsonl` (avoiding double-counting mirrored
// `agent/acp_trajectory.jsonl` files) and returns parsed trials ordered
// deterministically by SessionID.
func LoadSkillBenchRun(rootDir string, opts SkillBenchParseOptions) ([]SkillBenchTrial, error) {
	trimmed := strings.TrimSpace(rootDir)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: root directory must be non-empty", ErrInvalidSkillBenchDir)
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSkillBenchDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: %q is not a directory", ErrInvalidSkillBenchDir, trimmed)
	}

	trialDirs, err := discoverSkillBenchTrialDirs(trimmed)
	if err != nil {
		return nil, err
	}
	if len(trialDirs) == 0 {
		return nil, fmt.Errorf("%w: no trajectory/acp_trajectory.jsonl files found under %q", ErrInvalidSkillBenchDir, trimmed)
	}

	trials := make([]SkillBenchTrial, 0, len(trialDirs))
	for _, dir := range trialDirs {
		trial, err := ParseSkillBenchTrialDir(dir, opts)
		if err != nil {
			return nil, err
		}
		trials = append(trials, trial)
	}

	sort.Slice(trials, func(i, j int) bool {
		return trials[i].Trajectory.SessionID < trials[j].Trajectory.SessionID
	})
	return trials, nil
}

// ParseSkillBenchTrialDir parses a single SkillBench trial directory containing
// `trajectory/acp_trajectory.jsonl` (and optional `result.json`, `verifier/reward.txt`)
// into a normalized SkillBenchTrial and SessionTrajectory.
func ParseSkillBenchTrialDir(trialDir string, opts SkillBenchParseOptions) (SkillBenchTrial, error) {
	trimmed := strings.TrimSpace(trialDir)
	if trimmed == "" {
		return SkillBenchTrial{}, fmt.Errorf("%w: trial directory must be non-empty", ErrInvalidSkillBenchDir)
	}

	trajPath := filepath.Join(trimmed, "trajectory", "acp_trajectory.jsonl")
	if _, err := os.Stat(trajPath); err != nil {
		return SkillBenchTrial{}, fmt.Errorf("%w: missing %q: %v", ErrInvalidSkillBenchDir, trajPath, err)
	}

	meta := deriveTrialMetadata(trimmed)
	events, err := readACPEvents(trajPath)
	if err != nil {
		return SkillBenchTrial{}, err
	}

	trial := buildSkillBenchTrial(trimmed, meta, events, opts)
	return trial, nil
}

func discoverSkillBenchTrialDirs(rootDir string) ([]string, error) {
	seen := make(map[string]struct{})
	var dirs []string

	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || d.Name() != "acp_trajectory.jsonl" {
			return nil
		}
		parent := filepath.Dir(path)
		if filepath.Base(parent) != "trajectory" {
			return nil
		}
		trialDir := filepath.Dir(parent)
		if _, exists := seen[trialDir]; !exists {
			seen[trialDir] = struct{}{}
			dirs = append(dirs, trialDir)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("provenance: walk skillbench run %q: %w", rootDir, err)
	}
	sort.Strings(dirs)
	return dirs, nil
}

type trialMetadata struct {
	task        string
	mode        string
	model       string
	agent       string
	trialIndex  int
	rolloutName string
	reward      *float64
	errMsg      string
	partial     bool
	startedAt   time.Time
	finishedAt  time.Time
}

func deriveTrialMetadata(trialDir string) trialMetadata {
	meta := trialMetadata{
		task:        filepath.Base(trialDir),
		mode:        skillBenchDefaultMode,
		rolloutName: filepath.Base(trialDir),
	}

	if res, ok := readSkillBenchResult(filepath.Join(trialDir, "result.json")); ok {
		if res.TaskName != "" {
			meta.task = res.TaskName
		}
		if res.RolloutName != "" {
			meta.rolloutName = res.RolloutName
		}
		meta.model = strings.TrimSpace(res.Model)
		meta.agent = strings.TrimSpace(res.Agent)
		meta.errMsg = strings.TrimSpace(res.Error)
		meta.partial = res.PartialTrajectory
		meta.startedAt = parseResultTimestamp(res.StartedAt)
		meta.finishedAt = parseResultTimestamp(res.FinishedAt)
		if r, found := extractRewardFromMap(res.Rewards); found {
			meta.reward = new(r)
		}
	}

	if meta.reward == nil {
		if r, found := readRewardTxt(filepath.Join(trialDir, "verifier", "reward.txt")); found {
			meta.reward = new(r)
		}
	}

	mode, trialIdx := parseModeAndTrialFromPath(trialDir)
	if mode != "" {
		meta.mode = mode
	}
	meta.trialIndex = trialIdx
	return meta
}

func readSkillBenchResult(path string) (skillBenchResultFile, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return skillBenchResultFile{}, false
	}
	var res skillBenchResultFile
	if err := json.Unmarshal(raw, &res); err != nil {
		return skillBenchResultFile{}, false
	}
	return res, true
}

func readRewardTxt(path string) (float64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func extractRewardFromMap(m map[string]any) (float64, bool) {
	if len(m) == 0 {
		return 0, false
	}
	for _, key := range []string{"reward", "score", "pass"} {
		if v, ok := m[key]; ok {
			if f, ok := asFloat64(v); ok {
				return f, true
			}
		}
	}
	for _, v := range m {
		if f, ok := asFloat64(v); ok {
			return f, true
		}
	}
	return 0, false
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case bool:
		if n {
			return 1.0, true
		}
		return 0.0, true
	default:
		return 0, false
	}
}

func parseResultTimestamp(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func parseModeAndTrialFromPath(trialDir string) (string, int) {
	knownModes := []string{
		"aip-from-instruction",
		"aip-from-curated",
		"selfgen-skill-creator",
		"human-curated",
		"noskill",
	}
	parts := strings.Split(filepath.ToSlash(trialDir), "/")
	foundMode := ""
	trialIdx := 0

	for _, part := range parts {
		if foundMode == "" {
			for _, m := range knownModes {
				if strings.Contains(part, "__"+m+"__") || strings.Contains(part, "-"+m+"-") || strings.HasSuffix(part, "__"+m) {
					foundMode = m
					break
				}
			}
		}
		if match := reTrialIndexPath.FindStringSubmatch(part); len(match) == 2 {
			if idx, err := strconv.Atoi(match[1]); err == nil {
				trialIdx = idx
			}
		}
	}
	return foundMode, trialIdx
}

func readACPEvents(path string) ([]acpEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("provenance: open acp trajectory %q: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), maxScannerLineBytes)

	var events []acpEvent
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev acpEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return nil, fmt.Errorf("provenance: parse %q line %d: %w", path, lineNo, err)
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("provenance: scan %q: %w", path, err)
	}
	return events, nil
}

func buildSkillBenchTrial(trialDir string, meta trialMetadata, events []acpEvent, opts SkillBenchParseOptions) SkillBenchTrial {
	sessionID := formatSkillBenchSessionID(meta)
	success := meta.reward != nil && *meta.reward >= skillBenchPassThreshold

	var calls []ToolCallRecord
	parsed := 0
	skipped := 0
	softErrors := 0

	for _, ev := range events {
		if ev.Type != "tool_call" {
			skipped++
			continue
		}
		parsed++
		rec, isSoftErr := normalizeACPToolCall(sessionID, len(calls)+1, ev, opts)
		if isSoftErr {
			softErrors++
		}
		calls = append(calls, rec)
	}

	assignCallDurations(calls)

	startTime := meta.startedAt
	endTime := meta.finishedAt
	if startTime.IsZero() && len(calls) > 0 {
		startTime = calls[0].Timestamp
	}
	if endTime.IsZero() && len(calls) > 0 {
		endTime = calls[len(calls)-1].Timestamp
	}

	return SkillBenchTrial{
		TrialDir:       trialDir,
		Task:           meta.task,
		Mode:           meta.mode,
		Model:          meta.model,
		Agent:          meta.agent,
		TrialIndex:     meta.trialIndex,
		RolloutName:    meta.rolloutName,
		Reward:         meta.reward,
		Error:          meta.errMsg,
		Partial:        meta.partial,
		ParsedEvents:   parsed,
		SkippedEvents:  skipped,
		SoftErrorCalls: softErrors,
		Trajectory: SessionTrajectory{
			SessionID: sessionID,
			StartTime: startTime,
			EndTime:   endTime,
			Calls:     calls,
			Success:   success,
		},
	}
}

func formatSkillBenchSessionID(meta trialMetadata) string {
	modelPart := strings.ReplaceAll(meta.model, "/", "_")
	if modelPart == "" {
		modelPart = "unknown-model"
	}
	rollout := meta.rolloutName
	if rollout == "" {
		rollout = fmt.Sprintf("t%d", meta.trialIndex)
	}
	return fmt.Sprintf("skillbench:%s:%s:%s:%s", meta.task, meta.mode, modelPart, rollout)
}

func normalizeACPToolCall(sessionID string, seq int, ev acpEvent, opts SkillBenchParseOptions) (ToolCallRecord, bool) {
	toolName, ts := parseToolCallID(ev.ToolCallID)
	channel := classifySkillBenchChannel(toolName, ev.Kind)
	outputText := extractACPContentText(ev.Content)
	urns := extractSkillBenchURNs(toolName, ev.Title, outputText)

	status, errSummary, isSoftErr := classifyToolCallStatus(toolName, ev.Status, outputText, opts.DetectSoftErrors)

	return ToolCallRecord{
		SessionID:   sessionID,
		Seq:         seq,
		ToolName:    toolName,
		Intent:      channel,
		Status:      status,
		TouchedURNs: urns,
		Timestamp:   ts,
		Error:       errSummary,
	}, isSoftErr
}

func parseToolCallID(toolCallID string) (string, time.Time) {
	trimmed := strings.TrimSpace(toolCallID)
	if trimmed == "" {
		return "unknown_tool", time.Time{}
	}
	if match := reToolCallIDMillis.FindStringSubmatch(trimmed); len(match) == 3 {
		if ms, err := strconv.ParseInt(match[2], 10, 64); err == nil {
			return match[1], time.UnixMilli(ms).UTC()
		}
		return match[1], time.Time{}
	}
	if idx := strings.Index(trimmed, "__"); idx > 0 {
		return trimmed[:idx], time.Time{}
	}
	return trimmed, time.Time{}
}

func classifySkillBenchChannel(toolName, kind string) string {
	if toolName == "activate_skill" {
		return "skill"
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "think", "read", "edit", "execute", "search":
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return "tool"
	}
}

func extractACPContentText(items []acpContentItem) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	for _, item := range items {
		if item.Content == nil || item.Content.Text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(item.Content.Text)
	}
	return b.String()
}

func extractSkillBenchURNs(toolName, title, outputText string) []string {
	seen := make(map[string]struct{})
	add := func(urn string) {
		if urn == "" {
			return
		}
		seen[urn] = struct{}{}
	}

	if toolName == "activate_skill" {
		if m := reActivatedSkill.FindStringSubmatch(outputText); len(m) == 2 {
			add(skillBenchURNPrefixSkill + m[1])
		} else if m := reQuotedSkillTitle.FindStringSubmatch(strings.TrimSpace(title)); len(m) == 2 {
			add(skillBenchURNPrefixSkill + m[1])
		}
	}

	for _, m := range reSkillsPathName.FindAllStringSubmatch(title+"\n"+outputText, -1) {
		if len(m) == 2 {
			add(skillBenchURNPrefixSkill + m[1])
		}
	}

	trimmedTitle := strings.TrimSpace(title)
	switch toolName {
	case "read_file":
		if trimmedTitle != "" && !strings.ContainsAny(trimmedTitle, " \t\n") {
			add(skillBenchURNPrefixFile + normalizeURNPath(trimmedTitle))
		}
	case "write_file":
		if m := reWritingToFile.FindStringSubmatch(trimmedTitle); len(m) == 2 {
			add(skillBenchURNPrefixFile + normalizeURNPath(m[1]))
		}
	case "run_shell_command":
		for _, m := range reUnixPathToken.FindAllStringSubmatch(trimmedTitle, -1) {
			if len(m) == 2 && !isDotDirPath(m[1]) {
				add(skillBenchURNPrefixFile + normalizeURNPath(m[1]))
			}
		}
	}

	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for u := range seen {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func normalizeURNPath(raw string) string {
	cleaned := strings.TrimPrefix(strings.TrimSpace(raw), "/")
	cleaned = strings.ReplaceAll(cleaned, " ", "_")
	return cleaned
}

func isDotDirPath(p string) bool {
	base := filepath.Base(strings.TrimSpace(p))
	return strings.HasPrefix(base, ".")
}

func classifyToolCallStatus(toolName, acpStatus, outputText string, detectSoftErrors bool) (CallStatus, string, bool) {
	if strings.EqualFold(strings.TrimSpace(acpStatus), "failed") {
		return StatusError, summarizeFirstLine(outputText, "tool call failed"), false
	}
	if detectSoftErrors && toolName == "run_shell_command" {
		if sig, ok := detectSoftShellError(outputText); ok {
			return StatusError, sig, true
		}
	}
	if toolName == "read_file" || toolName == "list_directory" || toolName == "activate_skill" {
		return StatusRead, "", false
	}
	return StatusCommitted, "", false
}

func detectSoftShellError(outputText string) (string, bool) {
	if strings.TrimSpace(outputText) == "" {
		return "", false
	}
	patterns := []string{
		"Traceback (most recent call last):",
		"syntax error near unexpected token",
		"SyntaxError:",
		"IndentationError:",
		"ModuleNotFoundError:",
		"File \"<string>\", line ",
		"command not found",
		"No such file or directory",
	}
	for _, pat := range patterns {
		if strings.Contains(outputText, pat) {
			return summarizeFirstLine(outputText, pat), true
		}
	}
	return "", false
}

func summarizeFirstLine(text, fallback string) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if len(trimmed) > 160 {
				return trimmed[:160]
			}
			return trimmed
		}
	}
	return fallback
}

func assignCallDurations(calls []ToolCallRecord) {
	for i := 0; i+1 < len(calls); i++ {
		if calls[i].Timestamp.IsZero() || calls[i+1].Timestamp.IsZero() {
			continue
		}
		if delta := calls[i+1].Timestamp.Sub(calls[i].Timestamp); delta >= 0 {
			calls[i].Duration = delta
		}
	}
}

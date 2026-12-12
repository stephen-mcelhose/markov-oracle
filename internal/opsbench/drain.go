package opsbench

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	drain "github.com/stephen-mcelhose/drain-go"
)

// LogEntry represents a single structured service log record with timestamp,
// severity level, optional trace correlation ID, and raw message text.
type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Service   string    `json:"service"`
	Level     string    `json:"level"`
	TraceID   string    `json:"trace_id,omitempty"`
	Message   string    `json:"message"`
}

// DrainCluster summarizes a log-template cluster mined by stephen-mcelhose/drain-go
// with grain-compatible display fields (Count, Severity, Template) plus ops metadata.
type DrainCluster struct {
	ClusterID  string    `json:"cluster_id"`
	URN        string    `json:"urn"`
	Severity   string    `json:"severity"`
	Template   string    `json:"template"`
	Count      int       `json:"count"`
	ErrorCount int       `json:"error_count"`
	Novel      bool      `json:"novel,omitempty"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	SampleMsg  string    `json:"sample_message"`
	TraceIDs   []string  `json:"trace_ids,omitempty"`
}

// TimeBucket summarizes log volume and error rate over a fixed time window
// for incident onset and spike detection.
type TimeBucket struct {
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	TotalCount int       `json:"total_count"`
	ErrorCount int       `json:"error_count"`
	ErrorRate  float64   `json:"error_rate"`
	IsSpike    bool      `json:"is_spike"`
}

// GrainOptions mirrors the stephen-mcelhose/grain CLI options for configuring
// drain-go clustering, named masks, output filtering, and state persistence.
type GrainOptions struct {
	SimThreshold          float64  `json:"sim_th,omitempty"`
	Depth                 int      `json:"depth,omitempty"`
	MaxChildren           int      `json:"max_children,omitempty"`
	MaxClusters           int      `json:"max_clusters,omitempty"`
	NoParametrizeNumerics bool     `json:"no_parametrize_numerics,omitempty"`
	Masks                 []string `json:"masks,omitempty"`
	MinCount              int      `json:"min_count,omitempty"`
	Truncate              int      `json:"truncate,omitempty"`
	StateFile             string   `json:"state_file,omitempty"`
}

// DefaultGrainOptions returns grain-compatible defaults (sim_th=0.4, depth=3,
// max_children=50, masks=[timestamp, uuid, ip, hex], min_count=1, truncate=120).
func DefaultGrainOptions() GrainOptions {
	return GrainOptions{
		SimThreshold: 0.4,
		Depth:        3,
		MaxChildren:  50,
		Masks:        []string{"timestamp", "uuid", "ip", "hex"},
		MinCount:     1,
		Truncate:     120,
	}
}

// StateSummary mirrors `grain inspect` JSON output for a persisted drain-go state file.
type StateSummary struct {
	ClusterCount int            `json:"cluster_count"`
	Clusters     []DrainCluster `json:"clusters"`
}

var namedMasks = map[string][]drain.Mask{
	"ksuid":       {{Name: "KSUID", Pattern: `\b[0-9A-Za-z]{27}\b`}},
	"uuid":        {{Name: "UUID", Pattern: `\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`}},
	"url":         {{Name: "URL", Pattern: `https?://[^\s"'<>]+`}},
	"gcs":         {{Name: "GCS", Pattern: `gs://[^\s"'<>]+`}},
	"ip":          {{Name: "IP", Pattern: `\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b`}},
	"hex":         {{Name: "HEX", Pattern: `\b(?:0x)?[0-9a-fA-F]{8,}\b`}},
	"email":       {{Name: "EMAIL", Pattern: `\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`}},
	"rfc3339nano": {{Name: "TIMESTAMP", Pattern: `\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}\.\d+(?:Z|[+-]\d{2}:?\d{2})?`}},
	"rfc3339":     {{Name: "TIMESTAMP", Pattern: `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:?\d{2})?`}},
	"datetime":    {{Name: "DATETIME", Pattern: `\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}`}},
	"dateonly":    {{Name: "DATE", Pattern: `\b\d{4}-\d{2}-\d{2}\b`}},
	"timeonly":    {{Name: "TIME", Pattern: `\b\d{2}:\d{2}:\d{2}\b`}},
	"timestamp": {
		{Name: "TIMESTAMP", Pattern: `\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}\.\d+(?:Z|[+-]\d{2}:?\d{2})?`},
		{Name: "TIMESTAMP", Pattern: `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:?\d{2})?`},
		{Name: "DATETIME", Pattern: `\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}`},
		{Name: "DATE", Pattern: `\b\d{4}-\d{2}-\d{2}\b`},
		{Name: "TIME", Pattern: `\b\d{2}:\d{2}:\d{2}\b`},
	},
}

// ResolveMaskSpecs converts grain mask specs into drain.Mask entries.
// Supports built-in names (ksuid, uuid, url, gcs, ip, hex, email, timestamp, ...),
// named custom patterns (`NAME=REGEX`), and raw regexes (replaced with `*`).
func ResolveMaskSpecs(specs []string) []drain.Mask {
	var out []drain.Mask
	for _, raw := range specs {
		spec := strings.TrimSpace(raw)
		if spec == "" {
			continue
		}
		if preset, ok := namedMasks[strings.ToLower(spec)]; ok {
			out = append(out, preset...)
			continue
		}
		if eq := strings.IndexByte(spec, '='); eq > 0 {
			name := strings.TrimSpace(spec[:eq])
			pat := strings.TrimSpace(spec[eq+1:])
			if name != "" && pat != "" {
				out = append(out, drain.Mask{Name: name, Pattern: pat})
				continue
			}
		}
		out = append(out, drain.Mask{Name: "*", Pattern: spec})
	}
	return out
}

// ToDrainConfig translates GrainOptions into a stephen-mcelhose/drain-go Config.
func (o GrainOptions) ToDrainConfig() drain.Config {
	sim := o.SimThreshold
	if sim <= 0 {
		sim = 0.4
	}
	depth := o.Depth
	if depth <= 0 {
		depth = 3
	}
	leading := depth - 1
	if leading < 1 {
		leading = 1
	}
	maxChildren := o.MaxChildren
	if maxChildren <= 0 {
		maxChildren = 50
	}
	paramNum := !o.NoParametrizeNumerics
	return drain.Config{
		LeadingTokens:            leading,
		SimilarityThreshold:      sim,
		MaxChildren:              maxChildren,
		MaxClusters:              o.MaxClusters,
		ParametrizeNumericTokens: &paramNum,
		Masks:                    ResolveMaskSpecs(o.Masks),
	}
}

type clusterMeta struct {
	severity   string
	errorCount int
	novel      bool
	firstSeen  time.Time
	lastSeen   time.Time
	sampleMsg  string
	traceSet   map[string]bool
}

// DrainLogClassifier wraps github.com/stephen-mcelhose/drain-go with grain
// features: named masks, min-count/truncate filtering, severity tracking,
// novelty detection, and persistent state-file load/save.
type DrainLogClassifier struct {
	opts   GrainOptions
	parser *drain.Parser
	meta   map[int]*clusterMeta
	loaded bool
}

// NewDrainLogClassifier initializes a DrainLogClassifier backed by drain-go.
// If opts.StateFile exists on disk, prior templates are loaded automatically.
func NewDrainLogClassifier(opts GrainOptions) (*DrainLogClassifier, error) {
	if opts.MinCount <= 0 {
		opts.MinCount = 1
	}
	var (
		p      *drain.Parser
		loaded bool
		err    error
	)
	if opts.StateFile != "" {
		if raw, readErr := os.ReadFile(opts.StateFile); readErr == nil {
			p, err = drain.Load(raw)
			if err != nil {
				return nil, fmt.Errorf("load drain state file %q: %w", opts.StateFile, err)
			}
			loaded = true
		} else if !os.IsNotExist(readErr) {
			return nil, fmt.Errorf("read drain state file %q: %w", opts.StateFile, readErr)
		}
	}
	if p == nil {
		p, err = drain.New(opts.ToDrainConfig())
		if err != nil {
			return nil, fmt.Errorf("init drain-go parser: %w", err)
		}
	}
	return &DrainLogClassifier{
		opts:   opts,
		parser: p,
		meta:   make(map[int]*clusterMeta),
		loaded: loaded,
	}, nil
}

// SaveState persists the underlying drain-go parser state to opts.StateFile.
func (c *DrainLogClassifier) SaveState() error {
	if c.opts.StateFile == "" {
		return nil
	}
	raw, err := c.parser.Serialize()
	if err != nil {
		return fmt.Errorf("serialize drain state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(c.opts.StateFile), 0o755); err != nil {
		return fmt.Errorf("mkdir for drain state: %w", err)
	}
	return os.WriteFile(c.opts.StateFile, raw, 0o644)
}

// InspectStateFile loads a persisted drain-go state file and returns its summary
// (equivalent to `grain inspect`).
func InspectStateFile(path string) (*StateSummary, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read state file %q: %w", path, err)
	}
	p, err := drain.Load(raw)
	if err != nil {
		return nil, fmt.Errorf("load drain state %q: %w", path, err)
	}
	clusters := p.Clusters()
	out := make([]DrainCluster, 0, len(clusters))
	for _, cl := range clusters {
		cid := fmt.Sprintf("drain_%03d", cl.ID)
		out = append(out, DrainCluster{
			ClusterID: cid,
			URN:       "urn:ops:template:" + cid,
			Template:  strings.Join(cl.Template, " "),
			Count:     cl.Size,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].ClusterID < out[j].ClusterID
	})
	return &StateSummary{
		ClusterCount: len(out),
		Clusters:     out,
	}, nil
}

// Ingest trains the underlying drain-go parser on entry.Message and tracks
// severity, error counts, novelty (when loaded from prior state), timestamps,
// and correlated trace IDs per cluster.
func (c *DrainLogClassifier) Ingest(entry LogEntry) drain.Result {
	res := c.parser.Train(entry.Message)
	m, ok := c.meta[res.ClusterID]
	if !ok {
		m = &clusterMeta{
			severity:  strings.ToUpper(strings.TrimSpace(entry.Level)),
			novel:     c.loaded && res.Change == drain.ClusterCreated,
			firstSeen: entry.Timestamp,
			lastSeen:  entry.Timestamp,
			sampleMsg: entry.Message,
			traceSet:  make(map[string]bool),
		}
		c.meta[res.ClusterID] = m
	}
	if sev := strings.ToUpper(strings.TrimSpace(entry.Level)); severityRank(sev) > severityRank(m.severity) {
		m.severity = sev
	}
	if !entry.Timestamp.IsZero() {
		if m.firstSeen.IsZero() || entry.Timestamp.Before(m.firstSeen) {
			m.firstSeen = entry.Timestamp
		}
		if entry.Timestamp.After(m.lastSeen) {
			m.lastSeen = entry.Timestamp
		}
	}
	if isErrorLevel(entry.Level) {
		m.errorCount++
	}
	if entry.TraceID != "" && len(m.traceSet) < 5 {
		m.traceSet[entry.TraceID] = true
	}
	return res
}

// Clusters returns mined drain-go clusters filtered by MinCount, truncated to
// Truncate chars if set, and sorted by ErrorCount DESC, Count DESC.
func (c *DrainLogClassifier) Clusters() []DrainCluster {
	raw := c.parser.Clusters()
	out := make([]DrainCluster, 0, len(raw))
	for _, cl := range raw {
		if cl.Size < c.opts.MinCount {
			continue
		}
		tmpl := strings.Join(cl.Template, " ")
		if c.opts.Truncate > 3 && len(tmpl) > c.opts.Truncate {
			tmpl = tmpl[:c.opts.Truncate-3] + "..."
		}
		cid := fmt.Sprintf("drain_%03d", cl.ID)
		dc := DrainCluster{
			ClusterID: cid,
			URN:       "urn:ops:template:" + cid,
			Template:  tmpl,
			Count:     cl.Size,
		}
		if m, ok := c.meta[cl.ID]; ok {
			dc.Severity = m.severity
			dc.ErrorCount = m.errorCount
			dc.Novel = m.novel
			dc.FirstSeen = m.firstSeen
			dc.LastSeen = m.lastSeen
			dc.SampleMsg = m.sampleMsg
			for tid := range m.traceSet {
				dc.TraceIDs = append(dc.TraceIDs, tid)
			}
			sort.Strings(dc.TraceIDs)
		}
		out = append(out, dc)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ErrorCount != out[j].ErrorCount {
			return out[i].ErrorCount > out[j].ErrorCount
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].ClusterID < out[j].ClusterID
	})
	return out
}

// BucketLogsByTime aggregates log entries into fixed-duration time buckets and
// flags error-rate spikes (error_rate >= 0.30 and error_count >= 2).
func BucketLogsByTime(entries []LogEntry, bucketSize time.Duration) []TimeBucket {
	if len(entries) == 0 {
		return nil
	}
	if bucketSize <= 0 {
		bucketSize = time.Minute
	}

	minT := entries[0].Timestamp
	maxT := entries[0].Timestamp
	for _, e := range entries[1:] {
		if e.Timestamp.Before(minT) {
			minT = e.Timestamp
		}
		if e.Timestamp.After(maxT) {
			maxT = e.Timestamp
		}
	}

	startAligned := minT.Truncate(bucketSize)
	numBuckets := int(maxT.Truncate(bucketSize).Sub(startAligned)/bucketSize) + 1
	buckets := make([]TimeBucket, numBuckets)
	for i := range numBuckets {
		s := startAligned.Add(time.Duration(i) * bucketSize)
		buckets[i] = TimeBucket{Start: s, End: s.Add(bucketSize)}
	}

	for _, e := range entries {
		idx := int(e.Timestamp.Truncate(bucketSize).Sub(startAligned) / bucketSize)
		if idx < 0 || idx >= numBuckets {
			continue
		}
		buckets[idx].TotalCount++
		if isErrorLevel(e.Level) {
			buckets[idx].ErrorCount++
		}
	}

	for i := range buckets {
		if buckets[i].TotalCount > 0 {
			buckets[i].ErrorRate = float64(buckets[i].ErrorCount) / float64(buckets[i].TotalCount)
			buckets[i].IsSpike = buckets[i].ErrorCount >= 2 && buckets[i].ErrorRate >= 0.30
		}
	}
	return buckets
}

func isErrorLevel(level string) bool {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "ERROR", "FATAL", "CRITICAL", "WARN":
		return true
	default:
		return false
	}
}

func severityRank(sev string) int {
	switch sev {
	case "FATAL", "CRITICAL":
		return 4
	case "ERROR":
		return 3
	case "WARN", "WARNING":
		return 2
	case "INFO":
		return 1
	default:
		return 0
	}
}

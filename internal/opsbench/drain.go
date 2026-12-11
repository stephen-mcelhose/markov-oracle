package opsbench

import (
	"fmt"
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

// DrainCluster summarizes a log-template cluster mined by stephen-mcelhose/drain-go.
type DrainCluster struct {
	ClusterID  string    `json:"cluster_id"`
	URN        string    `json:"urn"`
	Template   string    `json:"template"`
	Count      int       `json:"count"`
	ErrorCount int       `json:"error_count"`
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

// DefaultDrainConfig returns a drain.Config with standard operational masks
// (ISO timestamps, UUIDs, IPv4 addresses, hex tokens, and key=value durations).
func DefaultDrainConfig() drain.Config {
	return drain.Config{
		LeadingTokens:       2,
		SimilarityThreshold: 0.5,
		MaxChildren:         100,
		Masks: []drain.Mask{
			{Name: "TIMESTAMP", Pattern: `\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?Z?`},
			{Name: "UUID", Pattern: `\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`},
			{Name: "IP", Pattern: `\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b`},
			{Name: "HEX", Pattern: `\b0x[0-9a-fA-F]+\b`},
		},
	}
}

type clusterMeta struct {
	errorCount int
	firstSeen  time.Time
	lastSeen   time.Time
	sampleMsg  string
	traceSet   map[string]bool
}

// DrainLogClassifier wraps github.com/stephen-mcelhose/drain-go to self-classify
// service log batches into canonical urn:ops:template:drain_* clusters with
// time-range metadata and trace correlation.
type DrainLogClassifier struct {
	parser *drain.Parser
	meta   map[int]*clusterMeta
}

// NewDrainLogClassifier initializes a DrainLogClassifier backed by drain-go.
func NewDrainLogClassifier(cfg drain.Config) (*DrainLogClassifier, error) {
	p, err := drain.New(cfg)
	if err != nil {
		return nil, fmt.Errorf("init drain-go parser: %w", err)
	}
	return &DrainLogClassifier{
		parser: p,
		meta:   make(map[int]*clusterMeta),
	}, nil
}

// Ingest trains the underlying drain-go parser on entry.Message and tracks
// error counts, timestamps, and correlated trace IDs per cluster.
func (c *DrainLogClassifier) Ingest(entry LogEntry) drain.Result {
	res := c.parser.Train(entry.Message)
	m, ok := c.meta[res.ClusterID]
	if !ok {
		m = &clusterMeta{
			firstSeen: entry.Timestamp,
			lastSeen:  entry.Timestamp,
			sampleMsg: entry.Message,
			traceSet:  make(map[string]bool),
		}
		c.meta[res.ClusterID] = m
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

// Clusters returns all mined drain-go clusters sorted by ErrorCount DESC, Count DESC.
func (c *DrainLogClassifier) Clusters() []DrainCluster {
	raw := c.parser.Clusters()
	out := make([]DrainCluster, 0, len(raw))
	for _, cl := range raw {
		cid := fmt.Sprintf("drain_%03d", cl.ID)
		dc := DrainCluster{
			ClusterID: cid,
			URN:       "urn:ops:template:" + cid,
			Template:  strings.Join(cl.Template, " "),
			Count:     cl.Size,
		}
		if m, ok := c.meta[cl.ID]; ok {
			dc.ErrorCount = m.errorCount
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

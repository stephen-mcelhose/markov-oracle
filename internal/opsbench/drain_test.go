package opsbench

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDrainLogClassifier_GrainFeatures(t *testing.T) {
	t0 := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)

	type testCase struct {
		name         string
		opts         GrainOptions
		entries      []LogEntry
		wantClusters int
		wantTopTmpl  string
		wantTopSev   string
		wantTopErrs  int
	}

	testCases := []testCase{
		{
			name: "MUST apply grain named masks (uuid, ip, gcs, ksuid, custom NAME=REGEX)",
			opts: GrainOptions{
				SimThreshold: 0.4,
				Depth:        3,
				Masks:        []string{"uuid", "ip", "gcs", "ksuid", "TXNID=tx_[0-9]+"},
			},
			entries: []LogEntry{
				{Timestamp: t0, Level: "ERROR", TraceID: "tr-1", Message: "failed reading gs://bucket-a/file1.parquet from 10.0.1.14:5432 req=550e8400-e29b-41d4-a716-446655440000 id=tx_9912"},
				{Timestamp: t0.Add(time.Minute), Level: "ERROR", TraceID: "tr-2", Message: "failed reading gs://bucket-b/file2.parquet from 10.0.1.29:5432 req=660e8400-e29b-41d4-a716-446655440099 id=tx_4410"},
				{Timestamp: t0.Add(2 * time.Minute), Level: "INFO", Message: "healthcheck ok"},
			},
			wantClusters: 2,
			wantTopTmpl:  "failed reading <GCS> from <IP> req=<UUID> id=<TXNID>",
			wantTopSev:   "ERROR",
			wantTopErrs:  2,
		},
		{
			name: "MUST filter clusters below MinCount and truncate long templates",
			opts: GrainOptions{
				SimThreshold: 0.4,
				Depth:        3,
				Masks:        []string{"uuid"},
				MinCount:     2,
				Truncate:     20,
			},
			entries: []LogEntry{
				{Timestamp: t0, Level: "ERROR", Message: "upstream gateway connection reset permanently"},
				{Timestamp: t0.Add(time.Second), Level: "ERROR", Message: "upstream gateway connection reset permanently"},
				{Timestamp: t0.Add(2 * time.Second), Level: "INFO", Message: "one-off info message"},
			},
			wantClusters: 1,
			wantTopTmpl:  "upstream gateway ...",
			wantTopSev:   "ERROR",
			wantTopErrs:  2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			clf, err := NewDrainLogClassifier(tc.opts)
			require.NoError(t, err)
			for _, e := range tc.entries {
				clf.Ingest(e)
			}
			got := clf.Clusters()
			require.Len(t, got, tc.wantClusters)
			require.Equal(t, tc.wantTopErrs, got[0].ErrorCount)
			require.Equal(t, tc.wantTopSev, got[0].Severity)
			require.Equal(t, tc.wantTopTmpl, got[0].Template)
			require.Contains(t, got[0].URN, "urn:ops:template:drain_")
		})
	}
}

func TestDrainLogClassifier_StatePersistenceAndNovelty(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "ops.state")
	opts := DefaultGrainOptions()
	opts.StateFile = statePath

	// Run 1: baseline healthy logs saved to state file
	clf1, err := NewDrainLogClassifier(opts)
	require.NoError(t, err)
	clf1.Ingest(LogEntry{Level: "INFO", Message: "healthcheck ok status=200"})
	clf1.Ingest(LogEntry{Level: "INFO", Message: "healthcheck ok status=200"})
	require.NoError(t, clf1.SaveState())

	// Inspect persisted state file (grain inspect equivalent)
	summary, err := InspectStateFile(statePath)
	require.NoError(t, err)
	require.Equal(t, 1, summary.ClusterCount)

	// Run 2: reload prior state, ingest an incident error -> MUST flag as Novel
	clf2, err := NewDrainLogClassifier(opts)
	require.NoError(t, err)
	clf2.Ingest(LogEntry{Level: "INFO", Message: "healthcheck ok status=200"})
	clf2.Ingest(LogEntry{Level: "ERROR", Message: "db pool exhausted on 10.0.4.12:5432"})

	clusters := clf2.Clusters()
	require.Len(t, clusters, 2)
	require.Equal(t, "ERROR", clusters[0].Severity)
	require.True(t, clusters[0].Novel, "new error template after loading baseline state must be flagged Novel")
	require.False(t, clusters[1].Novel, "previously learned healthy template must not be flagged Novel")
}

func TestBucketLogsByTime(t *testing.T) {
	t0 := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)

	type testCase struct {
		name           string
		entries        []LogEntry
		bucketSize     time.Duration
		wantNumBuckets int
		wantSpikeIdx   int
	}

	testCases := []testCase{
		{
			name: "MUST flag error spike bucket over time range",
			entries: []LogEntry{
				{Timestamp: t0, Level: "INFO", Message: "ok"},
				{Timestamp: t0.Add(10 * time.Second), Level: "INFO", Message: "ok"},
				{Timestamp: t0.Add(2 * time.Minute), Level: "ERROR", Message: "503 upstream"},
				{Timestamp: t0.Add(2*time.Minute + 15*time.Second), Level: "ERROR", Message: "503 upstream"},
				{Timestamp: t0.Add(2*time.Minute + 30*time.Second), Level: "INFO", Message: "ok"},
			},
			bucketSize:     time.Minute,
			wantNumBuckets: 3,
			wantSpikeIdx:   2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := BucketLogsByTime(tc.entries, tc.bucketSize)
			require.Len(t, got, tc.wantNumBuckets)
			require.False(t, got[0].IsSpike)
			require.True(t, got[tc.wantSpikeIdx].IsSpike)
			require.Greater(t, got[tc.wantSpikeIdx].ErrorRate, 0.5)
		})
	}
}

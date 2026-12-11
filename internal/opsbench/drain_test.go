package opsbench

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDrainMiner(t *testing.T) {
	t0 := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)

	type testCase struct {
		name         string
		entries      []LogEntry
		wantClusters int
		wantTopTmpl  string
		wantTopErrs  int
	}

	testCases := []testCase{
		{
			name: "MUST cluster variable UUIDs, IPs, and durations into a single drain-go template",
			entries: []LogEntry{
				{Timestamp: t0, Level: "ERROR", TraceID: "tr-1", Message: "db pool exhausted on 10.0.1.14:5432 req=550e8400-e29b-41d4-a716-446655440000 wait=5012ms"},
				{Timestamp: t0.Add(time.Minute), Level: "ERROR", TraceID: "tr-2", Message: "db pool exhausted on 10.0.1.29:5432 req=660e8400-e29b-41d4-a716-446655440099 wait=5230ms"},
				{Timestamp: t0.Add(2 * time.Minute), Level: "INFO", Message: "healthcheck ok status=200"},
			},
			wantClusters: 2,
			wantTopTmpl:  "db pool exhausted on <IP> req=<UUID> <*>",
			wantTopErrs:  2,
		},
		{
			name: "MUST separate distinct failure signatures into separate clusters",
			entries: []LogEntry{
				{Timestamp: t0, Level: "ERROR", Message: "tls handshake timeout connecting to auth-svc"},
				{Timestamp: t0.Add(time.Second), Level: "ERROR", Message: "redis cache miss rate exceeded threshold=95%"},
			},
			wantClusters: 2,
			wantTopErrs:  1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			miner, err := NewDrainLogClassifier(DefaultDrainConfig())
			require.NoError(t, err)
			for _, e := range tc.entries {
				miner.Ingest(e)
			}
			got := miner.Clusters()
			require.Len(t, got, tc.wantClusters)
			require.Equal(t, tc.wantTopErrs, got[0].ErrorCount)
			if tc.wantTopTmpl != "" {
				require.Equal(t, tc.wantTopTmpl, got[0].Template)
			}
			require.Contains(t, got[0].URN, "urn:ops:template:drain_")
		})
	}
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

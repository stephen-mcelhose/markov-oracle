package graph

import (
	"os"
	"path/filepath"
	"testing"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stretchr/testify/require"
)

func TestApplySkillBenchSchema(t *testing.T) {
	type testCase struct {
		name string

		useNilConn bool
		wantErr    bool
	}

	testCases := []testCase{
		{
			name:       "MUST reject nil connection",
			useNilConn: true,
			wantErr:    true,
		},
		{
			name:       "MUST apply SkillBench schema idempotently across repeated calls",
			useNilConn: false,
			wantErr:    false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.useNilConn {
				err := ApplySkillBenchSchema(nil)
				require.ErrorIs(t, err, ErrInvalidInput)
				return
			}

			dbPath := filepath.Join(t.TempDir(), "skillbench.rl")
			db, err := relate.Open(dbPath)
			require.NoError(t, err)
			defer db.Close()

			conn, err := db.Connect()
			require.NoError(t, err)
			defer conn.Close()

			require.NoError(t, ApplySkillBenchSchema(conn))
			require.NoError(t, ApplySkillBenchSchema(conn))
		})
	}
}

func TestIngestSkillBenchTaxonomyAndSkills(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "skillbench.rl")
	db, err := relate.Open(dbPath)
	require.NoError(t, err)
	defer db.Close()

	csvPath := filepath.Join(tmp, "task-taxonomy.csv")
	csvContent := "task,difficulty,category,subcategory,task_type,skill_type\n" +
		"3d-scan-calc,hard,industrial-physical-systems,3d-printing-mass-calculation,\"calculation, extraction\",file-format-knowledge\n" +
		"travel-planning,medium,mathematics-or-formal-reasoning,calendar-scheduling,\"planning, search\",domain-procedure\n"
	require.NoError(t, os.WriteFile(csvPath, []byte(csvContent), 0o644))

	skillDir := filepath.Join(tmp, "generated-skills", "3d-scan-calc", "aip-from-curated", "mesh-analysis")
	require.NoError(t, os.MkdirAll(skillDir, 0o755))
	skillMD := "---\n" +
		"name: mesh-analysis\n" +
		"description: \"Analyzes binary STL meshes.\"\n" +
		"---\n\n" +
		"```yaml\n" +
		"purpose: Analyze STL volume and material ID.\n" +
		"steps:\n" +
		"  - name: analyze-mesh\n" +
		"    description: Parse STL with MeshAnalyzer.\n" +
		"    script: scripts/mesh_tool.py\n" +
		"    outputs:\n" +
		"      - name: main_part_volume\n" +
		"      - name: main_part_material_id\n" +
		"  - name: lookup-density\n" +
		"    description: Look up density by material ID.\n" +
		"    inputs:\n" +
		"      - name: main_part_material_id\n" +
		"    outputs:\n" +
		"      - name: density\n" +
		"  - name: compute-mass\n" +
		"    description: Multiply volume by density.\n" +
		"    depends_on:\n" +
		"      - analyze-mesh\n" +
		"    inputs:\n" +
		"      - name: main_part_volume\n" +
		"      - name: density\n" +
		"```\n"
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o644))

	taskCount, err := IngestSkillBenchTaxonomy(db, csvPath)
	require.NoError(t, err)
	require.Equal(t, 2, taskCount)

	skillStats, err := IngestSkillBenchSkills(db, filepath.Join(tmp, "generated-skills"))
	require.NoError(t, err)
	require.Equal(t, 1, skillStats.Skills)
	require.Equal(t, 3, skillStats.Steps)
	// lookup-density -> analyze-mesh (via main_part_material_id)
	// compute-mass -> analyze-mesh (explicit + main_part_volume, deduplicated) & lookup-density (via density)
	require.Equal(t, 3, skillStats.DependencyEdges)

	conn, err := db.Connect()
	require.NoError(t, err)
	defer conn.Close()

	assertCypherCount(t, conn, "MATCH (t:Task) RETURN count(t)", 2)
	assertCypherCount(t, conn, "MATCH (s:Skill) RETURN count(s)", 1)
	assertCypherCount(t, conn, "MATCH (st:SkillStep) RETURN count(st)", 3)
	assertCypherCount(t, conn, "MATCH (:Task)-[:USES_SKILL]->(:Skill) RETURN count(*)", 1)
	assertCypherCount(t, conn, "MATCH (:Skill)-[:HAS_STEP]->(:SkillStep) RETURN count(*)", 3)
	assertCypherCount(t, conn, "MATCH (:SkillStep)-[:DEPENDS_ON]->(:SkillStep) RETURN count(*)", 3)
}

func TestIngestSkillBenchRun_PilotFixtureRoundTrip(t *testing.T) {
	fixtureRoot := filepath.Join("..", "provenance", "testdata", "skillbench", "cells")
	trials, err := provenance.LoadSkillBenchRun(fixtureRoot, provenance.DefaultSkillBenchParseOptions())
	require.NoError(t, err)
	require.Len(t, trials, 3)

	dbPath := filepath.Join(t.TempDir(), "skillbench.rl")
	db, err := relate.Open(dbPath)
	require.NoError(t, err)
	defer db.Close()

	stats, err := IngestSkillBenchRun(db, trials)
	require.NoError(t, err)
	require.Equal(t, 3, stats.Sessions)
	require.Equal(t, 23, stats.ToolCalls)
	require.Positive(t, stats.TouchedEdges)

	// Verify exact graph counts and zero dropped [:TOUCHED] edges.
	conn, err := db.Connect()
	require.NoError(t, err)
	defer conn.Close()

	assertCypherCount(t, conn, "MATCH (s:Session {app: 'skillbench'}) RETURN count(s)", 3)
	assertCypherCount(t, conn, "MATCH (:Session {app: 'skillbench'})-[:EVALUATES]->(:Task) RETURN count(*)", 3)
	assertCypherCount(t, conn, "MATCH (:Session {app: 'skillbench'})-[:HAS_CALL]->(c:ToolCall) RETURN count(c)", 23)
	assertCypherCount(t, conn, "MATCH (:ToolCall)-[:TOUCHED]->(n) RETURN count(*)", int64(stats.TouchedEdges))
	assertCypherCount(t, conn, "MATCH (sk:Skill {id: 'urn:skillbench:skill:mesh-analysis'}) RETURN count(sk)", 1)

	// Verify lossless round-trip via LoadSkillBenchTrials.
	loaded, err := LoadSkillBenchTrials(db)
	require.NoError(t, err)
	require.Len(t, loaded, 3)

	byMode := make(map[string]provenance.SkillBenchTrial, len(loaded))
	for _, tr := range loaded {
		byMode[tr.Mode] = tr
	}
	require.True(t, byMode["human-curated"].Trajectory.Success)
	require.NotNil(t, byMode["human-curated"].Reward)
	require.InDelta(t, 1.0, *byMode["human-curated"].Reward, 1e-9)
	require.Len(t, byMode["human-curated"].Trajectory.Calls, 14)

	require.False(t, byMode["noskill"].Trajectory.Success)
	require.Nil(t, byMode["noskill"].Reward)
	require.Len(t, byMode["noskill"].Trajectory.Calls, 4)

	require.False(t, byMode["aip-from-curated"].Trajectory.Success)
	require.Len(t, byMode["aip-from-curated"].Trajectory.Calls, 5)

	// Verify backwards compatibility with generic graph.LoadTrajectories.
	genericTrajs, err := LoadTrajectories(db)
	require.NoError(t, err)
	require.Len(t, genericTrajs, 3)
}

func assertCypherCount(t *testing.T, conn *relate.Connection, query string, want int64) {
	t.Helper()
	res, err := conn.Query(query)
	require.NoError(t, err, "query=%s", query)
	require.NotEmpty(t, res.Rows, "query=%s returned no rows", query)
	require.Equal(t, want, asInt64(res.Rows[0][0]), "query=%s", query)
}

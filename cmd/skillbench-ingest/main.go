package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
)

const (
	defaultSkillBenchDB = "experiments/skillbench-log-analysis/data/skillbench.rl"
	skillBenchGoalState = "terminal:pass"
)

type ingestSummary struct {
	JobsDir         string                                     `json:"jobs_dir"`
	DBPath          string                                     `json:"db_path"`
	DryRun          bool                                       `json:"dry_run"`
	SoftErrors      bool                                       `json:"soft_errors"`
	TasksIngested   int                                        `json:"tasks_ingested,omitempty"`
	SkillsIngested  *graph.SkillBenchSkillStats                `json:"skills_ingested,omitempty"`
	TrialsIngested  *graph.SkillBenchIngestStats               `json:"trials_ingested,omitempty"`
	TrialsParsed    int                                        `json:"trials_parsed"`
	TotalToolCalls  int                                        `json:"total_tool_calls"`
	SoftErrorCalls  int                                        `json:"soft_error_calls"`
	OverallReport   *selfimprove.OptimizationReport            `json:"overall_report,omitempty"`
	PerModeReports  map[string]*selfimprove.OptimizationReport `json:"per_mode_reports,omitempty"`
	ModeTrialCounts map[string]int                             `json:"mode_trial_counts,omitempty"`
	BackboneOverall *selfimprove.BackboneReport                `json:"backbone_overall,omitempty"`
	BackboneByTask  map[string]*selfimprove.BackboneReport     `json:"backbone_by_task,omitempty"`
	BackboneByMode  map[string]*selfimprove.BackboneReport     `json:"backbone_by_mode,omitempty"`
	HubOnlyURNs     bool                                       `json:"hub_only_urns,omitempty"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "skillbench-ingest: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("skillbench-ingest", flag.ContinueOnError)
	jobsDir := fs.String("jobs", "", "path to captured SkillBench cells/ or jobs/ directory (required)")
	taxonomyCSV := fs.String("taxonomy", "", "optional path to aip-skillbench/task-taxonomy.csv")
	skillsDir := fs.String("skills", "", "optional path to aip-skillbench/generated-skills/")
	dbPath := fs.String("db", defaultSkillBenchDB, "path to isolated RelateDB file")
	jsonlOut := fs.String("jsonl", "", "optional path to export normalized provenance.jsonl")
	outPath := fs.String("out", "", "optional path to write JSON analysis summary")
	softErrors := fs.Bool("soft-errors", true, "detect hidden bash/Python soft errors in run_shell_command output")
	minTraj := fs.Int("min-trajectories", selfimprove.MinTrajectoriesThreshold, "minimum trajectories before emitting graph mutations")
	dryRun := fs.Bool("dry-run", false, "parse and analyze without writing to RelateDB or JSONL")
	backbone := fs.Bool("backbone", false, "compute Schur trace-chain backbone-spoke decomposition (reduce.Trace + spoke dwell time)")
	hubOnly := fs.Bool("hub-only", false, "restrict MFPTDelta entity shortcuts to durable urn:skillbench:skill:* hubs")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `skillbench-ingest — Ingest captured aip-skillbench logs into an isolated RelateDB and run Markov MFPT analysis.

Usage:
  go run ./cmd/skillbench-ingest --jobs <dir> [options]

Example:
  go run ./cmd/skillbench-ingest \
    --jobs ../aip-skillbench/runs/pilot-3d-scan-calc/cells \
    --taxonomy ../aip-skillbench/task-taxonomy.csv \
    --skills ../aip-skillbench/generated-skills \
    --db experiments/skillbench-log-analysis/data/skillbench.rl

Flags:
`)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*jobsDir) == "" {
		fs.Usage()
		return fmt.Errorf("--jobs is required")
	}

	trials, err := provenance.LoadSkillBenchRun(*jobsDir, provenance.SkillBenchParseOptions{
		DetectSoftErrors: *softErrors,
	})
	if err != nil {
		return fmt.Errorf("load skillbench run: %w", err)
	}

	summary := ingestSummary{
		JobsDir:         *jobsDir,
		DBPath:          *dbPath,
		DryRun:          *dryRun,
		SoftErrors:      *softErrors,
		TrialsParsed:    len(trials),
		ModeTrialCounts: make(map[string]int),
	}
	for _, tr := range trials {
		summary.TotalToolCalls += len(tr.Trajectory.Calls)
		summary.SoftErrorCalls += tr.SoftErrorCalls
		summary.ModeTrialCounts[tr.Mode]++
	}

	if !*dryRun {
		if err := persistToRelateAndJSONL(*dbPath, *taxonomyCSV, *skillsDir, *jsonlOut, trials, &summary); err != nil {
			return err
		}
	}

	opts := selfimprove.DefaultAnalyzeOptions()
	opts.TargetState = skillBenchGoalState
	opts.MinTrajectories = *minTraj
	opts.URNPattern = selfimprove.SkillBenchURNPattern
	if *hubOnly {
		opts.URNPattern = selfimprove.SkillBenchDurableHubURNPattern
		summary.HubOnlyURNs = true
	}
	if *backbone {
		opts.EnableBackboneHeuristic = true
	}

	overall, perMode, err := analyzeTrials(trials, opts)
	if err != nil {
		return err
	}
	summary.OverallReport = overall
	summary.PerModeReports = perMode

	if *backbone {
		if err := populateBackboneReports(trials, &summary); err != nil {
			return err
		}
	}

	if err := emitSummary(summary, *outPath); err != nil {
		return err
	}
	return nil
}

func persistToRelateAndJSONL(
	dbPath, taxonomyCSV, skillsDir, jsonlOut string,
	trials []provenance.SkillBenchTrial,
	summary *ingestSummary,
) error {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return fmt.Errorf("mkdir for db %q: %w", dbPath, err)
	}
	db, err := relate.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open relate db %q: %w", dbPath, err)
	}
	defer db.Close()

	if strings.TrimSpace(taxonomyCSV) != "" {
		n, err := graph.IngestSkillBenchTaxonomy(db, taxonomyCSV)
		if err != nil {
			return fmt.Errorf("ingest taxonomy: %w", err)
		}
		summary.TasksIngested = n
	}

	if strings.TrimSpace(skillsDir) != "" {
		st, err := graph.IngestSkillBenchSkills(db, skillsDir)
		if err != nil {
			return fmt.Errorf("ingest skills: %w", err)
		}
		summary.SkillsIngested = &st
	}

	runStats, err := graph.IngestSkillBenchRun(db, trials)
	if err != nil {
		return fmt.Errorf("ingest trials: %w", err)
	}
	summary.TrialsIngested = &runStats

	if strings.TrimSpace(jsonlOut) != "" {
		store, err := provenance.NewFileStore(jsonlOut, summary.TotalToolCalls+100)
		if err != nil {
			return fmt.Errorf("open jsonl %q: %w", jsonlOut, err)
		}
		for _, tr := range trials {
			for _, call := range tr.Trajectory.Calls {
				if err := store.RecordErr(call); err != nil {
					return fmt.Errorf("append jsonl %q: %w", jsonlOut, err)
				}
			}
		}
	}
	return nil
}

func analyzeTrials(
	trials []provenance.SkillBenchTrial,
	opts selfimprove.AnalyzeOptions,
) (*selfimprove.OptimizationReport, map[string]*selfimprove.OptimizationReport, error) {
	allTrajs := make([]provenance.SessionTrajectory, 0, len(trials))
	byMode := make(map[string][]provenance.SessionTrajectory)

	for _, tr := range trials {
		allTrajs = append(allTrajs, tr.Trajectory)
		byMode[tr.Mode] = append(byMode[tr.Mode], tr.Trajectory)
	}

	overall, err := selfimprove.AnalyzeTrajectoriesWithOptions(allTrajs, opts)
	if err != nil {
		return nil, nil, fmt.Errorf("analyze overall trajectories: %w", err)
	}

	modes := make([]string, 0, len(byMode))
	for m := range byMode {
		modes = append(modes, m)
	}
	sort.Strings(modes)

	perMode := make(map[string]*selfimprove.OptimizationReport, len(modes))
	for _, m := range modes {
		rep, err := selfimprove.AnalyzeTrajectoriesWithOptions(byMode[m], opts)
		if err != nil {
			return nil, nil, fmt.Errorf("analyze mode %q: %w", m, err)
		}
		perMode[m] = rep
	}
	return overall, perMode, nil
}

func emitSummary(summary ingestSummary, outPath string) error {
	raw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal summary: %w", err)
	}
	raw = append(raw, '\n')

	if strings.TrimSpace(outPath) != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("mkdir for out %q: %w", outPath, err)
		}
		if err := os.WriteFile(outPath, raw, 0o644); err != nil {
			return fmt.Errorf("write out %q: %w", outPath, err)
		}
	}

	fmt.Printf("SkillBench Ingest Summary (dry_run=%t, soft_errors=%t)\n", summary.DryRun, summary.SoftErrors)
	fmt.Printf("  DB: %s | Trials: %d | ToolCalls: %d | SoftErrors: %d\n",
		summary.DBPath, summary.TrialsParsed, summary.TotalToolCalls, summary.SoftErrorCalls)
	if summary.TasksIngested > 0 {
		fmt.Printf("  Taxonomy Tasks: %d\n", summary.TasksIngested)
	}
	if summary.SkillsIngested != nil {
		fmt.Printf("  AIP Skills: %d | Steps: %d | DependencyEdges: %d\n",
			summary.SkillsIngested.Skills, summary.SkillsIngested.Steps, summary.SkillsIngested.DependencyEdges)
	}
	if summary.TrialsIngested != nil {
		fmt.Printf("  RelateDB Written: sessions=%d calls=%d touched_edges=%d\n",
			summary.TrialsIngested.Sessions, summary.TrialsIngested.ToolCalls, summary.TrialsIngested.TouchedEdges)
	}
	if summary.OverallReport != nil {
		fmt.Printf("  Overall Markov: MFPT=%.3f steps | Entropy=%.4f bits | States=%d | Dominant=%s\n",
			summary.OverallReport.BaselineMFPT,
			summary.OverallReport.EntropyRateBits,
			len(summary.OverallReport.States),
			summary.OverallReport.DominantStrategy,
		)
	}

	modes := make([]string, 0, len(summary.PerModeReports))
	for m := range summary.PerModeReports {
		modes = append(modes, m)
	}
	sort.Strings(modes)
	for _, m := range modes {
		r := summary.PerModeReports[m]
		fmt.Printf("  Mode %-18s: n=%d | MFPT=%.3f | Entropy=%.4f bits | States=%d | Protected=%t\n",
			m, r.TrajectoryCount, r.BaselineMFPT, r.EntropyRateBits, len(r.States), r.PrematureOptProtected)
	}
	if summary.BackboneOverall != nil {
		fmt.Printf("  Backbone Overall       : FullMFPT=%.3f | TraceMFPT=%.3f | MeanSpokeDwell=%.2f | MaxRetention=%.3f | Trap=%t\n",
			summary.BackboneOverall.FullMFPT,
			summary.BackboneOverall.BackboneMFPT,
			summary.BackboneOverall.MeanSpokeDwell,
			summary.BackboneOverall.MaxSpokeRetention,
			summary.BackboneOverall.TrapDetected,
		)
		taskNames := make([]string, 0, len(summary.BackboneByTask))
		for t := range summary.BackboneByTask {
			taskNames = append(taskNames, t)
		}
		sort.Strings(taskNames)
		for _, t := range taskNames {
			b := summary.BackboneByTask[t]
			fmt.Printf("  Backbone Task %-24s: n=%d | MeanSpokeDwell=%.2f | MaxRet=%.3f | Trap=%t\n",
				t, b.TrajectoryCount, b.MeanSpokeDwell, b.MaxSpokeRetention, b.TrapDetected)
		}
	}
	return nil
}

func populateBackboneReports(trials []provenance.SkillBenchTrial, summary *ingestSummary) error {
	allTrajs := make([]provenance.SessionTrajectory, 0, len(trials))
	byTask := make(map[string][]provenance.SessionTrajectory)
	byMode := make(map[string][]provenance.SessionTrajectory)
	for _, tr := range trials {
		allTrajs = append(allTrajs, tr.Trajectory)
		byTask[tr.Task] = append(byTask[tr.Task], tr.Trajectory)
		byMode[tr.Mode] = append(byMode[tr.Mode], tr.Trajectory)
	}
	bbOverall, err := selfimprove.AnalyzeBackboneSpoke(allTrajs, nil)
	if err != nil {
		return fmt.Errorf("backbone overall: %w", err)
	}
	summary.BackboneOverall = bbOverall

	summary.BackboneByTask = make(map[string]*selfimprove.BackboneReport, len(byTask))
	for t, list := range byTask {
		rep, err := selfimprove.AnalyzeBackboneSpoke(list, nil)
		if err != nil {
			return fmt.Errorf("backbone task %q: %w", t, err)
		}
		summary.BackboneByTask[t] = rep
	}

	summary.BackboneByMode = make(map[string]*selfimprove.BackboneReport, len(byMode))
	for m, list := range byMode {
		rep, err := selfimprove.AnalyzeBackboneSpoke(list, nil)
		if err != nil {
			return fmt.Errorf("backbone mode %q: %w", m, err)
		}
		summary.BackboneByMode[m] = rep
	}
	return nil
}

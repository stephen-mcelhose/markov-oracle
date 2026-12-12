package hypotree

import "time"

// Domain identifies the scientific or engineering domain of an experiment track.
type Domain string

const (
	DomainLean4 Domain = "lean4"
	DomainCode  Domain = "code"
	DomainML    Domain = "ml"
	DomainEval  Domain = "eval"
)

// IsValid reports whether d is a supported experiment domain.
func (d Domain) IsValid() bool {
	switch d {
	case DomainLean4, DomainCode, DomainML, DomainEval:
		return true
	default:
		return false
	}
}

// Verdict records the Arbor merge-gate outcome for a hypothesis node.
type Verdict string

const (
	VerdictKeep   Verdict = "KEEP"
	VerdictPrune  Verdict = "PRUNE"
	VerdictBranch Verdict = "BRANCH"
)

// IsValid reports whether v is a supported node verdict.
func (v Verdict) IsValid() bool {
	switch v {
	case VerdictKeep, VerdictPrune, VerdictBranch:
		return true
	default:
		return false
	}
}

// InitRequest specifies parameters for scaffolding a new experiment track.
type InitRequest struct {
	BaseDir     string // parent directory for tracks (default: "experiments")
	Slug        string // experiment track name (e.g. "lean-rh-evolution")
	Domain      Domain // domain identifier (lean4, code, ml, eval)
	ParentTrack string // optional ancestor track path in the hypothesis tree
	OracleKind  string // oracle boundary type (docker, exec, http)
	OracleImage string // optional container image for docker oracles
	DryRun      bool   // preview planned files without writing to disk
	Force       bool   // allow writing into an existing track directory
}

// InitResult reports the track directory and files created (or planned in dry-run).
type InitResult struct {
	TrackDir     string   `json:"track_dir"`
	Slug         string   `json:"slug"`
	Domain       Domain   `json:"domain"`
	DryRun       bool     `json:"dry_run"`
	PlannedFiles []string `json:"planned_files"`
}

// PreRegisterSpec defines a single-knob hypothesis specification committed
// prior to executing paid LLM or compute workloads.
type PreRegisterSpec struct {
	ExpDir            string   // path to experiment track directory
	NodeID            string   // node identifier (e.g. "iter1", "scale2")
	Hypothesis        string   // declarative falsifiable hypothesis statement
	Knob              string   // single independent variable turned (key=val)
	HeldConstant      []string // controlled variables held strictly constant
	SuitePath         string   // optional declarative suite manifest path
	FalsificationExpr string   // explicit falsification predicate
	DryRun            bool     // return rendered markdown without writing
}

// PreRegisterResult reports the rendered spec path and markdown body.
type PreRegisterResult struct {
	SpecPath string `json:"spec_path"`
	NodeID   string `json:"node_id"`
	DryRun   bool   `json:"dry_run"`
	Content  string `json:"content,omitempty"`
}

// SuiteManifest is a domain-agnostic declarative benchmark suite (suites/*.json).
type SuiteManifest struct {
	SuiteName   string      `json:"suite_name"`
	Domain      Domain      `json:"domain"`
	OracleImage string      `json:"oracle_image,omitempty"`
	Items       []SuiteItem `json:"items"`
}

// SuiteItem defines a single stratified benchmark task and its baseline artifact.
type SuiteItem struct {
	ID           string `json:"id"`
	Split        string `json:"split"` // "train" or "heldout"
	Track        string `json:"track,omitempty"`
	Tier         string `json:"tier,omitempty"`
	Name         string `json:"name"`
	Signature    string `json:"signature,omitempty"`
	BaselineCode string `json:"baseline_code"`
	Hint         string `json:"hint,omitempty"`
}

// BaselineCheckReport summarizes the fail-closed ground-truth baseline gate.
type BaselineCheckReport struct {
	SuiteName    string            `json:"suite_name"`
	Domain       Domain            `json:"domain"`
	CheckerMode  string            `json:"checker_mode"` // "mvp_static_schema" or domain oracle name
	TotalItems   int               `json:"total_items"`
	TrainItems   int               `json:"train_items"`
	HeldOutItems int               `json:"heldout_items"`
	Passed       bool              `json:"passed"`
	Diagnostics  map[string]string `json:"diagnostics,omitempty"`
}

// DryRunRequest validates an experiment track before executing a run.
type DryRunRequest struct {
	ExpDir    string
	SpecPath  string
	SuitePath string
	DBPath    string
}

// DryRunReport reports pre-flight readiness with zero LLM or compute spend.
type DryRunReport struct {
	Status       string `json:"status"`
	ExpDir       string `json:"exp_dir"`
	SpecExists   bool   `json:"spec_exists"`
	SuiteValid   bool   `json:"suite_valid"`
	DBExists     bool   `json:"db_exists"`
	LLMCallsMade int    `json:"llm_calls_made"`
}

// RunRequest configures an isolated experiment execution.
type RunRequest struct {
	ExpDir   string
	SpecPath string
	Epochs   int
	CoWDB    bool
	DBPath   string
	OutPath  string
	DryRun   bool
}

// RunTelemetry is the canonical run artifact schema consumed by backpropagate,
// diff, and promote (wire-compatible with leanbench EvalReport JSON).
type RunTelemetry struct {
	Model         string            `json:"model"`
	Location      string            `json:"location,omitempty"`
	Timestamp     time.Time         `json:"timestamp"`
	Epochs        int               `json:"epochs"`
	MaxTurns      int               `json:"max_turns,omitempty"`
	StashedLemmas []StashedArtifact `json:"stashed_lemmas,omitempty"`
	Summaries     []ArmSplitSummary `json:"summaries"`
}

// StashedArtifact captures a reusable lemma, helper, or abstraction discovered during a run.
type StashedArtifact struct {
	Name         string `json:"name"`
	Signature    string `json:"signature,omitempty"`
	UsageExample string `json:"usage_example,omitempty"`
	Code         string `json:"code,omitempty"`
}

// ArmSplitSummary aggregates held-out or train metrics for one experimental arm.
type ArmSplitSummary struct {
	Arm                string     `json:"arm"`
	Split              string     `json:"split"`
	Trials             int        `json:"trials"`
	Passes             int        `json:"passes"`
	PassRate           float64    `json:"pass_rate"`
	MeanCompression    float64    `json:"mean_compression"`
	CompressionCI95    [2]float64 `json:"compression_ci95"`
	CrossTheoremReuse  float64    `json:"cross_theorem_reuse_rate"`
	MeanCalls          float64    `json:"mean_calls"`
	FullMFPT           float64    `json:"full_mfpt"`
	TraceMFPT          float64    `json:"trace_mfpt"`
	MeanSpokeDwell     float64    `json:"mean_spoke_dwell"`
	MaxRetention       float64    `json:"max_retention"`
	TotalLLMCalls      int        `json:"total_llm_calls"`
	StashedLemmasCount int        `json:"stashed_lemmas_count"`
}

// BackpropRequest records a completed run back into the experiment's hypothesis tree.
type BackpropRequest struct {
	ExpDir     string
	NodeID     string
	SpecFile   string
	Knob       string
	ResultPath string
	Verdict    Verdict
	Lesson     string
	DryRun     bool
}

// BackpropResult reports the generated ledger row and whether files were updated.
type BackpropResult struct {
	TreePath  string  `json:"tree_path"`
	LedgerRow string  `json:"ledger_row"`
	Verdict   Verdict `json:"verdict"`
	DryRun    bool    `json:"dry_run"`
	Updated   bool    `json:"updated"`
}

// DiffReport compares held-out adaptive performance between two run artifacts.
type DiffReport struct {
	RunAPath           string   `json:"run_a_path"`
	RunBPath           string   `json:"run_b_path"`
	Arm                string   `json:"arm"`
	Split              string   `json:"split"`
	PassRateDelta      float64  `json:"pass_rate_delta"`
	CompressionDelta   float64  `json:"compression_delta"`
	ReuseDelta         float64  `json:"reuse_delta"`
	FullMFPTDelta      float64  `json:"full_mfpt_delta"`
	MaxRetentionDelta  float64  `json:"max_retention_delta"`
	TotalLLMCallsDelta int      `json:"total_llm_calls_delta"`
	AddedArtifacts     []string `json:"added_artifacts,omitempty"`
	RemovedArtifacts   []string `json:"removed_artifacts,omitempty"`
}

// PromotionPlan describes the gated overlay promotion of verified stashed artifacts.
type PromotionPlan struct {
	ResultPath    string            `json:"result_path"`
	TargetPath    string            `json:"target_path"`
	DryRun        bool              `json:"dry_run"`
	GatePassed    bool              `json:"gate_passed"`
	GateReason    string            `json:"gate_reason"`
	ArtifactCount int               `json:"artifact_count"`
	Artifacts     []StashedArtifact `json:"artifacts"`
	PromotedFiles []string          `json:"promoted_files,omitempty"`
}

package hypotree

import "context"

// BaselineChecker is an EXTENSION POINT for domain-specific ground-truth
// baseline verification (e.g., Lean 4 Docker kernel oracle, `go test -race`,
// or ML incident evaluator).
//
// MVP ships StaticSuiteChecker, which validates declarative suite schema,
// balanced Train/Held-Out splits, and non-empty baseline artifacts.
type BaselineChecker interface {
	CheckBaselines(ctx context.Context, manifest SuiteManifest) (BaselineCheckReport, error)
}

// ExperimentRunner is an EXTENSION POINT for plugging domain-specific
// execution engines (e.g., LeanBenchRunner, OpsBenchRunner, HTTPExecutor) into
// `hypo-tree exp run`.
type ExperimentRunner interface {
	Run(ctx context.Context, req RunRequest) (RunTelemetry, error)
}

// OverlayPromoter is an EXTENSION POINT for promoting verified overlay
// artifacts from a winning run into a Golden Master RelateDB, Lean library,
// or upstream Git PR.
type OverlayPromoter interface {
	Promote(ctx context.Context, plan PromotionPlan) (PromotionPlan, error)
}

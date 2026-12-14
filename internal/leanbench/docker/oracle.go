package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/leanbench"
)

const (
	DefaultImage          = "markov-oracle/lean4-oracle:v4.37.0-rc1"
	DefaultCommandTimeout = 120 * time.Second
)

var reTacticLine = regexp.MustCompile(`^(?:·|\|)?\s*(rw|simp|simpa|exact|apply|refine|intro|intros|rcases|cases|obtain|have|let|calc|ring|linarith|nlinarith|omega|positivity|norm_num|aesop|fun_prop|measurability|continuity|ext|congr|induction|constructor|use|exists|push_neg|by_contra|by_cases|contradiction|trivial|rfl|change|convert|specialize|generalize|clear|subst|dsimp|unfold|field_simp|gcongr|filter_upwards|tendsto|grind)\b`)

// Runner abstracts command execution for deterministic unit testing.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout string, stderr string, err error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// Config controls the isolated Docker Lean 4 oracle container.
type Config struct {
	Image          string
	CorpusDir      string // optional read-only mount inside container at /corpus
	OleanVolume    string // optional read-only named Docker volume mounted at /workspace/rh:ro
	DefaultTimeout time.Duration
	Runner         Runner
}

// Oracle implements leanbench.LeanOracle by executing Lean 4 strictly inside
// an isolated, non-root Docker container with --network none and zero host
// credential/home mounts.
type Oracle struct {
	image          string
	corpusDir      string
	oleanVolume    string
	defaultTimeout time.Duration
	runner         Runner
}

// NewOracle validates configuration and returns a Docker-backed LeanOracle.
func NewOracle(cfg Config) (*Oracle, error) {
	img := strings.TrimSpace(cfg.Image)
	if img == "" {
		img = DefaultImage
	}
	timeout := cfg.DefaultTimeout
	if timeout <= 0 {
		timeout = DefaultCommandTimeout
	}
	r := cfg.Runner
	if r == nil {
		r = execRunner{}
	}
	return &Oracle{
		image:          img,
		corpusDir:      strings.TrimSpace(cfg.CorpusDir),
		oleanVolume:    strings.TrimSpace(cfg.OleanVolume),
		defaultTimeout: timeout,
		runner:         r,
	}, nil
}

// Preflight verifies that the Docker daemon is reachable (fail-closed: never
// falls back to host elan/lean/lake).
func (o *Oracle) Preflight(ctx context.Context) error {
	_, stderr, err := o.runner.Run(ctx, "docker", "info", "--format", "{{.ServerVersion}}")
	if err != nil {
		return fmt.Errorf("leanbench/docker: docker daemon unavailable (%w): %s", err, strings.TrimSpace(stderr))
	}
	return nil
}

// BuildImage builds the isolated non-root Lean 4 oracle image from dockerfilePath
// using an ephemeral build context (optionally injecting host SSL_CERT_FILE so
// outbound HTTPS works behind TLS-inspecting proxies without committing certs).
func (o *Oracle) BuildImage(ctx context.Context, _ string, dockerfilePath string, withMathlib bool) (string, error) {
	dfBytes, err := os.ReadFile(dockerfilePath)
	if err != nil {
		return "", fmt.Errorf("leanbench/docker: read dockerfile %q: %w", dockerfilePath, err)
	}
	tmpCtx, err := os.MkdirTemp("", "markov-lean-ctx-*")
	if err != nil {
		return "", fmt.Errorf("leanbench/docker: create build context: %w", err)
	}
	defer os.RemoveAll(tmpCtx)

	if err := os.WriteFile(filepath.Join(tmpCtx, "Dockerfile"), dfBytes, 0o644); err != nil {
		return "", err
	}
	var caBytes []byte
	if certPath := strings.TrimSpace(os.Getenv("SSL_CERT_FILE")); certPath != "" {
		if raw, readErr := os.ReadFile(certPath); readErr == nil {
			caBytes = raw
		}
	}
	if err := os.WriteFile(filepath.Join(tmpCtx, "extra-ca.crt"), caBytes, 0o644); err != nil {
		return "", err
	}

	args := []string{
		"build",
		"--load",
		"-t", o.image,
		"-f", filepath.Join(tmpCtx, "Dockerfile"),
	}
	if withMathlib {
		args = append(args, "--build-arg", "WITH_MATHLIB=true")
	}
	args = append(args, tmpCtx)
	stdout, stderr, err := o.runner.Run(ctx, "docker", args...)
	combined := strings.TrimSpace(stdout + "\n" + stderr)
	if err != nil {
		return combined, fmt.Errorf("leanbench/docker: build image %q: %w", o.image, err)
	}
	return combined, nil
}

type probeCheckJSON struct {
	TheoremName   string   `json:"theorem_name"`
	HasSorry      bool     `json:"has_sorry"`
	Axioms        []string `json:"axioms"`
	ExprSize      int      `json:"expr_size"`
	Heartbeats    int      `json:"heartbeats"`
	UsedConstants []string `json:"used_constants"`
}

// CheckProof runs lean inside an isolated --network none container on a
// temporary scratch file and parses exact kernel metrics.
func (o *Oracle) CheckProof(ctx context.Context, req leanbench.ProofCheckRequest) (leanbench.ProofCheckResult, error) {
	if strings.TrimSpace(req.TheoremName) == "" {
		return leanbench.ProofCheckResult{}, errors.New("leanbench/docker: theorem_name MUST be non-empty")
	}
	if strings.TrimSpace(req.CandidateCode) == "" {
		return leanbench.ProofCheckResult{}, errors.New("leanbench/docker: candidate_code MUST be non-empty")
	}

	scratchContent := BuildCheckScratchFile(req.Module, req.TheoremName, req.CandidateCode)
	stdout, stderr, elapsed, runErr := o.runLeanScratch(ctx, scratchContent, req.Timeout)
	combined := strings.TrimSpace(stdout + "\n" + stderr)

	// Always attempt to parse structured oracle payload if emitted.
	payload, hasPayload := leanbench.ExtractOracleJSON(stdout)
	if runErr != nil || !hasPayload {
		cleanDiag := StripProfilerTraceLines(combined)
		if cleanDiag == "" {
			cleanDiag = combined
		}
		return leanbench.ProofCheckResult{
			Verified:    false,
			Diagnostics: cleanDiag,
		}, nil
	}

	var parsed probeCheckJSON
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return leanbench.ProofCheckResult{
			Verified:    false,
			Diagnostics: fmt.Sprintf("invalid oracle json: %v\n%s", err, StripProfilerTraceLines(combined)),
		}, nil
	}

	stdAxioms := leanbench.IsStandardAxiomSet(parsed.Axioms)
	verified := !parsed.HasSorry && stdAxioms
	heartbeats := parsed.Heartbeats
	var rawHeartbeats int
	if declRaw, ok := ParseDeclarationHeartbeats(combined, req.TheoremName); ok {
		rawHeartbeats = declRaw
		heartbeats = declRaw / 1000
	}
	return leanbench.ProofCheckResult{
		Verified:           verified,
		HasSorry:           parsed.HasSorry,
		Axioms:             parsed.Axioms,
		StandardAxiomsOnly: stdAxioms,
		ExprSize:           parsed.ExprSize,
		Heartbeats:         heartbeats,
		RawHeartbeats:      rawHeartbeats,
		WallClockMs:        int(elapsed.Milliseconds()),
		UsedConstants:      parsed.UsedConstants,
		Diagnostics:        StripProfilerTraceLines(stderr),
	}, nil
}

// MeasureComplexity extracts kernel Expr.size, deterministic Lean 4 heartbeats,
// operational wall-clock time, and surface proof line / tactic counts.
func (o *Oracle) MeasureComplexity(ctx context.Context, req leanbench.ComplexityRequest) (leanbench.ComplexityResult, error) {
	if strings.TrimSpace(req.TheoremName) == "" {
		return leanbench.ComplexityResult{}, errors.New("leanbench/docker: theorem_name MUST be non-empty")
	}
	check, err := o.CheckProof(ctx, leanbench.ProofCheckRequest{
		Module:        req.Module,
		TheoremName:   req.TheoremName,
		CandidateCode: req.SourceCode,
		Timeout:       req.Timeout,
	})
	if err != nil {
		return leanbench.ComplexityResult{}, err
	}
	if !check.Verified && check.ExprSize == 0 {
		return leanbench.ComplexityResult{}, fmt.Errorf("leanbench/docker: measure failed: %s", check.Diagnostics)
	}
	proofLines, tactics := countSurfaceProofStats(req.SourceCode)
	return leanbench.ComplexityResult{
		TheoremName:   req.TheoremName,
		ExprSize:      check.ExprSize,
		Heartbeats:    check.Heartbeats,
		RawHeartbeats: check.RawHeartbeats,
		WallClockMs:   check.WallClockMs,
		TacticCount:   tactics,
		ProofLines:    proofLines,
	}, nil
}

// ExportModuleGraph extracts kernel-exact constant definitions and dependency
// sets for moduleName via Environment.constants inside the isolated container.
func (o *Oracle) ExportModuleGraph(ctx context.Context, moduleName string) (leanbench.KernelModuleGraph, error) {
	trimmed := strings.TrimSpace(moduleName)
	if trimmed == "" {
		return leanbench.KernelModuleGraph{}, errors.New("leanbench/docker: moduleName MUST be non-empty")
	}
	scratch := BuildModuleExportScratchFile(trimmed)
	stdout, stderr, _, runErr := o.runLeanScratch(ctx, scratch, o.defaultTimeout)
	if runErr != nil {
		combined := strings.TrimSpace(stdout + "\n" + stderr)
		return leanbench.KernelModuleGraph{}, fmt.Errorf("leanbench/docker: export module %q: %w (%s)", trimmed, runErr, combined)
	}
	payload, ok := leanbench.ExtractOracleJSON(stdout)
	if !ok {
		return leanbench.KernelModuleGraph{}, fmt.Errorf("leanbench/docker: missing oracle payload for %q", trimmed)
	}
	var out leanbench.KernelModuleGraph
	if err := json.Unmarshal(payload, &out); err != nil {
		return leanbench.KernelModuleGraph{}, fmt.Errorf("leanbench/docker: parse module export %q: %w", trimmed, err)
	}
	return out, nil
}

func (o *Oracle) runLeanScratch(ctx context.Context, scratchContent string, timeout time.Duration) (string, string, time.Duration, error) {
	if timeout <= 0 {
		timeout = o.defaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tmpDir, err := os.MkdirTemp("", "markov-lean-scratch-*")
	if err != nil {
		return "", "", 0, fmt.Errorf("leanbench/docker: create scratch dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// World-readable scratch file so non-root container user can read it.
	if err := os.Chmod(tmpDir, 0o755); err != nil {
		return "", "", 0, err
	}
	scratchPath := filepath.Join(tmpDir, "Check.lean")
	if err := os.WriteFile(scratchPath, []byte(scratchContent), 0o644); err != nil {
		return "", "", 0, fmt.Errorf("leanbench/docker: write scratch file: %w", err)
	}

	args := o.BuildDockerRunArgs(tmpDir)
	start := time.Now()
	stdout, stderr, runErr := o.runner.Run(runCtx, "docker", args...)
	return stdout, stderr, time.Since(start), runErr
}

// BuildDockerRunArgs constructs the hardened docker run invocation:
//   - --network none (zero egress during proof checking)
//   - --read-only root filesystem with bounded /tmp tmpfs
//   - --cap-drop ALL and --security-opt no-new-privileges
//   - ONLY the isolated scratch dir (ro) and optional corpus dir (ro) mounted —
//     NEVER host $HOME, .env, or ~/.config/gcloud.
func (o *Oracle) BuildDockerRunArgs(scratchDir string) []string {
	args := []string{
		"run", "--rm",
		"--network", "none",
		"--read-only",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges:true",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=256m",
		"--memory", "4g",
		"--cpus", "2",
		"-v", scratchDir + ":/scratch:ro",
	}
	if o.corpusDir != "" {
		args = append(args, "-v", o.corpusDir+":/corpus:ro")
	}
	if o.oleanVolume != "" {
		args = append(args, "-v", o.oleanVolume+":/workspace/rh:ro")
	}
	args = append(args,
		o.image,
		"sh", "-c",
		`if [ -s /workspace/rh/.lean_path ]; then export LEAN_PATH="$(cat /workspace/rh/.lean_path)"; elif [ -s /workspace/oracle/.lean_path ]; then export LEAN_PATH="$(cat /workspace/oracle/.lean_path)"; fi; exec lean --tstack=400000 /scratch/Check.lean`,
	)
	return args
}

func countSurfaceProofStats(src string) (proofLines int, tactics int) {
	body := src
	if idx := strings.Index(src, ":="); idx >= 0 {
		body = src[idx+2:]
	}
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		proofLines++
		if reTacticLine.MatchString(trimmed) {
			tactics++
		}
	}
	return proofLines, tactics
}

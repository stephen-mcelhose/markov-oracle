package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
)

const (
	// DefaultTimeout bounds sandbox execution when Config.Timeout <= 0.
	DefaultTimeout = 20 * time.Second
	// DefaultMaxOutputBytes caps stdout/stderr capture when Config.MaxOutputBytes <= 0.
	DefaultMaxOutputBytes = 64 * 1024

	defaultGoVersion    = "1.27.3"
	defaultGonumVersion = "v0.17.0"
)

// Config configures sandbox execution against a local checkout of markov.
type Config struct {
	MarkovDir      string
	Timeout        time.Duration
	MaxOutputBytes int
}

// RunRequest carries Go source code and verification metadata for one sandbox run.
type RunRequest struct {
	Code              string   `json:"code"`
	AntiTerms         []string `json:"anti_terms,omitempty"`
	ClaimedInvariants []string `json:"claimed_invariants,omitempty"`
}

// RunResult summarizes compilation, execution, linting, and numerical verification.
type RunResult struct {
	ExitCode       int                       `json:"exit_code"`
	Stdout         string                    `json:"stdout"`
	Stderr         string                    `json:"stderr"`
	Truncated      bool                      `json:"truncated"`
	Duration       time.Duration             `json:"duration"`
	RuleViolations []RuleViolation           `json:"rule_violations,omitempty"`
	Witness        *verify.WitnessPayload    `json:"witness,omitempty"`
	Verdicts       []verify.InvariantVerdict `json:"verdicts,omitempty"`
	Verified       bool                      `json:"verified"`
}

// Runner executes allowlisted Go snippets in an isolated temporary module.
type Runner struct {
	cfg Config
}

// NewRunner creates a Runner with defaults applied and MarkovDir resolved to an absolute path.
func NewRunner(cfg Config) (*Runner, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.MaxOutputBytes <= 0 {
		cfg.MaxOutputBytes = DefaultMaxOutputBytes
	}
	if cfg.MarkovDir != "" {
		abs, err := filepath.Abs(cfg.MarkovDir)
		if err != nil {
			return nil, fmt.Errorf("resolve markov dir: %w", err)
		}
		cfg.MarkovDir = abs
	}
	return &Runner{cfg: cfg}, nil
}

// Run validates imports, lints Go source, executes the snippet in an ephemeral module,
// extracts any numerical witness, and evaluates claimed invariants.
func (r *Runner) Run(ctx context.Context, req RunRequest) (*RunResult, error) {
	if err := ValidateImports(req.Code); err != nil {
		return nil, err
	}
	violations, err := LintSource(req.Code, req.AntiTerms)
	if err != nil {
		return nil, err
	}
	if r.cfg.MarkovDir == "" {
		return nil, errors.New("sandbox runner requires non-empty Config.MarkovDir")
	}

	tmpDir, err := os.MkdirTemp("", "markov-sandbox-*")
	if err != nil {
		return nil, fmt.Errorf("create sandbox dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	hasGoSum, err := r.populateWorkspace(tmpDir, req.Code)
	if err != nil {
		return nil, err
	}

	res, err := r.execGoRun(ctx, tmpDir, hasGoSum, violations)
	if err != nil {
		return res, err
	}
	if err := evaluateOutput(req, res); err != nil {
		return res, err
	}
	return res, nil
}

func (r *Runner) execGoRun(ctx context.Context, tmpDir string, hasGoSum bool, violations []RuleViolation) (*RunResult, error) {
	runCtx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	defer cancel()

	modFlag := "-mod=mod"
	if hasGoSum {
		modFlag = "-mod=readonly"
	}
	cmd := exec.CommandContext(runCtx, "go", "run", modFlag, ".")
	cmd.Dir = tmpDir
	cmd.Env = minimalEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 500 * time.Millisecond

	stdoutBuf := newLimitedBuffer(r.cfg.MaxOutputBytes)
	stderrBuf := newLimitedBuffer(r.cfg.MaxOutputBytes)
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	start := time.Now()
	runErr := cmd.Run()
	res := &RunResult{
		Stdout:         stdoutBuf.String(),
		Stderr:         stderrBuf.String(),
		Truncated:      stdoutBuf.truncated || stderrBuf.truncated,
		Duration:       time.Since(start),
		RuleViolations: violations,
	}

	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		res.ExitCode = -1
		return res, fmt.Errorf("%w: exceeded %s", ErrTimeout, r.cfg.Timeout)
	}
	if runCtx.Err() != nil {
		res.ExitCode = -1
		return res, runCtx.Err()
	}
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
			return res, fmt.Errorf("execute sandbox: %w", runErr)
		}
	}
	return res, nil
}

func evaluateOutput(req RunRequest, res *RunResult) error {
	witness, found, witnessErr := verify.ExtractWitness(res.Stdout)
	if found && witnessErr != nil {
		return witnessErr
	}
	res.Witness = witness

	claimed := mergeClaimedInvariants(req.ClaimedInvariants, witness)
	if len(claimed) > 0 {
		res.Verdicts = verify.Evaluate(claimed, witness)
	}
	res.Verified = computeVerified(res.ExitCode, res.RuleViolations, claimed, res.Verdicts)
	return nil
}

func (r *Runner) populateWorkspace(tmpDir, code string) (bool, error) {
	goVer, gonumVer := detectMarkovModuleVersions(r.cfg.MarkovDir)
	goMod := fmt.Sprintf(
		"module markov_sandbox\n\ngo %s\n\nrequire (\n\tgithub.com/stephen-mcelhose/markov v0.0.0\n\tgonum.org/v1/gonum %s\n)\n\nreplace github.com/stephen-mcelhose/markov => %s\n",
		goVer,
		gonumVer,
		strconv.Quote(r.cfg.MarkovDir),
	)
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o600); err != nil {
		return false, fmt.Errorf("write sandbox go.mod: %w", err)
	}

	hasGoSum := false
	sumBytes, err := os.ReadFile(filepath.Join(r.cfg.MarkovDir, "go.sum"))
	if err == nil {
		if err := os.WriteFile(filepath.Join(tmpDir, "go.sum"), sumBytes, 0o600); err != nil {
			return false, fmt.Errorf("write sandbox go.sum: %w", err)
		}
		hasGoSum = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read markov go.sum: %w", err)
	}

	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(code), 0o600); err != nil {
		return false, fmt.Errorf("write sandbox main.go: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "witness_helper.go"), []byte(sandboxWitnessHelperSrc), 0o600); err != nil {
		return false, fmt.Errorf("write sandbox witness_helper.go: %w", err)
	}
	return hasGoSum, nil
}

const sandboxWitnessHelperSrc = `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"gonum.org/v1/gonum/mat"
)

// NewKernelFromRows constructs a *markov.Kernel from a 2D row-major float64 slice.
func NewKernelFromRows(rows [][]float64) (*markov.Kernel, error) {
	n := len(rows)
	if n == 0 {
		return nil, markov.ErrNotStochastic
	}
	flat := make([]float64, 0, n*n)
	for _, r := range rows {
		if len(r) != n {
			return nil, markov.ErrNotStochastic
		}
		flat = append(flat, r...)
	}
	return markov.NewKernel(mat.NewDense(n, n, flat), nil)
}

// MatTo2D converts a *mat.Dense matrix into a 2D [][]float64 slice for WitnessPayload JSON.
func MatTo2D(m *mat.Dense) [][]float64 {
	if m == nil {
		return nil
	}
	r, c := m.Dims()
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for j := 0; j < c; j++ {
			out[i][j] = m.At(i, j)
		}
	}
	return out
}

// EmitWitness prints payload as JSON between exact MARKOV_WITNESS_BEGIN and MARKOV_WITNESS_END lines.
func EmitWitness(payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf("marshal witness error: %v\n", err)
		return
	}
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`

func detectMarkovModuleVersions(markovDir string) (goVer, gonumVer string) {
	goVer = defaultGoVersion
	gonumVer = defaultGonumVersion
	data, err := os.ReadFile(filepath.Join(markovDir, "go.mod"))
	if err != nil {
		return goVer, gonumVer
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "go" {
			goVer = fields[1]
		}
		if len(fields) >= 2 && fields[0] == "gonum.org/v1/gonum" {
			gonumVer = fields[1]
		}
	}
	return goVer, gonumVer
}

func minimalEnv() []string {
	keys := []string{"PATH", "HOME", "GOPATH", "GOMODCACHE", "GOCACHE", "TMPDIR"}
	env := make([]string, 0, len(keys)+3)
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			env = append(env, k+"="+v)
		}
	}
	// Disable outbound module/checksum fetches, workspace discovery, and cgo inside the sandbox.
	env = append(env, "GOPROXY=off", "GOSUMDB=off", "GOWORK=off", "CGO_ENABLED=0")
	return env
}

func mergeClaimedInvariants(reqClaimed []string, w *verify.WitnessPayload) []string {
	var merged []string
	seen := make(map[string]struct{})
	add := func(ids []string) {
		for _, id := range ids {
			trimmed := strings.TrimSpace(id)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			merged = append(merged, trimmed)
		}
	}
	add(reqClaimed)
	if w != nil {
		add(w.ClaimedInvariants)
	}
	return merged
}

func computeVerified(exitCode int, violations []RuleViolation, claimed []string, verdicts []verify.InvariantVerdict) bool {
	if exitCode != 0 {
		return false
	}
	for _, v := range violations {
		if v.Severity == SeverityError {
			return false
		}
	}
	if len(claimed) == 0 {
		return false
	}
	numericalRan := 0
	for _, verdict := range verdicts {
		switch verdict.Status {
		case verify.StatusPass:
			numericalRan++
		case verify.StatusFail, verify.StatusMissingWitness:
			return false
		case verify.StatusSymbolicOnly:
			// Does not count as a passing numerical verification.
		default:
			return false
		}
	}
	return numericalRan > 0
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		if len(p) > 0 {
			b.truncated = true
		}
		return len(p), nil
	}
	if len(p) > remaining {
		b.buf.Write(p[:remaining])
		b.truncated = true
		return len(p), nil
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	return b.buf.String()
}

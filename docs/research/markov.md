# Research reference for stephen-mcelhose/markov

Source repository: `/Users/stephen.mcelhose.ext/repos/markov`.
Module path: `github.com/stephen-mcelhose/markov` (`go 1.27.3`, zero cgo).

## Verified counts

Running `go run ./tools/surface validate --check-sync=false` and scanning the repository produces these exact counts:

- 5 Go packages (`markov`, `reduce`, `solve`, `infer`, `control`).
- 22 Go source files declared in `docs/surface/surface.jsonld`.
- 73 exported symbols (4 errors, 6 types, 43 functions, 20 methods).
- 80 tolerance-bounded invariants (`urn:markov:inv:...`).
- 56 literature source references (`@type: Source`).
- 40 Markdown files under `docs/wiki/` (37 with OKF YAML frontmatter, 3 without: `AGENTS.md`, `index.md`, `log.md`).
- 16 canonical domain terms in `CONTEXT.md` with `_Avoid_` anti-terms.
- 1 persona document (`docs/personas/dreyfus-stage-2.md`) with 6 situational maxims and 7 required sections.
- 1 runbook document (`docs/runbooks/surface-workflow.md`) with 6 required sections.
- 3 W3C SHACL shape files (`docs/surface/surface.shacl.ttl`, `docs/personas/persona.shacl.ttl`, `docs/runbooks/runbook.shacl.ttl`).

## Package and API surface

```mermaid
flowchart LR
    Core["markov (29 symbols, 4 errors)"]
    Reduce["reduce (10 symbols)"]
    Solve["solve (12 symbols)"]
    Infer["infer (8 symbols)"]
    Control["control (11 symbols)"]

    Reduce --> Core
    Solve --> Core
    Infer --> Core
    Control --> Core
    Control --> Reduce
```

### Core package (`markov`)

- Types: `Kernel` (`struct { P *mat.Dense; StateNames []string }`), `Distribution` (`[]float64`), `Partition` (`[][]int`).
- Sentinel errors (`errors.go`): `ErrNotStochastic`, `ErrInvalidDistribution`, `ErrInvalidPartition`, `ErrSingularOperator`. Subpackages reuse these four layer-1 sentinel errors and declare no separate error lists.
- Tolerance semantics: `DefaultTolerance` is `1e-9` (`kernel.go`). `NewKernel` delegates to `NewKernelWithTol` with `DefaultTolerance`. Entries may be greater than or equal to `-tol` and row sums within `1 +/- tol`, with tiny negative entries clamped after validation. Negative `tol` is rejected. Some subpackage paths (`infer/estimate.go`, `control/mdp.go`) floor tolerance with `math.Max(tol, markov.DefaultTolerance)`.

### Subpackages

- `reduce`: `Trace`, `MustTrace`, `IsTraceOf`, `TraceReward`, `Lump`, `MustLump`, `IsStronglyLumpable`, `LumpabilityResidual`, `CoarsestPartition`, `AreBisimilar`.
- `solve`: `Stationary`, `MustStationary`, `FundamentalMatrix`, `AbsorbingFundamental`, `MFPT`, `MFPTToTarget`, `MFPTDelta`, `StateClasses`, `ClassifyStates`, `StateClasses.AsPartition`, `EntropyRate`, `KLDivergenceRate`.
- `infer`: `Estimator`, `NewEstimator`, `Estimator.Observe`, `Estimator.ObserveSequence`, `Estimator.Kernel`, `FromTransitions`, `FromSequence`, `MarkovOrderTest`.
- `control`: `MDP`, `NewMDP`, `MDP.NumStates`, `MDP.NumActions`, `MDP.InducedKernel`, `MDP.ValueIteration`, `MDP.PolicyIteration`, `ValueIteration`, `PolicyIteration`, `MDP.CoarsestPartition`, `MDPBisimulation`.

## Surface JSON-LD and existing validators

Canonical files: `docs/surface/surface.jsonld`, `docs/surface/context.jsonld`, `docs/surface/surface.shacl.ttl`, and `docs/architecture.md`.

### JSON-LD structure

- Top-level package keys are `layer1`, `reduce`, `solve`, `infer`, and `control`.
- Inside each package object, file entries appear both as an ordered `files` string list and as named file-stem object fields (`doc`, `errors`, `kernel`, `distribution`, `partition`, `trace`, `lump`, `bisim`, `stationary`, `fundamental`, `mfpt`, `classes`, `entropy`, `estimate`, `order`, `mdp`, `dp`).
- Each symbol carries `@id`, `@type` (`Error`, `Type`, `Function`, `Method`), `name`, `signature`, optional `def` (LaTeX), `req` (LaTeX/text preconditions), `err` (sentinel error contract text), `receiverType` (IRI), `delegatesTo` (IRI), `references` (IRI list, including `urn:markov:sym:markov.Err*` sentinel error IRIs), `src` (list of `{citation, url}`), and `invariants` (list of `{@id, name, expr, references?}`).

### Existing tooling (`tools/surface` and `tools/testspec`)

- `tools/surface/main.go` (~2295 lines) implements `validate`, `ast`, `inspect`, `render`, and `emit`.
- Its SHACL parser (`ParseSHACLShapes`) is a focused line-scanner over `markov:*Shape`, `sh:targetClass`, and `sh:property [ ... ]` blocks rather than a general RDF/Turtle engine.
- Its Go AST validator (`VerifyAST`) enforces:
  1. Every package has a `doc.go` with a package comment containing no raw LaTeX backslashes (`reLaTeXCmd`).
  2. Exported Go declarations match normalized signatures from `surface.jsonld`.
  3. `func Test*` names contain no RFC 2119 keywords (`reRFC2119`).
  4. `func Example*` functions have doc comments of at least 20 characters and an `// Output:` comment block.
  5. Every package has at least one `*_test.go` file.
- `tools/testspec/main.go` parses `go test -v` sub-test lines (`--- PASS/FAIL: TestFunc/subname`) and filters specable contracts by RFC 2119 keywords on the humanized sub-test name.

## Knowledge base inventory

### Wiki (`docs/wiki/`)

- 40 files across `math/` (24), wiki root (9), `practice/` (3), `decisions/` (3), and `api/` (1).
- 37 files carry OKF YAML frontmatter (`type`, `title`, `description`, `timestamp`, optional `resource`, `tags`). Observed `type` values are `concept` and `decision`.
- `tags` appears in both unquoted YAML lists (`[a, b]`) and single-quoted YAML lists (`['a', 'b']`). The parser must handle standard YAML decoding via `gopkg.in/yaml.v3`.
- 3 structural files have no frontmatter: `docs/wiki/AGENTS.md`, `docs/wiki/index.md`, and `docs/wiki/log.md`.
- Cross-references use standard relative Markdown links (`[Title](path.md)`). Wikilinks (`[[...]]`) are forbidden.

### Ubiquitous language (`CONTEXT.md`)

16 canonical terms with explicit `_Avoid_` anti-terms:

- `Kernel` avoids `TransitionTable`, `Graph`, `ChainMatrix`.
- `Distribution` avoids `ProbSlice`, `WeightsVector`.
- `Partition` avoids `Clustering`, `StateGroups`, `Buckets`.
- `IndicatorMatrix (Collector Matrix V)` avoids `AggregatorMatrix`, `MembershipMatrix`.
- `DistributorMatrix (U)` avoids `Disaggregator`, `RestrictionMatrix`.
- `Trace (Censored / Watched Chain)` avoids `SliceKernel`, `Subchain`, `FilteredKernel`.
- `Lump (Kemeny-Snell Quotient)` avoids `MergeStates`, `CollapseKernel`, `Coarsen`.
- `LumpabilityResidual` avoids `LumpError`, `ProjectionLoss`.
- `CoarsestPartition (Bisimulation Quotient)` avoids `MinimalPartition`, `MergedBlocks` (note: `CONTEXT.md` omits the space after the comma: `MinimalPartition,MergedBlocks`, so the parser must trim whitespace around comma splits without requiring `, `).
- `CommunicatingClass (SCC)` avoids `Component`, `Cluster`, `NodeGroup`.
- `StationaryDistribution` avoids `SteadyState`, `EquilibriumVector`.
- `FundamentalMatrix (Z / N)` avoids `GreenMatrix`, `Resolvent`.
- `MeanFirstPassageTime (MFPT)` avoids `HittingTime`, `CommuteTime`.
- `Estimator` avoids `Counter`, `Accumulator`.
- `MarkovOrderTest (G^2)` avoids `ChiSquareTest`, `IndependenceTest`.
- `MDP` avoids `Controller`, `Environment`.

### Numbered invariants (`docs/invariants/invariants.md`)

Sections 1.1 through 4.2 cover core kernel/partition identities (1.1-1.4), temporal censoring via `Trace` (2.1-2.5), spatial quotienting via `Lump` (3.1-3.5), spatial-temporal commutativity (4.1), and solver consistency (4.2).

Known naming gaps in `../markov`'s test suite to record rather than assume:

- Sections 3.1 and 3.2 share one property test (`TestProperty_3_1_3_2_LumpRowStochastic`).
- Section 4.2 has `TestProperty_4_2_EntropyRateDPI`, while stationary and fundamental matrix property checks live inside `TestSolveProperties` rather than `TestProperty_4_2_*` names.
- Bisimulation property tests exist outside the numbered sections (`TestProperty_Bisim_CoarsestPartitionStable`, `TestProperty_Bisim_AreBisimilarLumpedFixed`).

### Personas and runbooks

- `docs/personas/dreyfus-stage-2.md` defines the Advanced Beginner Go engineer persona, a 5-row systems-symptom-to-operator vocabulary bridge, 6 numbered situational maxims, and 7 required sections validated by `docs/personas/persona.shacl.ttl`.
- `docs/runbooks/surface-workflow.md` defines the step-by-step surface inspection, doc regeneration, and validation workflow across 6 required sections validated by `docs/runbooks/runbook.shacl.ttl`.

## Rules inventory

### Repository rules (`AGENTS.md` and `docs/wiki/AGENTS.md`)

- **API**: Dual surface (`Method` + top-level `Func`) SHOULD exist; fallible constructors/solvers MUST return `error` and MUST NOT panic; `Must*` helpers SHOULD exist; pointer arguments MUST be nil-checked. Note: `AGENTS.md` also states pure math operations MUST be "MATHable" and MUST NOT return errors, which sits in tension with fallible constructors/solvers. Encode both rules with explicit scope tags (`fallible_boundary` vs `pure_math_op`) so the agent sees the distinction clearly.
- **Tests**: Prefer table-driven tests with local flat `type testCase struct`; use RFC 2119 keywords in `testCase.name` and `t.Run` for specable behaviors only; MUST NOT use RFC 2119 keywords in `func Test*` names; use `pgregory.net/rapid` with `TestProperty_<SectionID>_<Name>` covering every invariant in `docs/invariants/invariants.md`.
- **Docs and examples**: Every package MUST have `doc.go`; Markdown MUST use GitHub LaTeX (`$...$`, `$$...$$`); Go doc comments SHOULD use Unicode math with zero raw LaTeX backslashes; `Example*` tests MUST lead with Dreyfus Stage 2 situational maxims and end with `// Output:`.
- **Wiki and DoD**: Raw sources are immutable; every wiki write updates `index.md` and appends to `log.md`; relative links only; Group Definition of Done runs `make surface`, `make surface-ast`, `make check && make spec`, invariant grep audit, and critic review.

### SHACL rules (`docs/**/*.shacl.ttl`)

- `surface.shacl.ttl`: 38 `sh:message` MUST constraints over `SurfaceGraph`, `Package`, `File`, `Error`, `Type`, `Function`, `Method`, `Source`, and `Invariant` shapes.
- `persona.shacl.ttl`: 6 MUST property constraints over `Persona` (`type`, `title`, `description`, `stage` matching `Dreyfus Stage [1-5]`, ISO-8601 `timestamp`, 7 required sections).
- `runbook.shacl.ttl`: 5 MUST property constraints over `Runbook` (`type`, `title`, `description`, ISO-8601 `timestamp`, 6 required sections).

## Go module consumption

`markov` requires only `gonum.org/v1/gonum v0.17.0` at runtime (`cobra` is used by `tools/surface`; `rapid` is used in tests). Consume locally via `go.mod`:

```go
require github.com/stephen-mcelhose/markov v0.0.0

replace github.com/stephen-mcelhose/markov => ../markov
```

package leandag

import "context"

// Canonical URN prefixes for the Lean 4 proof-simplification DAG.
const (
	ModuleURNPrefix      = "urn:lean:module:"
	DeclarationURNPrefix = "urn:lean:decl:"
	ProofURNPrefix       = "urn:lean:proof:"
	AxiomURNPrefix       = "urn:lean:axiom:"
	AttributeURNPrefix   = "urn:lean:attr:"
)

// VerificationStatus distinguishes static source ingest from kernel-verified proofs.
type VerificationStatus string

const (
	StatusStaticSource   VerificationStatus = "static_source"
	StatusKernelVerified VerificationStatus = "kernel_verified"
)

// DeclarationOrigin identifies how a declaration entered the graph.
type DeclarationOrigin string

const (
	OriginCorpusSource DeclarationOrigin = "corpus_source"
	OriginAgentStashed DeclarationOrigin = "agent_stashed"
)

// Module represents a Lean 4 compilation unit (:Module).
type Module struct {
	URN             string `json:"urn"`
	Name            string `json:"name"`
	FilePath        string `json:"file_path,omitempty"`
	IsExternal      bool   `json:"is_external"`
	HasModuleHeader bool   `json:"has_module_header"`
}

// ImportEdge represents a module import dependency ([:IMPORTS]).
type ImportEdge struct {
	FromModuleURN string `json:"from_module_urn"`
	ToModuleURN   string `json:"to_module_urn"`
	Visibility    string `json:"visibility"` // "public" or "private"
}

// Declaration represents a top-level Lean 4 ConstantInfo entry (:Declaration).
type Declaration struct {
	URN           string            `json:"urn"`
	QualifiedName string            `json:"qualified_name"`
	ShortName     string            `json:"short_name"`
	ModuleURN     string            `json:"module_urn"`
	FilePath      string            `json:"file_path"`
	LineStart     int               `json:"line_start"`
	LineEnd       int               `json:"line_end"`
	KernelKind    string            `json:"kernel_kind"`  // thm, def, induct, axiom, opaque
	SurfaceKind   string            `json:"surface_kind"` // theorem, lemma, def, abbrev, structure, class, instance, inductive, axiom
	Visibility    string            `json:"visibility"`   // public, private, protected
	Exposed       bool              `json:"exposed"`
	IsProp        bool              `json:"is_prop"`
	Signature     string            `json:"signature"`
	Origin        DeclarationOrigin `json:"origin"`
	UsageExample  string            `json:"usage_example,omitempty"`
	Attributes    []string          `json:"attributes,omitempty"`
}

// Proof represents a static source or kernel-verified proof revision (:Proof).
type Proof struct {
	URN                string             `json:"urn"`
	DeclarationURN     string             `json:"declaration_urn"`
	Revision           int                `json:"revision"`
	VerificationStatus VerificationStatus `json:"verification_status"`
	SourceLines        int                `json:"source_lines"`
	ProofLines         int                `json:"proof_lines"`
	TacticCount        int                `json:"tactic_count"`
	HasSorry           bool               `json:"has_sorry"`
	ProofTermSize      int                `json:"proof_term_size,omitempty"`
	Heartbeats         int                `json:"heartbeats,omitempty"`
	VerifiedAxioms     []string           `json:"verified_axioms,omitempty"`
}

// DepEdge represents a directed dependency edge between declarations or proofs.
type DepEdge struct {
	FromURN string `json:"from_urn"`
	ToURN   string `json:"to_urn"`
}

// CorpusGraph holds the parsed static Lean 4 proof DAG prior to persistence.
type CorpusGraph struct {
	CorpusName    string        `json:"corpus_name"`
	PinnedSHA     string        `json:"pinned_sha"`
	Modules       []Module      `json:"modules"`
	Imports       []ImportEdge  `json:"imports"`
	Declarations  []Declaration `json:"declarations"`
	Proofs        []Proof       `json:"proofs"`
	TypeMentions  []DepEdge     `json:"type_mentions"`
	ProofUses     []DepEdge     `json:"proof_uses"`
	Attributes    []string      `json:"attributes"`
	StandardAxiom []string      `json:"standard_axioms"`
}

// Hotspot ranks a Prop declaration by proof_lines * in_degree for compression targeting.
type Hotspot struct {
	DeclarationURN string `json:"declaration_urn"`
	QualifiedName  string `json:"qualified_name"`
	ModuleName     string `json:"module_name"`
	FilePath       string `json:"file_path"`
	LineStart      int    `json:"line_start"`
	ProofLines     int    `json:"proof_lines"`
	TacticCount    int    `json:"tactic_count"`
	InDegree       int    `json:"in_degree"`
	Score          int    `json:"score"`
	HasSorry       bool   `json:"has_sorry"`
	Signature      string `json:"signature"`
}

// SaveStats summarizes persisted RelateDB graph counts.
type SaveStats struct {
	Modules         int `json:"modules"`
	Declarations    int `json:"declarations"`
	Proofs          int `json:"proofs"`
	Attributes      int `json:"attributes"`
	Axioms          int `json:"axioms"`
	ImportEdges     int `json:"import_edges"`
	DefinedInEdges  int `json:"defined_in_edges"`
	HasProofEdges   int `json:"has_proof_edges"`
	TypeMentionEdge int `json:"type_mention_edges"`
	ProofUsesEdges  int `json:"proof_uses_edges"`
	HasAttrEdges    int `json:"has_attr_edges"`
}

// Store is the persistence port for the Lean 4 proof DAG.
type Store interface {
	SaveCorpus(ctx context.Context, corpus *CorpusGraph) (SaveStats, error)
	Close() error
}

// ModuleURN builds a canonical :Module URN.
func ModuleURN(name string) string {
	return ModuleURNPrefix + name
}

// DeclarationURN builds a canonical :Declaration URN.
func DeclarationURN(qualifiedName string) string {
	return DeclarationURNPrefix + qualifiedName
}

// ProofURN builds a canonical :Proof URN for a given declaration and revision.
func ProofURN(qualifiedName string, revision int) string {
	return ProofURNPrefix + qualifiedName + "#r" + itoa(revision)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

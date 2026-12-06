package schema

// SymbolKind is the closed vocabulary of exported Go symbol categories in
// markov's surface knowledge graph.
type SymbolKind string

const (
	SymbolKindFunction SymbolKind = "Function"
	SymbolKindMethod   SymbolKind = "Method"
	SymbolKindType     SymbolKind = "Type"
	SymbolKindError    SymbolKind = "Error"
)

// Valid reports whether k is one of the four closed symbol kinds.
func (k SymbolKind) Valid() bool {
	switch k {
	case SymbolKindFunction, SymbolKindMethod, SymbolKindType, SymbolKindError:
		return true
	default:
		return false
	}
}

// SurfaceGraph is the validated in-memory model of markov's surface.jsonld.
type SurfaceGraph struct {
	ID       string
	Module   string
	Packages []PackageNode

	PackageByID   map[string]*PackageNode
	FileByID      map[string]*FileNode
	SymbolByID    map[string]*SymbolNode
	ErrorByID     map[string]*ErrorNode
	InvariantByID map[string]*InvariantNode
	Sources       []SourceNode
}

// PackageNode represents one Go package in the surface graph.
type PackageNode struct {
	ID            string
	Name          string
	ImportPath    string
	Dir           string
	DependsOn     []string
	ErrorList     []string
	KnownUnknowns []string
	Files         []FileNode
}

// FileNode represents one Go source file belonging to a package.
type FileNode struct {
	ID        string
	PackageID string
	Path      string
	Symbols   []SymbolNode
	Errors    []ErrorNode
}

// ErrorNode represents an exported sentinel error variable.
type ErrorNode struct {
	ID        string
	PackageID string
	FileID    string
	Name      string
	Signature string
}

// SymbolNode represents an exported Function, Method, or Type symbol.
type SymbolNode struct {
	ID           string
	PackageID    string
	FileID       string
	Kind         SymbolKind
	Name         string
	Signature    string
	Def          string
	Req          string
	Err          string
	ReceiverType string
	DelegatesTo  string
	References   []string
	Throws       []string
	Precondition *PreconditionNode
	Sources      []SourceNode
	Invariants   []InvariantNode
}

// PreconditionNode encodes a symbol's domain precondition (req) as a first-class node.
type PreconditionNode struct {
	ID       string
	SymbolID string
	Expr     string
}

// InvariantNode encodes a tolerance-bounded algebraic or probabilistic invariant.
type InvariantNode struct {
	ID         string
	SymbolID   string
	Name       string
	Expr       string
	References []string
}

// SourceNode encodes a literature or code reference cited by a symbol.
type SourceNode struct {
	ID       string
	Citation string
	URL      string
}

// NormalizePackageKey maps legacy surface.jsonld top-level aliases ("layer1")
// to their canonical Go package name ("markov").
func NormalizePackageKey(key string) string {
	if key == "layer1" {
		return "markov"
	}
	return key
}

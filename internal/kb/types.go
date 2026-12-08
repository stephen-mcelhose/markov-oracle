package kb

import "errors"

var (
	// ErrInvalidFrontmatter reports malformed or unclosed YAML frontmatter.
	ErrInvalidFrontmatter = errors.New("kb: invalid frontmatter")
	// ErrInvalidSHACL reports malformed Turtle SHACL shape files or invalid patterns.
	ErrInvalidSHACL = errors.New("kb: invalid SHACL")
	// ErrDuplicateID reports two knowledge-base nodes sharing the same URN.
	ErrDuplicateID = errors.New("kb: duplicate node ID")
	// ErrInvalidBundle reports an invalid KnowledgeBundle invariant or input directory.
	ErrInvalidBundle = errors.New("kb: invalid knowledge bundle")
)

// RuleModality is the closed RFC 2119 normative strength vocabulary for rules.
type RuleModality string

const (
	ModalityMust      RuleModality = "MUST"
	ModalityMustNot   RuleModality = "MUST_NOT"
	ModalityShould    RuleModality = "SHOULD"
	ModalityShouldNot RuleModality = "SHOULD_NOT"
	ModalityMay       RuleModality = "MAY"
	ModalityInfo      RuleModality = "INFO"
)

// Valid reports whether m is one of the six closed RuleModality values.
func (m RuleModality) Valid() bool {
	switch m {
	case ModalityMust, ModalityMustNot, ModalityShould, ModalityShouldNot, ModalityMay, ModalityInfo:
		return true
	default:
		return false
	}
}

// KnowledgeBundle holds all parsed knowledge-base, glossary, invariant,
// persona, runbook, rule, and SHACL artifacts ready for graph ingestion.
type KnowledgeBundle struct {
	WikiPages         []WikiPage
	Terms             []Term
	AntiTerms         []AntiTerm
	InvariantSections []InvariantSection
	Personas          []Persona
	Runbooks          []Runbook
	Rules             []Rule
	ShapeConstraints  []ShapeConstraint
}

// AllIDs returns every node URN in the bundle in deterministic order.
func (b *KnowledgeBundle) AllIDs() []string {
	if b == nil {
		return nil
	}
	var ids []string
	for _, p := range b.WikiPages {
		ids = append(ids, p.ID)
	}
	for _, t := range b.Terms {
		ids = append(ids, t.ID)
	}
	for _, a := range b.AntiTerms {
		ids = append(ids, a.ID)
	}
	for _, s := range b.InvariantSections {
		ids = append(ids, s.ID)
	}
	for _, p := range b.Personas {
		ids = append(ids, p.ID)
		for _, m := range p.Maxims {
			ids = append(ids, m.ID)
		}
	}
	for _, r := range b.Runbooks {
		ids = append(ids, r.ID)
	}
	for _, r := range b.Rules {
		ids = append(ids, r.ID)
	}
	for _, c := range b.ShapeConstraints {
		ids = append(ids, c.ID)
	}
	return ids
}

// WikiPage represents one Markdown page under docs/wiki/.
type WikiPage struct {
	ID                string
	Slug              string
	Category          string
	PageType          string
	Title             string
	Description       string
	Resource          string
	Tags              []string
	Body              string
	Timestamp         string
	LinksTo           []string
	DocumentsPackages []string
	DocumentsSymbols  []string
}

// Term represents a canonical domain term from CONTEXT.md.
type Term struct {
	ID            string
	Name          string
	Category      string
	Definition    string
	AvoidTerms    []string
	MapsToSymbols []string
	MapsToWiki    []string
}

// AntiTerm represents a discouraged terminology alias from CONTEXT.md.
type AntiTerm struct {
	ID        string
	Name      string
	AvoidedBy []string
}

// InvariantSection represents one numbered mathematical invariant section from
// docs/invariants/invariants.md.
type InvariantSection struct {
	ID                 string
	SectionNumber      string
	Title              string
	Package            string
	Formula            string
	PropertyTestPrefix string
	GovernsSymbols     []string
	GovernsInvariants  []string
}

// VocabularyBridgeRow maps an operational symptom to a mathematical object and
// markov operators inside a persona document.
type VocabularyBridgeRow struct {
	Symptom           string
	MathObject        string
	Operators         string
	AppliesToPackages []string
	AppliesToSymbols  []string
}

// Persona represents a target-audience persona document under docs/personas/.
type Persona struct {
	ID               string
	Title            string
	Stage            string
	Description      string
	VocabularyBridge []VocabularyBridgeRow
	Maxims           []SituationalMaxim
}

// SituationalMaxim represents one numbered situational maxim within a Persona.
type SituationalMaxim struct {
	ID                string
	PersonaID         string
	Number            int
	Name              string
	TriggerSymptom    string
	MathObject        string
	Guidance          string
	AppliesToPackages []string
	AppliesToSymbols  []string
}

// Runbook represents an operational how-to guide under docs/runbooks/.
type Runbook struct {
	ID             string
	Title          string
	Description    string
	WhenToUse      string
	Preconditions  string
	Steps          string
	Verification   string
	CoversPackages []string
	CoversSymbols  []string
}

// Rule represents a single normative or informational engineering rule from
// AGENTS.md, docs/wiki/AGENTS.md, or workspace rule files.
type Rule struct {
	ID             string
	Source         string
	Category       string
	Modality       RuleModality
	Title          string
	Body           string
	Scope          string
	GovernsTargets []string
}

// ShapeConstraint represents one sh:property constraint extracted from a W3C
// SHACL Turtle file under docs/**/*.shacl.ttl.
type ShapeConstraint struct {
	ID          string
	ShapeName   string
	TargetClass string
	Path        string
	Pattern     string
	MinCount    *int
	MaxCount    *int
	Message     string
	SourceFile  string
}

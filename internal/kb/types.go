package kb

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"gopkg.in/yaml.v3"
)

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

// splitFrontmatter separates leading YAML frontmatter delimited by "---" lines
// from the Markdown body. If the document does not begin with "---", hasFM is
// false and body is the normalized content.
func splitFrontmatter(content string) (fm, body string, hasFM bool, err error) {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", norm, false, nil
	}

	endIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			endIdx = i
			break
		}
	}
	if endIdx == -1 {
		return "", "", false, fmt.Errorf("%w: unclosed frontmatter delimiter", ErrInvalidFrontmatter)
	}

	fm = strings.Join(lines[1:endIdx], "\n")
	if endIdx+1 < len(lines) {
		body = strings.Join(lines[endIdx+1:], "\n")
	}
	return fm, strings.TrimSpace(body), true, nil
}

var reFrontmatterKeyVal = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):\s+(.+)$`)

// unmarshalFrontmatter decodes YAML frontmatter. When strict YAML parsing fails
// only because an unquoted single-line prose value contains ": " (such as
// "// Output: assertions." in OKF Markdown files), it quotes those plain scalar
// lines and retries once.
func unmarshalFrontmatter(fmRaw string, out any) error {
	if err := yaml.Unmarshal([]byte(fmRaw), out); err == nil {
		return nil
	} else {
		sanitized, changed := quoteUnquotedColonScalars(fmRaw)
		if !changed {
			return err
		}
		if retryErr := yaml.Unmarshal([]byte(sanitized), out); retryErr == nil {
			return nil
		}
		return err
	}
}

func quoteUnquotedColonScalars(fmRaw string) (string, bool) {
	lines := strings.Split(fmRaw, "\n")
	changed := false
	for i, line := range lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		m := reFrontmatterKeyVal.FindStringSubmatch(line)
		if len(m) != 3 {
			continue
		}
		key, val := m[1], strings.TrimSpace(m[2])
		if val == "" || strings.HasPrefix(val, "[") || strings.HasPrefix(val, "{") ||
			strings.HasPrefix(val, `"`) || strings.HasPrefix(val, `'`) ||
			strings.HasPrefix(val, "|") || strings.HasPrefix(val, ">") {
			continue
		}
		if strings.Contains(val, ": ") {
			lines[i] = key + ": " + strconv.Quote(val)
			changed = true
		}
	}
	return strings.Join(lines, "\n"), changed
}

// toKebabSlug normalizes identifiers (including CamelCase) and prose headings
// into lowercase kebab-case slugs.
func toKebabSlug(s string) string {
	rs := []rune(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false

	for i, r := range rs {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if unicode.IsUpper(r) && b.Len() > 0 && !lastDash {
				prev := rs[i-1]
				nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
					b.WriteByte('-')
				}
			}
			b.WriteRune(unicode.ToLower(r))
			lastDash = false
		} else if b.Len() > 0 && !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}

	return strings.Trim(b.String(), "-")
}

func sortedUnique(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; !ok {
			seen[item] = struct{}{}
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func firstMarkdownHeading(body string) string {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}

var (
	reBacktickSpan = regexp.MustCompile("`([^`\n]+)`")
	reLatexText    = regexp.MustCompile(`\\text\{([A-Za-z][A-Za-z0-9_.]*)\}`)
)

// stripCodeSpans removes fenced code blocks and inline backtick spans so
// Markdown link extraction ignores documentation examples.
func stripCodeSpans(md string) string {
	var b strings.Builder
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			b.WriteByte('\n')
			continue
		}
		if inFence {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(reBacktickSpan.ReplaceAllString(line, ""))
		b.WriteByte('\n')
	}
	return b.String()
}

type surfaceIndex struct {
	pkgIDByName    map[string]string
	symIDByQual    map[string]string
	symIDsByName   map[string][]string
	symIDsByTail   map[string][]string
	pkgIDBySymID   map[string]string
	pkgNameBySymID map[string]string
	invsBySymID    map[string][]*schema.InvariantNode
}

func newSurfaceIndex(surface *schema.SurfaceGraph) *surfaceIndex {
	idx := &surfaceIndex{
		pkgIDByName:    make(map[string]string),
		symIDByQual:    make(map[string]string),
		symIDsByName:   make(map[string][]string),
		symIDsByTail:   make(map[string][]string),
		pkgIDBySymID:   make(map[string]string),
		pkgNameBySymID: make(map[string]string),
		invsBySymID:    make(map[string][]*schema.InvariantNode),
	}
	if surface == nil {
		return idx
	}

	for i := range surface.Packages {
		pkg := &surface.Packages[i]
		idx.pkgIDByName[pkg.Name] = pkg.ID

		for j := range pkg.Files {
			f := &pkg.Files[j]
			for k := range f.Errors {
				e := &f.Errors[k]
				idx.addSymbol(pkg.ID, pkg.Name, e.ID, e.Name)
			}
			for k := range f.Symbols {
				s := &f.Symbols[k]
				idx.addSymbol(pkg.ID, pkg.Name, s.ID, s.Name)
				for m := range s.Invariants {
					inv := &s.Invariants[m]
					idx.invsBySymID[s.ID] = append(idx.invsBySymID[s.ID], inv)
				}
			}
		}
	}

	for k := range idx.symIDsByName {
		idx.symIDsByName[k] = sortedUnique(idx.symIDsByName[k])
	}
	for k := range idx.symIDsByTail {
		idx.symIDsByTail[k] = sortedUnique(idx.symIDsByTail[k])
	}
	return idx
}

func (idx *surfaceIndex) addSymbol(pkgID, pkgName, symID, symName string) {
	idx.symIDByQual[pkgName+"."+symName] = symID
	idx.symIDsByName[symName] = append(idx.symIDsByName[symName], symID)
	idx.pkgIDBySymID[symID] = pkgID
	idx.pkgNameBySymID[symID] = pkgName
	if dot := strings.LastIndex(symName, "."); dot != -1 && dot+1 < len(symName) {
		tail := symName[dot+1:]
		idx.symIDsByTail[tail] = append(idx.symIDsByTail[tail], symID)
	}
}

func (idx *surfaceIndex) packageID(name string) (string, bool) {
	if idx == nil {
		return "", false
	}
	id, ok := idx.pkgIDByName[name]
	return id, ok
}

// resolveToken maps one identifier token (such as "solve.Stationary", "Kernel",
// "Distribution.Restrict", or "markov/reduce") to package and symbol IDs.
func (idx *surfaceIndex) resolveToken(raw, hintPkg string) (pkgIDs, symIDs []string) {
	if idx == nil {
		return nil, nil
	}
	tok := strings.TrimSpace(raw)
	if paren := strings.IndexByte(tok, '('); paren != -1 {
		tok = tok[:paren]
	}
	tok = strings.TrimLeft(tok, "*&")
	tok = strings.TrimRight(tok, "/.,:;!?")
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.ContainsAny(tok, " \t\n") {
		return nil, nil
	}

	if strings.HasPrefix(tok, "markov/") {
		sub := strings.TrimPrefix(tok, "markov/")
		if pid, ok := idx.pkgIDByName[sub]; ok {
			return []string{pid}, nil
		}
	}
	if pid, ok := idx.pkgIDByName[tok]; ok {
		return []string{pid}, nil
	}

	if sid, ok := idx.symIDByQual[tok]; ok {
		return []string{idx.pkgIDBySymID[sid]}, []string{sid}
	}

	if sids, ok := idx.symIDsByName[tok]; ok && len(sids) > 0 {
		chosen := sids
		if len(sids) > 1 && hintPkg != "" {
			var filtered []string
			for _, sid := range sids {
				if idx.pkgNameBySymID[sid] == hintPkg {
					filtered = append(filtered, sid)
				}
			}
			if len(filtered) > 0 {
				chosen = filtered
			}
		}
		var pids []string
		for _, sid := range chosen {
			if pid := idx.pkgIDBySymID[sid]; pid != "" {
				pids = append(pids, pid)
			}
		}
		return pids, chosen
	}

	if hintPkg != "" {
		if sids, ok := idx.symIDsByTail[tok]; ok {
			var chosen []string
			for _, sid := range sids {
				if idx.pkgNameBySymID[sid] == hintPkg {
					chosen = append(chosen, sid)
				}
			}
			if len(chosen) > 0 {
				var pids []string
				for _, sid := range chosen {
					if pid := idx.pkgIDBySymID[sid]; pid != "" {
						pids = append(pids, pid)
					}
				}
				return pids, chosen
			}
		}
	}
	return nil, nil
}

// extractMentions scans backticked spans and \text{...} tokens in text and
// resolves matching package and symbol IRIs against the SurfaceGraph.
func (idx *surfaceIndex) extractMentions(text, hintPkg string) (pkgIDs, symIDs []string) {
	if idx == nil || len(idx.pkgIDByName) == 0 {
		return nil, nil
	}
	var pkgs, syms []string
	consume := func(tok string) {
		p, s := idx.resolveToken(tok, hintPkg)
		pkgs = append(pkgs, p...)
		syms = append(syms, s...)
	}

	for _, m := range reBacktickSpan.FindAllStringSubmatch(text, -1) {
		consume(m[1])
	}
	for _, m := range reLatexText.FindAllStringSubmatch(text, -1) {
		consume(m[1])
	}
	return sortedUnique(pkgs), sortedUnique(syms)
}

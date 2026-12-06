package kb

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
)

// LoadBundle parses the complete markov knowledge base (wiki, CONTEXT.md
// glossary, numbered invariants, personas, runbooks, AGENTS.md and optional
// workspace rule directories, and SHACL shape constraints) into a validated,
// deterministically sorted KnowledgeBundle.
func LoadBundle(markovDir string, ruleDirs []string, surface *schema.SurfaceGraph) (*KnowledgeBundle, error) {
	if markovDir == "" {
		return nil, fmt.Errorf("%w: markovDir MUST be non-empty", ErrInvalidBundle)
	}

	wikiPages, err := ParseWikiDir(filepath.Join(markovDir, "docs", "wiki"), surface)
	if err != nil {
		return nil, fmt.Errorf("load wiki: %w", err)
	}

	terms, antiTerms, err := ParseGlossaryFile(filepath.Join(markovDir, "CONTEXT.md"), surface, wikiPages)
	if err != nil {
		return nil, fmt.Errorf("load glossary: %w", err)
	}

	invSections, err := ParseInvariantsFile(filepath.Join(markovDir, "docs", "invariants", "invariants.md"), surface)
	if err != nil {
		return nil, fmt.Errorf("load invariants: %w", err)
	}

	personas, err := ParsePersonasDir(filepath.Join(markovDir, "docs", "personas"), surface)
	if err != nil {
		return nil, fmt.Errorf("load personas: %w", err)
	}

	runbooks, err := ParseRunbooksDir(filepath.Join(markovDir, "docs", "runbooks"), surface)
	if err != nil {
		return nil, fmt.Errorf("load runbooks: %w", err)
	}

	var rules []Rule
	rootRules, err := ParseAgentsRulesFile(filepath.Join(markovDir, "AGENTS.md"), "AGENTS.md", surface)
	if err != nil {
		return nil, fmt.Errorf("load AGENTS.md rules: %w", err)
	}
	rules = append(rules, rootRules...)

	wikiRules, err := ParseAgentsRulesFile(filepath.Join(markovDir, "docs", "wiki", "AGENTS.md"), "docs/wiki/AGENTS.md", surface)
	if err != nil {
		return nil, fmt.Errorf("load docs/wiki/AGENTS.md rules: %w", err)
	}
	rules = append(rules, wikiRules...)

	for _, dir := range ruleDirs {
		if dir == "" {
			continue
		}
		extraRules, err := ParseRuleDir(dir, surface)
		if err != nil {
			return nil, fmt.Errorf("load workspace rules %q: %w", dir, err)
		}
		rules = append(rules, extraRules...)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })

	constraints, err := ParseSHACLDir(filepath.Join(markovDir, "docs"), markovDir)
	if err != nil {
		return nil, fmt.Errorf("load SHACL constraints: %w", err)
	}

	bundle := &KnowledgeBundle{
		WikiPages:         wikiPages,
		Terms:             terms,
		AntiTerms:         antiTerms,
		InvariantSections: invSections,
		Personas:          personas,
		Runbooks:          runbooks,
		Rules:             rules,
		ShapeConstraints:  constraints,
	}

	if err := ValidateBundle(bundle); err != nil {
		return nil, err
	}
	return bundle, nil
}

// ValidateBundle verifies closed modality values and global URN uniqueness
// across all nodes in the KnowledgeBundle.
func ValidateBundle(bundle *KnowledgeBundle) error {
	if bundle == nil {
		return fmt.Errorf("%w: nil bundle", ErrInvalidBundle)
	}

	for _, r := range bundle.Rules {
		if !r.Modality.Valid() {
			return fmt.Errorf("%w: rule %q has invalid modality %q", ErrInvalidBundle, r.ID, r.Modality)
		}
	}

	seen := make(map[string]struct{})
	for _, id := range bundle.AllIDs() {
		if id == "" {
			return fmt.Errorf("%w: node has empty ID", ErrInvalidBundle)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateID, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

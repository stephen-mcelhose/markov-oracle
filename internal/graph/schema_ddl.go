package graph

import (
	"errors"
	"fmt"
	"strings"

	relate "github.com/relatedb/relate/clients/go"
)

// primaryLabels enumerates all 16 primary node labels in the knowledge graph.
// Every label has a unique `id` constraint enforced by ApplySchema.
var primaryLabels = []string{
	"Package",
	"File",
	"Symbol",
	"Error",
	"Precondition",
	"Invariant",
	"Source",
	"WikiPage",
	"Term",
	"AntiTerm",
	"InvariantSection",
	"Persona",
	"SituationalMaxim",
	"Runbook",
	"Rule",
	"ShapeConstraint",
}

// PrimaryLabels returns a copy of the 16 primary graph labels in canonical order.
func PrimaryLabels() []string {
	out := make([]string, len(primaryLabels))
	copy(out, primaryLabels)
	return out
}

type propertyIndexSpec struct {
	name     string
	label    string
	property string
}

var propertyIndexes = []propertyIndexSpec{
	{name: "idx_symbol_name", label: "Symbol", property: "name"},
	{name: "idx_wikipage_slug", label: "WikiPage", property: "slug"},
	{name: "idx_term_name", label: "Term", property: "name"},
	{name: "idx_antiterm_name", label: "AntiTerm", property: "name"},
	{name: "idx_rule_category", label: "Rule", property: "category"},
	{name: "idx_rule_scope", label: "Rule", property: "scope"},
	{name: "idx_rule_modality", label: "Rule", property: "modality"},
}

type fulltextIndexSpec struct {
	name       string
	label      string
	properties []string
}

var fulltextIndexes = []fulltextIndexSpec{
	{
		name:       "ft_symbol",
		label:      "Symbol",
		properties: []string{"name", "qualified_name", "signature", "def", "req", "err"},
	},
	{
		name:       "ft_wiki",
		label:      "WikiPage",
		properties: []string{"title", "description", "body"},
	},
	{
		name:       "ft_term",
		label:      "Term",
		properties: []string{"name", "definition"},
	},
	{
		name:       "ft_maxim",
		label:      "SituationalMaxim",
		properties: []string{"name", "trigger_symptom", "math_object", "guidance"},
	},
	{
		name:       "ft_rule",
		label:      "Rule",
		properties: []string{"title", "body"},
	},
}

// ApplySchema creates unique id constraints on all 16 primary labels, lookup
// property indexes, and full-text indexes. It MUST be called outside an
// explicit transaction (auto-commit mode).
func ApplySchema(conn *relate.Connection) error {
	if conn == nil {
		return fmt.Errorf("%w: nil connection", ErrInvalidInput)
	}

	for _, label := range primaryLabels {
		name := "uq_" + strings.ToLower(label) + "_id"
		stmt := fmt.Sprintf(
			"CREATE CONSTRAINT %s IF NOT EXISTS FOR (n:%s) REQUIRE n.id IS UNIQUE",
			name, label,
		)
		if _, err := conn.Query(stmt); err != nil {
			return fmt.Errorf("graph: apply constraint %s: %w", name, err)
		}
	}

	for _, idx := range propertyIndexes {
		stmt := fmt.Sprintf(
			"CREATE INDEX %s IF NOT EXISTS FOR (n:%s) ON (n.%s)",
			idx.name, idx.label, idx.property,
		)
		if _, err := conn.Query(stmt); err != nil {
			return fmt.Errorf("graph: apply index %s: %w", idx.name, err)
		}
	}

	for _, ft := range fulltextIndexes {
		props := make([]string, len(ft.properties))
		for i, p := range ft.properties {
			props[i] = "n." + p
		}
		stmt := fmt.Sprintf(
			"CREATE FULLTEXT INDEX %s IF NOT EXISTS FOR (n:%s) ON EACH [%s]",
			ft.name, ft.label, strings.Join(props, ", "),
		)
		if _, err := conn.Query(stmt); err != nil {
			if isFallbackableFulltextDDLError(err) {
				continue
			}
			return fmt.Errorf("graph: apply fulltext index %s: %w", ft.name, err)
		}
	}

	return nil
}

// isFallbackableFulltextDDLError returns true only when a fulltext DDL failure
// is an engine compile-time syntax/feature refusal rather than a closed handle
// or read-only rejection, allowing queries to fall back to indexed CONTAINS.
func isFallbackableFulltextDDLError(err error) bool {
	if errors.Is(err, relate.ErrClosed) {
		return false
	}
	var re *relate.Error
	if !errors.As(err, &re) {
		return false
	}
	if strings.Contains(strings.ToLower(re.Message), "read-only") {
		return false
	}
	return re.Stage == relate.StageCompile
}

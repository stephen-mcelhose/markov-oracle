package relate

import (
	"errors"
	"fmt"
	"strings"

	relatedb "github.com/relatedb/relate/clients/go"
)

var primaryLabels = []string{
	"Module",
	"Declaration",
	"Proof",
	"Axiom",
	"Attribute",
}

type indexSpec struct {
	name     string
	label    string
	property string
}

var propertyIndexes = []indexSpec{
	{name: "idx_lean_module_name", label: "Module", property: "name"},
	{name: "idx_lean_decl_qual", label: "Declaration", property: "qualified_name"},
	{name: "idx_lean_decl_short", label: "Declaration", property: "short_name"},
	{name: "idx_lean_decl_kind", label: "Declaration", property: "surface_kind"},
	{name: "idx_lean_decl_origin", label: "Declaration", property: "origin"},
	{name: "idx_lean_proof_status", label: "Proof", property: "verification_status"},
}

// ApplySchema creates idempotent unique constraints, lookup indexes, and a
// full-text index for the Lean 4 proof-simplification DAG. Must be called in
// auto-commit mode (outside an explicit transaction).
func ApplySchema(conn *relatedb.Connection) error {
	if conn == nil {
		return errors.New("leandag/relate: nil connection")
	}

	for _, label := range primaryLabels {
		name := "uq_lean_" + strings.ToLower(label) + "_id"
		stmt := fmt.Sprintf(
			"CREATE CONSTRAINT %s IF NOT EXISTS FOR (n:%s) REQUIRE n.id IS UNIQUE",
			name, label,
		)
		if _, err := conn.Query(stmt); err != nil {
			return fmt.Errorf("leandag/relate: constraint %s: %w", name, err)
		}
	}

	for _, idx := range propertyIndexes {
		stmt := fmt.Sprintf(
			"CREATE INDEX %s IF NOT EXISTS FOR (n:%s) ON (n.%s)",
			idx.name, idx.label, idx.property,
		)
		if _, err := conn.Query(stmt); err != nil {
			return fmt.Errorf("leandag/relate: index %s: %w", idx.name, err)
		}
	}

	ftStmt := "CREATE FULLTEXT INDEX ft_lean_decl IF NOT EXISTS FOR (n:Declaration) ON EACH [n.qualified_name, n.signature, n.usage_example]"
	if _, err := conn.Query(ftStmt); err != nil && !isFallbackableFulltextError(err) {
		return fmt.Errorf("leandag/relate: fulltext index ft_lean_decl: %w", err)
	}

	return nil
}

func isFallbackableFulltextError(err error) bool {
	if errors.Is(err, relatedb.ErrClosed) {
		return false
	}
	var re *relatedb.Error
	if !errors.As(err, &re) {
		return false
	}
	if strings.Contains(strings.ToLower(re.Message), "read-only") {
		return false
	}
	return re.Stage == relatedb.StageCompile
}

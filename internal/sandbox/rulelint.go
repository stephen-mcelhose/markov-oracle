package sandbox

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

const (
	SeverityError   = "error"
	SeverityWarning = "warning"

	RuleNoRawLaTeXInGoDoc   = "no-raw-latex-in-godoc"
	RuleNoRFC2119InTestName = "no-rfc2119-in-test-name"
	RuleAvoidAntiTerm       = "avoid-anti-term"
)

// RuleViolation records a single static rule finding from LintSource.
type RuleViolation struct {
	RuleID   string `json:"rule_id"`
	Severity string `json:"severity"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

var (
	reRawLaTeX        = regexp.MustCompile(`\$\$|\\(?:frac|sum|mathbb|mathcal|left|right|ge|le|pi)(?:[^A-Za-z]|$)|\\text\{`)
	reRFC2119TestName = regexp.MustCompile(`(MUST|SHOULD|MAY|SHALL)([A-Z_0-9]|$)`)
)

// LintSource inspects Go source AST and doc comments for repository rule violations:
//   - raw LaTeX commands in Go doc comments (error)
//   - RFC 2119 keywords in func Test* identifiers (error)
//   - declared type/func/var identifiers matching antiTerms (warning)
func LintSource(src string, antiTerms []string) ([]RuleViolation, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSyntax, err)
	}

	antiLookup := buildAntiTermLookup(antiTerms)

	var violations []RuleViolation
	seenDocs := make(map[*ast.CommentGroup]struct{})
	checkDoc := func(doc *ast.CommentGroup) {
		if doc == nil {
			return
		}
		if _, done := seenDocs[doc]; done {
			return
		}
		seenDocs[doc] = struct{}{}
		for _, c := range doc.List {
			if match := reRawLaTeX.FindString(c.Text); match != "" {
				violations = append(violations, RuleViolation{
					RuleID:   RuleNoRawLaTeXInGoDoc,
					Severity: SeverityError,
					Line:     fset.Position(c.Pos()).Line,
					Message:  fmt.Sprintf("Go doc comment contains raw LaTeX token %q; use Unicode math", strings.TrimSpace(match)),
				})
			}
		}
	}

	type antiHitKey struct {
		lower string
		line  int
	}
	seenAnti := make(map[antiHitKey]struct{})
	checkIdent := func(ident *ast.Ident, kind string) {
		if ident == nil || ident.Name == "" || ident.Name == "_" || len(antiLookup) == 0 {
			return
		}
		lower := strings.ToLower(ident.Name)
		canonical, bad := antiLookup[lower]
		if !bad {
			return
		}
		line := fset.Position(ident.Pos()).Line
		key := antiHitKey{lower: lower, line: line}
		if _, dup := seenAnti[key]; dup {
			return
		}
		seenAnti[key] = struct{}{}
		violations = append(violations, RuleViolation{
			RuleID:   RuleAvoidAntiTerm,
			Severity: SeverityWarning,
			Line:     line,
			Message:  fmt.Sprintf("declared %s identifier %q matches avoided term %q", kind, ident.Name, canonical),
		})
	}

	checkDoc(file.Doc)

	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncDecl:
			checkDoc(node.Doc)
			if node.Recv == nil && strings.HasPrefix(node.Name.Name, "Test") {
				if match := reRFC2119TestName.FindStringSubmatch(node.Name.Name); len(match) > 1 {
					violations = append(violations, RuleViolation{
						RuleID:   RuleNoRFC2119InTestName,
						Severity: SeverityError,
						Line:     fset.Position(node.Name.Pos()).Line,
						Message:  fmt.Sprintf("test function %q contains RFC 2119 keyword %q; keep RFC 2119 keywords in sub-test names only", node.Name.Name, match[1]),
					})
				}
			}
			checkIdent(node.Name, "func")
		case *ast.GenDecl:
			checkDoc(node.Doc)
			for _, spec := range node.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					checkDoc(s.Doc)
					checkIdent(s.Name, "type")
				case *ast.ValueSpec:
					checkDoc(s.Doc)
					if node.Tok == token.VAR {
						for _, name := range s.Names {
							checkIdent(name, "var")
						}
					}
				}
			}
		case *ast.Field:
			checkDoc(node.Doc)
		case *ast.AssignStmt:
			if node.Tok == token.DEFINE {
				for _, lhs := range node.Lhs {
					if ident, ok := lhs.(*ast.Ident); ok {
						checkIdent(ident, "var")
					}
				}
			}
		}
		return true
	})

	return violations, nil
}

func buildAntiTermLookup(antiTerms []string) map[string]string {
	if len(antiTerms) == 0 {
		return nil
	}
	out := make(map[string]string, len(antiTerms))
	for _, raw := range antiTerms {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		out[strings.ToLower(trimmed)] = trimmed
	}
	return out
}

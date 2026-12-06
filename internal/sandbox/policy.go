package sandbox

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

var (
	// ErrDisallowedImport indicates sandboxed Go source imports a package outside the allowlist.
	ErrDisallowedImport = errors.New("disallowed import")
	// ErrSyntax indicates sandboxed Go source failed Go syntax parsing.
	ErrSyntax = errors.New("syntax error")
	// ErrTimeout indicates sandbox execution exceeded its configured timeout.
	ErrTimeout = errors.New("sandbox execution timed out")
)

var allowedStdlibImports = map[string]struct{}{
	"bufio":         {},
	"bytes":         {},
	"cmp":           {},
	"encoding/json": {},
	"errors":        {},
	"fmt":           {},
	"io":            {},
	"maps":          {},
	"math":          {},
	"math/bits":     {},
	"math/cmplx":    {},
	"math/rand":     {},
	"math/rand/v2":  {},
	"slices":        {},
	"sort":          {},
	"strconv":       {},
	"strings":       {},
	"time":          {},
}

var allowedMarkovImports = map[string]struct{}{
	"github.com/stephen-mcelhose/markov":         {},
	"github.com/stephen-mcelhose/markov/reduce":  {},
	"github.com/stephen-mcelhose/markov/solve":   {},
	"github.com/stephen-mcelhose/markov/infer":   {},
	"github.com/stephen-mcelhose/markov/control": {},
}

const gonumPrefix = "gonum.org/v1/gonum/"

// AllowedImport reports whether importPath is permitted inside the sandbox.
func AllowedImport(importPath string) bool {
	if importPath == "" {
		return false
	}
	if _, ok := allowedStdlibImports[importPath]; ok {
		return true
	}
	if _, ok := allowedMarkovImports[importPath]; ok {
		return true
	}
	if strings.HasPrefix(importPath, gonumPrefix) {
		rest := strings.TrimPrefix(importPath, gonumPrefix)
		if rest == "" || strings.Contains(rest, "..") {
			return false
		}
		for _, seg := range strings.Split(rest, "/") {
			if seg == "" || seg == "internal" {
				return false
			}
		}
		return true
	}
	return false
}

// ValidateImports parses src with go/parser (imports pass plus full syntax check)
// and rejects any import outside the sandbox allowlist.
func ValidateImports(src string) error {
	fset := token.NewFileSet()
	impFile, err := parser.ParseFile(fset, "main.go", src, parser.ImportsOnly)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSyntax, err)
	}
	for _, imp := range impFile.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return fmt.Errorf("%w: invalid import literal %s", ErrSyntax, imp.Path.Value)
		}
		if !AllowedImport(importPath) {
			return fmt.Errorf("%w: %q", ErrDisallowedImport, importPath)
		}
	}

	fullFile, err := parser.ParseFile(token.NewFileSet(), "main.go", src, 0)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSyntax, err)
	}
	for _, imp := range fullFile.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return fmt.Errorf("%w: invalid import literal %s", ErrSyntax, imp.Path.Value)
		}
		if !AllowedImport(importPath) {
			return fmt.Errorf("%w: %q", ErrDisallowedImport, importPath)
		}
	}
	return nil
}

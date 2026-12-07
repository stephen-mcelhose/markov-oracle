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
	// ErrDisallowedDirective indicates sandboxed Go source contains a forbidden Go compiler directive.
	ErrDisallowedDirective = errors.New("disallowed compiler directive")
	// ErrSyntax indicates sandboxed Go source failed Go syntax parsing.
	ErrSyntax = errors.New("syntax error")
	// ErrTimeout indicates sandbox execution exceeded its configured timeout.
	ErrTimeout = errors.New("sandbox execution timed out")
	// ErrCodeTooLarge indicates sandboxed Go source exceeds MaxCodeBytes.
	ErrCodeTooLarge = errors.New("sandbox source code exceeds size limit")
)

// MaxCodeBytes caps untrusted Go source length accepted by the sandbox.
const MaxCodeBytes = 256 * 1024

var allowedStdlibImports = map[string]struct{}{
	"bufio":         {},
	"bytes":         {},
	"cmp":           {},
	"encoding/json": {},
	"errors":        {},
	"fmt":           {},
	"io":            {},
	"log":           {},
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
			if seg == "" || seg == "." || seg == ".." || seg == "internal" {
				return false
			}
		}
		return true
	}
	return false
}

var disallowedDirectivePrefixes = []string{
	"//go:",
	"//+build",
	"//export ",
	"//export\t",
	"//line ",
	"/*line ",
}

// ValidateImports parses src with go/parser (full syntax + comments) and
// rejects any import outside the sandbox allowlist or forbidden compiler directive.
func ValidateImports(src string) error {
	if len(src) > MaxCodeBytes {
		return fmt.Errorf("%w: %d bytes > %d", ErrCodeTooLarge, len(src), MaxCodeBytes)
	}
	fset := token.NewFileSet()
	fullFile, err := parser.ParseFile(fset, "main.go", src, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSyntax, err)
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
	for _, cg := range fullFile.Comments {
		for _, c := range cg.List {
			trimmed := strings.TrimSpace(c.Text)
			for _, prefix := range disallowedDirectivePrefixes {
				if strings.HasPrefix(trimmed, prefix) {
					return fmt.Errorf("%w: %s", ErrDisallowedDirective, strings.TrimSpace(prefix))
				}
			}
		}
	}
	return nil
}

package leandag

import (
	"errors"
	"fmt"
	"strings"
)

// TheoremSlice partitions a real Lean 4 source file into the exact prefix
// before a target declaration, the target declaration itself, and the suffix
// after it so candidate proofs compile with 100% original file scope
// (imports, open namespaces, variables, sections, and prior private helpers).
type TheoremSlice struct {
	Prefix     string
	TargetDecl string
	Suffix     string
	LineStart  int
	LineEnd    int
}

// ExtractTheoremSlice splits a Lean 4 source file around the 1-indexed line
// range [lineStart, lineEnd] of a target declaration. If lineEnd <= 0, it
// extends to the end of the file.
func ExtractTheoremSlice(source string, lineStart, lineEnd int) (TheoremSlice, error) {
	if strings.TrimSpace(source) == "" {
		return TheoremSlice{}, errors.New("leandag/enrich: source MUST be non-empty")
	}
	if lineStart < 1 {
		return TheoremSlice{}, fmt.Errorf("leandag/enrich: lineStart (%d) MUST be >= 1", lineStart)
	}

	lines := strings.Split(source, "\n")
	if lineStart > len(lines) {
		return TheoremSlice{}, fmt.Errorf("leandag/enrich: lineStart (%d) exceeds file line count (%d)", lineStart, len(lines))
	}

	end := lineEnd
	if end <= 0 || end > len(lines) {
		end = len(lines)
	}
	if end < lineStart {
		return TheoremSlice{}, fmt.Errorf("leandag/enrich: lineEnd (%d) MUST be >= lineStart (%d)", end, lineStart)
	}

	prefix := strings.Join(lines[:lineStart-1], "\n")
	target := strings.Join(lines[lineStart-1:end], "\n")
	suffix := strings.Join(lines[end:], "\n")

	return TheoremSlice{
		Prefix:     prefix,
		TargetDecl: target,
		Suffix:     suffix,
		LineStart:  lineStart,
		LineEnd:    end,
	}, nil
}

// SubstituteCandidate splices candidateDecl in place of slice.TargetDecl while
// preserving the exact surrounding file prefix and suffix.
func SubstituteCandidate(slice TheoremSlice, candidateDecl string) (string, error) {
	if strings.TrimSpace(candidateDecl) == "" {
		return "", errors.New("leandag/enrich: candidateDecl MUST be non-empty")
	}

	var parts []string
	if slice.Prefix != "" {
		parts = append(parts, slice.Prefix)
	}
	parts = append(parts, strings.TrimRight(candidateDecl, "\n"))
	if slice.Suffix != "" {
		parts = append(parts, slice.Suffix)
	}
	return strings.Join(parts, "\n"), nil
}

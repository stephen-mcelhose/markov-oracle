package kb

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	reShapeHeader = regexp.MustCompile(`^markov:([A-Za-z0-9_]+)\s*$`)
	reTargetClass = regexp.MustCompile(`sh:targetClass\s+markov:([A-Za-z0-9_]+)`)
	reShPath      = regexp.MustCompile(`sh:path\s+(?:markov:)?([A-Za-z0-9_]+)`)
	reShMinCount  = regexp.MustCompile(`sh:minCount\s+(\d+)`)
	reShMaxCount  = regexp.MustCompile(`sh:maxCount\s+(\d+)`)
	reShPattern   = regexp.MustCompile(`sh:pattern\s+"((?:[^"\\]|\\.)*)"`)
	reShMessage   = regexp.MustCompile(`sh:message\s+"((?:[^"\\]|\\.)*)"`)
)

// ParseSHACLDir walks docsDir for all *.shacl.ttl files and returns a sorted
// slice of extracted ShapeConstraint nodes.
func ParseSHACLDir(docsDir, baseDir string) ([]ShapeConstraint, error) {
	var constraints []ShapeConstraint

	err := filepath.WalkDir(docsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".shacl.ttl") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("read SHACL file %q: %w", p, err)
		}
		sourceFile := p
		if baseDir != "" {
			if rel, relErr := filepath.Rel(baseDir, p); relErr == nil {
				sourceFile = filepath.ToSlash(rel)
			}
		} else {
			sourceFile = filepath.ToSlash(p)
		}
		parsed, err := ParseSHACL(sourceFile, string(raw))
		if err != nil {
			return err
		}
		constraints = append(constraints, parsed...)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(constraints, func(i, j int) bool { return constraints[i].ID < constraints[j].ID })
	return constraints, nil
}

// ParseSHACL scans a W3C SHACL Turtle document using the focused block scanner
// convention from markov/tools/surface, returning one ShapeConstraint per
// sh:property [ ... ] block.
func ParseSHACL(sourceFile, ttl string) ([]ShapeConstraint, error) {
	norm := strings.ReplaceAll(ttl, "\r\n", "\n")
	lines := strings.Split(norm, "\n")

	var (
		constraints    []ShapeConstraint
		curShapeName   string
		curTargetClass string
		inProp         bool
		curProp        *ShapeConstraint
		seenIDs        = make(map[string]int)
		shapeCount     int
	)

	cleanSource := filepath.ToSlash(sourceFile)

	for lineNum, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "@prefix") {
			continue
		}

		if !inProp {
			if m := reShapeHeader.FindStringSubmatch(line); m != nil {
				curShapeName = m[1]
				curTargetClass = ""
				shapeCount++
				continue
			}
		}
		if curShapeName == "" {
			continue
		}

		if strings.HasPrefix(line, "sh:property") && strings.Contains(line, "[") {
			if inProp {
				return nil, fmt.Errorf("%w: %s:%d: nested sh:property block", ErrInvalidSHACL, cleanSource, lineNum+1)
			}
			inProp = true
			curProp = &ShapeConstraint{
				ShapeName:   curShapeName,
				TargetClass: curTargetClass,
				SourceFile:  cleanSource,
			}
			continue
		}

		if inProp {
			if strings.HasPrefix(line, "]") {
				if curProp.Path == "" {
					return nil, fmt.Errorf("%w: %s:%d: sh:property block missing sh:path", ErrInvalidSHACL, cleanSource, lineNum+1)
				}
				baseID := fmt.Sprintf("urn:markov:shacl:%s.%s", curProp.ShapeName, curProp.Path)
				seenIDs[baseID]++
				if seenIDs[baseID] == 1 {
					curProp.ID = baseID
				} else {
					curProp.ID = fmt.Sprintf("%s.%d", baseID, seenIDs[baseID])
				}
				constraints = append(constraints, *curProp)
				curProp = nil
				inProp = false
				if strings.HasSuffix(line, ".") {
					curShapeName = ""
					curTargetClass = ""
				}
				continue
			}

			if m := reShPath.FindStringSubmatch(line); m != nil {
				curProp.Path = m[1]
			}
			if m := reShMinCount.FindStringSubmatch(line); m != nil {
				v, err := strconv.Atoi(m[1])
				if err != nil {
					return nil, fmt.Errorf("%w: %s:%d: invalid sh:minCount: %v", ErrInvalidSHACL, cleanSource, lineNum+1, err)
				}
				curProp.MinCount = &v
			}
			if m := reShMaxCount.FindStringSubmatch(line); m != nil {
				v, err := strconv.Atoi(m[1])
				if err != nil {
					return nil, fmt.Errorf("%w: %s:%d: invalid sh:maxCount: %v", ErrInvalidSHACL, cleanSource, lineNum+1, err)
				}
				curProp.MaxCount = &v
			}
			if m := reShPattern.FindStringSubmatch(line); m != nil {
				unescaped := unescapeTurtleString(m[1])
				if _, err := regexp.Compile(unescaped); err != nil {
					return nil, fmt.Errorf("%w: %s:%d: invalid sh:pattern %q: %v", ErrInvalidSHACL, cleanSource, lineNum+1, m[1], err)
				}
				curProp.Pattern = unescaped
			}
			if m := reShMessage.FindStringSubmatch(line); m != nil {
				curProp.Message = unescapeTurtleString(m[1])
			}
			continue
		}

		// Shape-level declarations outside sh:property [ ... ].
		if m := reTargetClass.FindStringSubmatch(line); m != nil {
			curTargetClass = m[1]
		}
		if m := reShPattern.FindStringSubmatch(line); m != nil {
			unescaped := unescapeTurtleString(m[1])
			if _, err := regexp.Compile(unescaped); err != nil {
				return nil, fmt.Errorf("%w: %s:%d: invalid shape sh:pattern %q: %v", ErrInvalidSHACL, cleanSource, lineNum+1, m[1], err)
			}
		}
		if strings.HasSuffix(line, ".") {
			curShapeName = ""
			curTargetClass = ""
		}
	}

	if inProp {
		return nil, fmt.Errorf("%w: %s: unclosed sh:property block", ErrInvalidSHACL, cleanSource)
	}
	if shapeCount == 0 {
		return nil, fmt.Errorf("%w: %s: no SHACL NodeShapes parsed", ErrInvalidSHACL, cleanSource)
	}

	sort.Slice(constraints, func(i, j int) bool { return constraints[i].ID < constraints[j].ID })
	return constraints, nil
}

func unescapeTurtleString(raw string) string {
	s := strings.ReplaceAll(raw, `\"`, `"`)
	s = strings.ReplaceAll(s, `\\`, `\`)
	return s
}

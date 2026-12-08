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
		sourceFile := filepath.ToSlash(p)
		if baseDir != "" {
			if rel, relErr := filepath.Rel(baseDir, p); relErr == nil {
				sourceFile = filepath.ToSlash(rel)
			}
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

type shaclParser struct {
	source         string
	constraints    []ShapeConstraint
	curShapeName   string
	curTargetClass string
	inProp         bool
	curProp        *ShapeConstraint
	seenIDs        map[string]int
	shapeCount     int
}

// ParseSHACL scans a W3C SHACL Turtle document using the focused block scanner
// convention from markov/tools/surface, returning one ShapeConstraint per
// sh:property [ ... ] block.
func ParseSHACL(sourceFile, ttl string) ([]ShapeConstraint, error) {
	norm := strings.ReplaceAll(ttl, "\r\n", "\n")
	p := &shaclParser{
		source:  filepath.ToSlash(sourceFile),
		seenIDs: make(map[string]int),
	}

	for lineNum, raw := range strings.Split(norm, "\n") {
		if err := p.processLine(lineNum+1, strings.TrimSpace(raw)); err != nil {
			return nil, err
		}
	}
	if p.inProp {
		return nil, fmt.Errorf("%w: %s: unclosed sh:property block", ErrInvalidSHACL, p.source)
	}
	if p.shapeCount == 0 {
		return nil, fmt.Errorf("%w: %s: no SHACL NodeShapes parsed", ErrInvalidSHACL, p.source)
	}

	sort.Slice(p.constraints, func(i, j int) bool { return p.constraints[i].ID < p.constraints[j].ID })
	return p.constraints, nil
}

func (p *shaclParser) processLine(lineNo int, line string) error {
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "@prefix") {
		return nil
	}
	if !p.inProp {
		if m := reShapeHeader.FindStringSubmatch(line); m != nil {
			p.curShapeName = m[1]
			p.curTargetClass = ""
			p.shapeCount++
			return nil
		}
	}
	if p.curShapeName == "" {
		return nil
	}

	if strings.HasPrefix(line, "sh:property") && strings.Contains(line, "[") {
		if p.inProp {
			return fmt.Errorf("%w: %s:%d: nested sh:property block", ErrInvalidSHACL, p.source, lineNo)
		}
		p.inProp = true
		p.curProp = &ShapeConstraint{
			ShapeName:   p.curShapeName,
			TargetClass: p.curTargetClass,
			SourceFile:  p.source,
		}
		return nil
	}
	if p.inProp {
		return p.parsePropertyLine(lineNo, line)
	}

	// Shape-level declarations outside sh:property [ ... ].
	if m := reTargetClass.FindStringSubmatch(line); m != nil {
		p.curTargetClass = m[1]
	}
	if m := reShPattern.FindStringSubmatch(line); m != nil {
		if _, err := regexp.Compile(unescapeTurtleString(m[1])); err != nil {
			return fmt.Errorf("%w: %s:%d: invalid shape sh:pattern %q: %w", ErrInvalidSHACL, p.source, lineNo, m[1], err)
		}
	}
	if strings.HasSuffix(line, ".") {
		p.curShapeName = ""
		p.curTargetClass = ""
	}
	return nil
}

func (p *shaclParser) parsePropertyLine(lineNo int, line string) error {
	if strings.HasPrefix(line, "]") {
		return p.closeProperty(lineNo, line)
	}
	if m := reShPath.FindStringSubmatch(line); m != nil {
		p.curProp.Path = m[1]
	}
	if m := reShMinCount.FindStringSubmatch(line); m != nil {
		v, err := strconv.Atoi(m[1])
		if err != nil {
			return fmt.Errorf("%w: %s:%d: invalid sh:minCount: %w", ErrInvalidSHACL, p.source, lineNo, err)
		}
		p.curProp.MinCount = &v
	}
	if m := reShMaxCount.FindStringSubmatch(line); m != nil {
		v, err := strconv.Atoi(m[1])
		if err != nil {
			return fmt.Errorf("%w: %s:%d: invalid sh:maxCount: %w", ErrInvalidSHACL, p.source, lineNo, err)
		}
		p.curProp.MaxCount = &v
	}
	if m := reShPattern.FindStringSubmatch(line); m != nil {
		unescaped := unescapeTurtleString(m[1])
		if _, err := regexp.Compile(unescaped); err != nil {
			return fmt.Errorf("%w: %s:%d: invalid sh:pattern %q: %w", ErrInvalidSHACL, p.source, lineNo, m[1], err)
		}
		p.curProp.Pattern = unescaped
	}
	if m := reShMessage.FindStringSubmatch(line); m != nil {
		p.curProp.Message = unescapeTurtleString(m[1])
	}
	return nil
}

func (p *shaclParser) closeProperty(lineNo int, line string) error {
	if p.curProp.Path == "" {
		return fmt.Errorf("%w: %s:%d: sh:property block missing sh:path", ErrInvalidSHACL, p.source, lineNo)
	}
	baseID := fmt.Sprintf("urn:markov:shacl:%s.%s", p.curProp.ShapeName, p.curProp.Path)
	p.seenIDs[baseID]++
	if p.seenIDs[baseID] == 1 {
		p.curProp.ID = baseID
	} else {
		p.curProp.ID = fmt.Sprintf("%s.%d", baseID, p.seenIDs[baseID])
	}
	p.constraints = append(p.constraints, *p.curProp)
	p.curProp = nil
	p.inProp = false
	if strings.HasSuffix(line, ".") {
		p.curShapeName = ""
		p.curTargetClass = ""
	}
	return nil
}

func unescapeTurtleString(raw string) string {
	s := strings.ReplaceAll(raw, `\"`, `"`)
	s = strings.ReplaceAll(s, `\\`, `\`)
	return s
}

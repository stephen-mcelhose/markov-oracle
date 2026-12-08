package kb

import (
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
	reFrontmatterKeyVal = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):\s+(.+)$`)
	reBacktickSpan      = regexp.MustCompile("`([^`\n]+)`")
	reLatexText         = regexp.MustCompile(`\\text\{([A-Za-z][A-Za-z0-9_.]*)\}`)
)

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

// unmarshalFrontmatter decodes YAML frontmatter. When strict YAML parsing fails
// only because an unquoted single-line prose value contains ": " (such as
// "// Output: assertions." in OKF Markdown files), it quotes those plain scalar
// lines and retries once.
func unmarshalFrontmatter(fmRaw string, out any) error {
	err := yaml.Unmarshal([]byte(fmRaw), out)
	if err == nil {
		return nil
	}
	sanitized, changed := quoteUnquotedColonScalars(fmRaw)
	if !changed {
		return err
	}
	if retryErr := yaml.Unmarshal([]byte(sanitized), out); retryErr == nil {
		return nil
	}
	return err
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
	tok := normalizeIdentifierToken(raw)
	if tok == "" {
		return nil, nil
	}

	if strings.HasPrefix(tok, "markov/") {
		if pid, ok := idx.pkgIDByName[strings.TrimPrefix(tok, "markov/")]; ok {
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
		chosen := idx.filterByHintPkg(sids, hintPkg, true)
		return idx.packageIDsForSymbols(chosen), chosen
	}
	if hintPkg != "" {
		if sids, ok := idx.symIDsByTail[tok]; ok {
			chosen := idx.filterByHintPkg(sids, hintPkg, false)
			if len(chosen) > 0 {
				return idx.packageIDsForSymbols(chosen), chosen
			}
		}
	}
	return nil, nil
}

func normalizeIdentifierToken(raw string) string {
	tok := strings.TrimSpace(raw)
	if paren := strings.IndexByte(tok, '('); paren != -1 {
		tok = tok[:paren]
	}
	tok = strings.TrimLeft(tok, "*&")
	tok = strings.TrimRight(tok, "/.,:;!?")
	tok = strings.TrimSpace(tok)
	if strings.ContainsAny(tok, " \t\n") {
		return ""
	}
	return tok
}

func (idx *surfaceIndex) filterByHintPkg(sids []string, hintPkg string, fallbackAll bool) []string {
	if hintPkg == "" || (fallbackAll && len(sids) <= 1) {
		return sids
	}
	var filtered []string
	for _, sid := range sids {
		if idx.pkgNameBySymID[sid] == hintPkg {
			filtered = append(filtered, sid)
		}
	}
	if len(filtered) > 0 || !fallbackAll {
		return filtered
	}
	return sids
}

func (idx *surfaceIndex) packageIDsForSymbols(sids []string) []string {
	var pids []string
	for _, sid := range sids {
		if pid := idx.pkgIDBySymID[sid]; pid != "" {
			pids = append(pids, pid)
		}
	}
	return pids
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

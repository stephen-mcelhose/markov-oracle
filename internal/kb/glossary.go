package kb

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
)

var (
	reTermHeading = regexp.MustCompile(`^\*\*([^*]+)\*\*:?\s*$`)
	reAvoidLine   = regexp.MustCompile(`^_Avoid_:\s*(.+)$`)
	reParenAlias  = regexp.MustCompile(`\(([^)]+)\)`)
)

// termSymbolAliases bridges canonical domain terms in CONTEXT.md whose names
// expand on the Go symbol identifier (for example, StationaryDistribution ->
// Stationary, CommunicatingClass -> StateClasses/ClassifyStates).
var termSymbolAliases = map[string][]string{
	"StationaryDistribution": {"Stationary", "MustStationary"},
	"CommunicatingClass":     {"StateClasses", "ClassifyStates"},
	"MeanFirstPassageTime":   {"MFPT", "MFPTToTarget", "MFPTDelta"},
	"FundamentalMatrix":      {"FundamentalMatrix", "AbsorbingFundamental"},
	"IndicatorMatrix":        {"IndicatorMatrix", "Partition.IndicatorMatrix"},
	"DistributorMatrix":      {"DistributorMatrix", "Partition.DistributorMatrix"},
	"CoarsestPartition":      {"reduce.CoarsestPartition", "control.MDP.CoarsestPartition"},
}

// ParseGlossaryFile reads CONTEXT.md from disk and extracts canonical domain
// Term and deduplicated AntiTerm nodes.
func ParseGlossaryFile(path string, surface *schema.SurfaceGraph, wikiPages []WikiPage) ([]Term, []AntiTerm, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read glossary %q: %w", path, err)
	}
	terms, antiTerms := ParseGlossary(string(raw), surface, wikiPages)
	return terms, antiTerms, nil
}

// ParseGlossary parses CONTEXT.md Markdown into deterministic Term and
// deduplicated AntiTerm slices, linking terms to matching SurfaceGraph symbols
// and WikiPages.
func ParseGlossary(content string, surface *schema.SurfaceGraph, wikiPages []WikiPage) ([]Term, []AntiTerm) {
	idx := newSurfaceIndex(surface)
	norm := strings.ReplaceAll(content, "\r\n", "\n")

	var (
		terms       []Term
		antiByID    = make(map[string]*AntiTerm)
		curCategory string
		curTerm     *Term
		defLines    []string
	)

	flush := func() {
		if curTerm == nil {
			return
		}
		curTerm.Definition = strings.TrimSpace(strings.Join(defLines, " "))
		curTerm.AvoidTerms = sortedUnique(curTerm.AvoidTerms)
		curTerm.MapsToSymbols = matchTermSymbols(curTerm.Name, idx)
		curTerm.MapsToWiki = matchTermWiki(curTerm.Name, wikiPages)
		terms = append(terms, *curTerm)
		curTerm = nil
		defLines = nil
	}

	for _, rawLine := range strings.Split(norm, "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "### ") {
			flush()
			curCategory = strings.TrimSpace(strings.TrimPrefix(line, "### "))
			continue
		}
		if strings.HasPrefix(line, "## ") {
			flush()
			continue
		}
		if m := reTermHeading.FindStringSubmatch(line); m != nil {
			flush()
			name := strings.TrimSpace(m[1])
			primary := primaryTermIdentifier(name)
			slug := toKebabSlug(primary)
			curTerm = &Term{
				ID:       "urn:markov:term:" + slug,
				Name:     name,
				Category: curCategory,
			}
			continue
		}
		if curTerm == nil || line == "" {
			continue
		}
		if m := reAvoidLine.FindStringSubmatch(line); m != nil {
			recordAvoidTerms(curTerm, m[1], antiByID)
			continue
		}
		defLines = append(defLines, line)
	}
	flush()

	sort.Slice(terms, func(i, j int) bool { return terms[i].ID < terms[j].ID })

	antiTerms := make([]AntiTerm, 0, len(antiByID))
	for _, at := range antiByID {
		at.AvoidedBy = sortedUnique(at.AvoidedBy)
		antiTerms = append(antiTerms, *at)
	}
	sort.Slice(antiTerms, func(i, j int) bool { return antiTerms[i].ID < antiTerms[j].ID })

	return terms, antiTerms
}

func recordAvoidTerms(curTerm *Term, rawCSV string, antiByID map[string]*AntiTerm) {
	for _, part := range strings.Split(rawCSV, ",") {
		avoid := strings.TrimSpace(part)
		if avoid == "" {
			continue
		}
		curTerm.AvoidTerms = append(curTerm.AvoidTerms, avoid)
		antiID := "urn:markov:antiterm:" + toKebabSlug(avoid)
		at, exists := antiByID[antiID]
		if !exists {
			at = &AntiTerm{ID: antiID, Name: avoid}
			antiByID[antiID] = at
		}
		at.AvoidedBy = append(at.AvoidedBy, curTerm.ID)
	}
}

func primaryTermIdentifier(name string) string {
	if paren := strings.IndexByte(name, '('); paren != -1 {
		return strings.TrimSpace(name[:paren])
	}
	return strings.TrimSpace(name)
}

func matchTermSymbols(termName string, idx *surfaceIndex) []string {
	if idx == nil || len(idx.pkgIDByName) == 0 {
		return nil
	}
	primary := primaryTermIdentifier(termName)
	var syms []string

	_, direct := idx.resolveToken(primary, "")
	syms = append(syms, direct...)

	if aliases, ok := termSymbolAliases[primary]; ok {
		for _, alias := range aliases {
			_, matched := idx.resolveToken(alias, "")
			syms = append(syms, matched...)
		}
	}

	if m := reParenAlias.FindStringSubmatch(termName); m != nil {
		for _, tok := range strings.FieldsFunc(m[1], func(r rune) bool {
			return r == ' ' || r == '/' || r == ',' || r == '$'
		}) {
			if len(tok) >= 2 {
				_, matched := idx.resolveToken(tok, "")
				syms = append(syms, matched...)
			}
		}
	}

	return sortedUnique(syms)
}

func matchTermWiki(termName string, pages []WikiPage) []string {
	if len(pages) == 0 {
		return nil
	}
	primary := primaryTermIdentifier(termName)
	kebab := toKebabSlug(primary)
	lowerPrimary := strings.ToLower(primary)

	var candidates []string
	candidates = append(candidates, kebab, lowerPrimary)
	if m := reParenAlias.FindStringSubmatch(termName); m != nil {
		for _, part := range strings.Split(m[1], "/") {
			if s := toKebabSlug(part); len(s) >= 3 {
				candidates = append(candidates, s)
			}
		}
	}

	var matched []string
	for _, p := range pages {
		if p.PageType == "structural" {
			continue
		}
		slugBase := p.Slug
		if slash := strings.LastIndexByte(slugBase, '/'); slash != -1 {
			slugBase = slugBase[slash+1:]
		}
		hit := false
		for _, tag := range p.Tags {
			lt := strings.ToLower(tag)
			for _, cand := range candidates {
				if lt == cand {
					hit = true
					break
				}
			}
			if hit {
				break
			}
		}
		if !hit {
			for _, cand := range candidates {
				if len(cand) >= 4 && (slugBase == cand || strings.Contains(slugBase, cand)) {
					hit = true
					break
				}
			}
		}
		if hit {
			matched = append(matched, p.ID)
		}
	}

	return sortedUnique(matched)
}

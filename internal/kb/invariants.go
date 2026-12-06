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
	reInvGroupHeading   = regexp.MustCompile(`^##\s+\d+\.\s+(.+)$`)
	reInvSectionHeading = regexp.MustCompile(`^###\s+(\d+\.\d+)\s+(.+)$`)
	reDisplayMath       = regexp.MustCompile(`\$\$([\s\S]*?)\$\$`)
	rePkgHint           = regexp.MustCompile("`markov/([a-z0-9]+)`")
)

// ParseInvariantsFile reads docs/invariants/invariants.md from disk and
// extracts numbered InvariantSection nodes.
func ParseInvariantsFile(path string, surface *schema.SurfaceGraph) ([]InvariantSection, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read invariants %q: %w", path, err)
	}
	return ParseInvariants(string(raw), surface), nil
}

// ParseInvariants parses numbered invariant sections (### 1.1 .. ### 4.2) from
// invariants.md and links them to governed symbols and invariants from surface.
func ParseInvariants(content string, surface *schema.SurfaceGraph) []InvariantSection {
	idx := newSurfaceIndex(surface)
	norm := strings.ReplaceAll(content, "\r\n", "\n")

	var (
		sections     []InvariantSection
		groupPkg     string
		groupHeading string
		cur          *InvariantSection
		curBodyLines []string
	)

	flush := func() {
		if cur == nil {
			return
		}
		body := strings.TrimSpace(strings.Join(curBodyLines, "\n"))
		cur.Formula = extractInvariantFormula(body)
		cur.GovernsSymbols, cur.GovernsInvariants = linkInvariantSection(cur, groupHeading, body, idx)
		sections = append(sections, *cur)
		cur = nil
		curBodyLines = nil
	}

	for _, rawLine := range strings.Split(norm, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if m := reInvGroupHeading.FindStringSubmatch(trimmed); m != nil {
			flush()
			groupHeading = m[1]
			groupPkg = inferPackageFromHeading(groupHeading)
			continue
		}
		if m := reInvSectionHeading.FindStringSubmatch(trimmed); m != nil {
			flush()
			secNum := m[1]
			title := strings.TrimSpace(m[2])
			pkg := inferPackageFromHeading(title)
			if pkg == "" {
				pkg = groupPkg
			}
			if pkg == "" {
				pkg = "cross-package"
			}
			cur = &InvariantSection{
				ID:                 "urn:markov:invsec:" + secNum,
				SectionNumber:      secNum,
				Title:              title,
				Package:            pkg,
				PropertyTestPrefix: "TestProperty_" + strings.ReplaceAll(secNum, ".", "_") + "_",
			}
			continue
		}
		if trimmed == "---" {
			continue
		}
		if cur != nil {
			curBodyLines = append(curBodyLines, rawLine)
		}
	}
	flush()

	sort.Slice(sections, func(i, j int) bool { return sections[i].ID < sections[j].ID })
	return sections
}

func inferPackageFromHeading(heading string) string {
	if m := rePkgHint.FindStringSubmatch(heading); m != nil {
		return m[1]
	}
	if strings.Contains(heading, "`markov`") {
		return "markov"
	}
	for _, pkg := range []string{"reduce", "solve", "infer", "control"} {
		if strings.Contains(heading, "`"+pkg+"`") {
			return pkg
		}
	}
	return ""
}

func extractInvariantFormula(body string) string {
	matches := reDisplayMath.FindAllStringSubmatch(body, -1)
	if len(matches) > 0 {
		parts := make([]string, 0, len(matches))
		for _, m := range matches {
			expr := strings.TrimSpace(m[1])
			if expr != "" {
				parts = append(parts, "$$"+expr+"$$")
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return strings.TrimSpace(body)
}

func linkInvariantSection(sec *InvariantSection, groupHeading, body string, idx *surfaceIndex) (symIDs, invIDs []string) {
	if idx == nil || len(idx.pkgIDByName) == 0 {
		return nil, nil
	}

	hintPkg := sec.Package
	if hintPkg == "cross-package" {
		hintPkg = ""
	}

	_, bodySyms := idx.extractMentions(sec.Title+"\n"+body, hintPkg)
	_, groupSyms := idx.extractMentions(groupHeading, hintPkg)
	allSyms := sortedUnique(append(bodySyms, groupSyms...))

	// Also match prose domain hints for sections that describe symbols without
	// backticks (such as section 4.2 Solver Consistency).
	lowerText := strings.ToLower(sec.Title + " " + body)
	proseHints := []struct {
		needle string
		symbol string
	}{
		{"row stochastic", "markov.NewKernel"},
		{"distribution", "markov.NewDistribution"},
		{"indicator matrix", "markov.Partition.IndicatorMatrix"},
		{"distributor matrix", "markov.Partition.DistributorMatrix"},
		{"excursion reward", "reduce.TraceReward"},
		{"lumpability residual", "reduce.LumpabilityResidual"},
		{"stationary", "solve.Stationary"},
		{"fundamental matrix", "solve.FundamentalMatrix"},
		{"absorbing", "solve.AbsorbingFundamental"},
		{"entropy rate", "solve.EntropyRate"},
	}
	for _, h := range proseHints {
		if strings.Contains(lowerText, h.needle) {
			if _, matched := idx.resolveToken(h.symbol, hintPkg); len(matched) > 0 {
				allSyms = append(allSyms, matched...)
			}
		}
	}
	allSyms = sortedUnique(allSyms)

	secKeywords := significantWords(sec.Title + " " + body)
	var matchedInvs []string
	var fallbackInvs []string

	for _, sid := range allSyms {
		for _, inv := range idx.invsBySymID[sid] {
			fallbackInvs = append(fallbackInvs, inv.ID)
			invWords := significantWords(inv.Name + " " + inv.ID)
			if overlapCount(secKeywords, invWords) > 0 {
				matchedInvs = append(matchedInvs, inv.ID)
			}
		}
	}
	if len(matchedInvs) == 0 {
		matchedInvs = fallbackInvs
	}
	return allSyms, sortedUnique(matchedInvs)
}

func significantWords(s string) map[string]struct{} {
	stop := map[string]struct{}{
		"the": {}, "and": {}, "for": {}, "with": {}, "that": {}, "this": {},
		"from": {}, "any": {}, "all": {}, "must": {}, "valid": {}, "matrix": {},
		"markov": {}, "reduce": {}, "solve": {}, "infer": {}, "control": {},
		"urn": {}, "inv": {},
	}
	out := make(map[string]struct{})
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z')
	}) {
		if len(w) < 4 {
			continue
		}
		if _, skip := stop[w]; skip {
			continue
		}
		out[w] = struct{}{}
	}
	return out
}

func overlapCount(a, b map[string]struct{}) int {
	n := 0
	for k := range a {
		if _, ok := b[k]; ok {
			n++
		}
	}
	return n
}

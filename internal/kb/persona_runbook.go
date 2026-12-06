package kb

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
)

type personaFrontmatter struct {
	Type        string   `yaml:"type"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Stage       string   `yaml:"stage"`
	Resource    string   `yaml:"resource"`
	Tags        []string `yaml:"tags"`
	Timestamp   string   `yaml:"timestamp"`
}

type runbookFrontmatter struct {
	Type        string   `yaml:"type"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Resource    string   `yaml:"resource"`
	Tags        []string `yaml:"tags"`
	Timestamp   string   `yaml:"timestamp"`
}

var (
	reMaximLine    = regexp.MustCompile(`^(\d+)\.\s+\*\*([^*]+)\*\*:?\s*(.+)$`)
	reTableSepCell = regexp.MustCompile(`^:?-{2,}:?$`)
)

// ParsePersonasDir reads all Markdown persona documents in personasDir and
// returns them sorted by ID.
func ParsePersonasDir(personasDir string, surface *schema.SurfaceGraph) ([]Persona, error) {
	entries, err := os.ReadDir(personasDir)
	if err != nil {
		return nil, fmt.Errorf("read personas dir %q: %w", personasDir, err)
	}
	idx := newSurfaceIndex(surface)
	var personas []Persona
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		p := filepath.Join(personasDir, entry.Name())
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read persona %q: %w", p, err)
		}
		slug := strings.TrimSuffix(entry.Name(), ".md")
		persona, err := parsePersonaWithIndex(slug, string(raw), idx)
		if err != nil {
			return nil, err
		}
		personas = append(personas, persona)
	}
	sort.Slice(personas, func(i, j int) bool { return personas[i].ID < personas[j].ID })
	return personas, nil
}

// ParsePersona parses a single OKF persona document, extracting frontmatter,
// section 3 Vocabulary Bridge table rows, and section 4 numbered Situational
// Maxims linked to SurfaceGraph packages and symbols.
func ParsePersona(slug, content string, surface *schema.SurfaceGraph) (Persona, error) {
	return parsePersonaWithIndex(slug, content, newSurfaceIndex(surface))
}

func parsePersonaWithIndex(slug, content string, idx *surfaceIndex) (Persona, error) {
	fmRaw, body, hasFM, err := splitFrontmatter(content)
	if err != nil {
		return Persona{}, fmt.Errorf("%w: persona %s: %v", ErrInvalidFrontmatter, slug, err)
	}
	if !hasFM {
		return Persona{}, fmt.Errorf("%w: persona %s missing OKF frontmatter", ErrInvalidFrontmatter, slug)
	}

	var fm personaFrontmatter
	if err := unmarshalFrontmatter(fmRaw, &fm); err != nil {
		return Persona{}, fmt.Errorf("%w: persona %s: %v", ErrInvalidFrontmatter, slug, err)
	}

	cleanSlug := strings.TrimSuffix(strings.TrimSpace(slug), ".md")
	persona := Persona{
		ID:          "urn:markov:persona:" + cleanSlug,
		Title:       strings.TrimSpace(fm.Title),
		Stage:       strings.TrimSpace(fm.Stage),
		Description: strings.TrimSpace(fm.Description),
	}

	sections := splitLevel2Sections(body)
	for _, sec := range sections {
		lowerHeading := strings.ToLower(sec.heading)
		switch {
		case strings.Contains(lowerHeading, "vocabulary bridge"):
			persona.VocabularyBridge = parseVocabularyBridge(sec.body, idx)
		case strings.Contains(lowerHeading, "situational maxims"):
			persona.Maxims = parseSituationalMaxims(cleanSlug, persona.ID, sec.body, persona.VocabularyBridge, idx)
		}
	}

	// If Vocabulary Bridge appeared after Situational Maxims, enrich maxims now.
	if len(persona.VocabularyBridge) > 0 && len(persona.Maxims) > 0 {
		enrichMaximsFromBridge(persona.Maxims, persona.VocabularyBridge)
	}

	sort.Slice(persona.Maxims, func(i, j int) bool { return persona.Maxims[i].Number < persona.Maxims[j].Number })
	return persona, nil
}

// ParseRunbooksDir reads all Markdown runbook documents in runbooksDir and
// returns them sorted by ID.
func ParseRunbooksDir(runbooksDir string, surface *schema.SurfaceGraph) ([]Runbook, error) {
	entries, err := os.ReadDir(runbooksDir)
	if err != nil {
		return nil, fmt.Errorf("read runbooks dir %q: %w", runbooksDir, err)
	}
	idx := newSurfaceIndex(surface)
	var runbooks []Runbook
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		p := filepath.Join(runbooksDir, entry.Name())
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read runbook %q: %w", p, err)
		}
		slug := strings.TrimSuffix(entry.Name(), ".md")
		rb, err := parseRunbookWithIndex(slug, string(raw), idx)
		if err != nil {
			return nil, err
		}
		runbooks = append(runbooks, rb)
	}
	sort.Slice(runbooks, func(i, j int) bool { return runbooks[i].ID < runbooks[j].ID })
	return runbooks, nil
}

// ParseRunbook parses a single OKF runbook document, extracting frontmatter,
// key operational sections, and referenced SurfaceGraph packages/symbols.
func ParseRunbook(slug, content string, surface *schema.SurfaceGraph) (Runbook, error) {
	return parseRunbookWithIndex(slug, content, newSurfaceIndex(surface))
}

func parseRunbookWithIndex(slug, content string, idx *surfaceIndex) (Runbook, error) {
	fmRaw, body, hasFM, err := splitFrontmatter(content)
	if err != nil {
		return Runbook{}, fmt.Errorf("%w: runbook %s: %v", ErrInvalidFrontmatter, slug, err)
	}
	if !hasFM {
		return Runbook{}, fmt.Errorf("%w: runbook %s missing OKF frontmatter", ErrInvalidFrontmatter, slug)
	}

	var fm runbookFrontmatter
	if err := unmarshalFrontmatter(fmRaw, &fm); err != nil {
		return Runbook{}, fmt.Errorf("%w: runbook %s: %v", ErrInvalidFrontmatter, slug, err)
	}

	cleanSlug := strings.TrimSuffix(strings.TrimSpace(slug), ".md")
	rb := Runbook{
		ID:          "urn:markov:runbook:" + cleanSlug,
		Title:       strings.TrimSpace(fm.Title),
		Description: strings.TrimSpace(fm.Description),
	}

	for _, sec := range splitLevel2Sections(body) {
		lower := strings.ToLower(sec.heading)
		switch {
		case strings.Contains(lower, "when to use"):
			rb.WhenToUse = sec.body
		case strings.Contains(lower, "precondition"):
			rb.Preconditions = sec.body
		case strings.Contains(lower, "procedure") || strings.Contains(lower, "step"):
			rb.Steps = sec.body
		case strings.Contains(lower, "verification"):
			rb.Verification = sec.body
		}
	}

	rb.CoversPackages, rb.CoversSymbols = idx.extractMentions(body, "")
	return rb, nil
}

type mdSection struct {
	heading string
	body    string
}

// splitLevel2Sections splits Markdown into "## " sections while ignoring
// headings inside fenced code blocks (such as embedded document templates).
func splitLevel2Sections(body string) []mdSection {
	var (
		sections []mdSection
		curHead  string
		curLines []string
		inFence  bool
		inSec    bool
	)

	flush := func() {
		if !inSec {
			return
		}
		sections = append(sections, mdSection{
			heading: curHead,
			body:    strings.TrimSpace(strings.Join(curLines, "\n")),
		})
		curLines = nil
	}

	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			if inSec {
				curLines = append(curLines, line)
			}
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "## ") {
			flush()
			curHead = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			inSec = true
			continue
		}
		if inSec {
			curLines = append(curLines, line)
		}
	}
	flush()
	return sections
}

func parseVocabularyBridge(sectionBody string, idx *surfaceIndex) []VocabularyBridgeRow {
	var rows []VocabularyBridgeRow
	headerSeen := false

	for _, rawLine := range strings.Split(sectionBody, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitTableRow(line)
		if len(cells) < 3 {
			continue
		}
		if isTableSeparatorRow(cells) {
			continue
		}
		if !headerSeen {
			headerSeen = true
			continue
		}
		pkgs, syms := idx.extractMentions(cells[2], "")
		rows = append(rows, VocabularyBridgeRow{
			Symptom:           cells[0],
			MathObject:        cells[1],
			Operators:         cells[2],
			AppliesToPackages: pkgs,
			AppliesToSymbols:  syms,
		})
	}
	return rows
}

func splitTableRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	parts := strings.Split(trimmed, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func isTableSeparatorRow(cells []string) bool {
	for _, c := range cells {
		if !reTableSepCell.MatchString(strings.ReplaceAll(c, " ", "")) {
			return false
		}
	}
	return len(cells) > 0
}

func parseSituationalMaxims(personaSlug, personaID, sectionBody string, bridge []VocabularyBridgeRow, idx *surfaceIndex) []SituationalMaxim {
	var maxims []SituationalMaxim
	for _, rawLine := range strings.Split(sectionBody, "\n") {
		line := strings.TrimSpace(rawLine)
		m := reMaximLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		num, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		name := strings.TrimSpace(m[2])
		guidance := cleanGuidanceText(m[3])
		pkgs, syms := idx.extractMentions(line, "")

		maxim := SituationalMaxim{
			ID:                fmt.Sprintf("urn:markov:maxim:%s:%d", personaSlug, num),
			PersonaID:         personaID,
			Number:            num,
			Name:              name,
			TriggerSymptom:    extractWhenClause(guidance),
			Guidance:          guidance,
			AppliesToPackages: pkgs,
			AppliesToSymbols:  syms,
		}
		maxims = append(maxims, maxim)
	}

	if len(bridge) > 0 {
		enrichMaximsFromBridge(maxims, bridge)
	}
	return maxims
}

func enrichMaximsFromBridge(maxims []SituationalMaxim, bridge []VocabularyBridgeRow) {
	for i := range maxims {
		m := &maxims[i]
		bestIdx := -1
		bestScore := 0

		symSet := toStringSet(m.AppliesToSymbols)
		pkgSet := toStringSet(m.AppliesToPackages)

		for j, row := range bridge {
			score := 0
			for _, s := range row.AppliesToSymbols {
				if _, ok := symSet[s]; ok {
					score += 10
				}
			}
			for _, p := range row.AppliesToPackages {
				if _, ok := pkgSet[p]; ok {
					score++
				}
			}
			// Fallback token matching when surface graph is nil.
			if score == 0 && len(row.AppliesToSymbols) == 0 {
				for _, tok := range reBacktickSpan.FindAllStringSubmatch(row.Operators, -1) {
					if strings.Contains(m.Name, tok[1]) || strings.Contains(m.Guidance, tok[1]) {
						score += 10
					}
				}
			}
			if score > bestScore {
				bestScore = score
				bestIdx = j
			}
		}

		if bestIdx >= 0 && bestScore >= 10 {
			row := bridge[bestIdx]
			m.TriggerSymptom = row.Symptom
			m.MathObject = row.MathObject
			m.AppliesToPackages = sortedUnique(append(m.AppliesToPackages, row.AppliesToPackages...))
			m.AppliesToSymbols = sortedUnique(append(m.AppliesToSymbols, row.AppliesToSymbols...))
		}
	}
}

func cleanGuidanceText(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		prev := s
		s = strings.TrimSpace(s)
		if len(s) >= 2 && s[0] == '*' && s[len(s)-1] == '*' {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
		if s == prev {
			break
		}
	}
	return s
}

func extractWhenClause(guidance string) string {
	if !strings.HasPrefix(guidance, "When ") {
		return ""
	}
	if comma := strings.IndexByte(guidance, ','); comma > 0 {
		return strings.TrimSpace(guidance[:comma])
	}
	return guidance
}

func toStringSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		out[item] = struct{}{}
	}
	return out
}

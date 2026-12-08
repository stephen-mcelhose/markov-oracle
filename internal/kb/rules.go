package kb

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
)

var (
	reModMustNot   = regexp.MustCompile(`\bMUST\s+NOT\b`)
	reModMust      = regexp.MustCompile(`\bMUST\b`)
	reModShouldNot = regexp.MustCompile(`\bSHOULD\s+NOT\b`)
	reModShould    = regexp.MustCompile(`\bSHOULD\b`)
	reModMay       = regexp.MustCompile(`\bMAY\b`)

	reNumberedRule = regexp.MustCompile(`^(\d+)\.\s+(.+)$`)
	reBulletRule   = regexp.MustCompile(`^[-*]\s+(.+)$`)
	reLeadingBold  = regexp.MustCompile(`^\*\*([^*]+)\*\*:?\s*(.*)$`)
)

type workspaceRuleFrontmatter struct {
	Description string `yaml:"description"`
	AlwaysApply bool   `yaml:"alwaysApply"`
}

// ClassifyModality classifies the normative RFC 2119 strength of rule text
// using strict precedence: MUST NOT before MUST, SHOULD NOT before SHOULD,
// MAY, else INFO. Matching is case-sensitive per RFC 2119.
func ClassifyModality(text string) RuleModality {
	switch {
	case reModMustNot.MatchString(text):
		return ModalityMustNot
	case reModMust.MatchString(text):
		return ModalityMust
	case reModShouldNot.MatchString(text):
		return ModalityShouldNot
	case reModShould.MatchString(text):
		return ModalityShould
	case reModMay.MatchString(text):
		return ModalityMay
	default:
		return ModalityInfo
	}
}

// ParseAgentsRulesFile reads an AGENTS.md file from disk and extracts
// deterministic Rule nodes.
func ParseAgentsRulesFile(path, source string, surface *schema.SurfaceGraph) ([]Rule, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read rules file %q: %w", path, err)
	}
	return ParseAgentsRules(source, string(raw), surface), nil
}

type agentsRuleParser struct {
	source       string
	sourceSlug   string
	isWikiAgents bool
	idx          *surfaceIndex
	rules        []Rule
	seqByCat     map[string]int
	curH2        string
	curH3        string
	inFence      bool
	itemLines    []string
	proseLines   []string
	hasItems     bool
}

// ParseAgentsRules parses AGENTS.md or docs/wiki/AGENTS.md into deterministic
// Rule nodes with RFC 2119 modalities and explicit scopes.
func ParseAgentsRules(source, content string, surface *schema.SurfaceGraph) []Rule {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	isWikiAgents := strings.Contains(strings.ToLower(source), "wiki")
	sourceSlug := "agents"
	if isWikiAgents {
		sourceSlug = "wiki-agents"
	} else if s := toKebabSlug(strings.TrimSuffix(filepath.Base(source), ".md")); s != "" && s != "agents" {
		sourceSlug = s
	}

	p := &agentsRuleParser{
		source:       source,
		sourceSlug:   sourceSlug,
		isWikiAgents: isWikiAgents,
		idx:          newSurfaceIndex(surface),
		seqByCat:     make(map[string]int),
	}
	for _, rawLine := range strings.Split(norm, "\n") {
		p.processLine(rawLine)
	}
	p.flushSection()

	sort.Slice(p.rules, func(i, j int) bool { return p.rules[i].ID < p.rules[j].ID })
	return p.rules
}

func (p *agentsRuleParser) skipSection() bool {
	lh2 := strings.ToLower(p.curH2)
	lh3 := strings.ToLower(p.curH3)
	return strings.Contains(lh2, "page map") ||
		strings.Contains(lh2, "domain") ||
		strings.Contains(lh3, "structure")
}

func (p *agentsRuleParser) currentCategory() string {
	if p.curH3 != "" {
		return p.curH2 + " / " + p.curH3
	}
	return p.curH2
}

func (p *agentsRuleParser) emitRule(rawBody string) {
	body := strings.TrimSpace(rawBody)
	if body == "" || p.curH2 == "" || p.skipSection() {
		return
	}
	cat := p.currentCategory()
	catSlug := toKebabSlug(cat)
	p.seqByCat[catSlug]++
	seq := p.seqByCat[catSlug]

	scope := classifyRuleScope(p.isWikiAgents, p.curH2, p.curH3, body)
	pkgs, syms := p.idx.extractMentions(body, "")
	targets := sortedUnique(append(pkgs, syms...))

	p.rules = append(p.rules, Rule{
		ID:             fmt.Sprintf("urn:markov:rule:%s:%s:%d", p.sourceSlug, catSlug, seq),
		Source:         p.source,
		Category:       cat,
		Modality:       ClassifyModality(body),
		Title:          deriveRuleTitle(body),
		Body:           body,
		Scope:          scope,
		GovernsTargets: targets,
	})
}

func (p *agentsRuleParser) flushItem() {
	if len(p.itemLines) > 0 {
		p.emitRule(strings.Join(p.itemLines, "\n"))
		p.itemLines = nil
	}
}

func (p *agentsRuleParser) flushSection() {
	p.flushItem()
	if !p.hasItems && len(p.proseLines) > 0 {
		p.emitRule(strings.Join(p.proseLines, " "))
	}
	p.proseLines = nil
	p.hasItems = false
}

func (p *agentsRuleParser) processLine(rawLine string) {
	trimmed := strings.TrimSpace(rawLine)
	if strings.HasPrefix(trimmed, "```") {
		p.inFence = !p.inFence
		return
	}
	if p.inFence {
		return
	}
	if strings.HasPrefix(trimmed, "## ") {
		p.flushSection()
		p.curH2 = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
		p.curH3 = ""
		return
	}
	if strings.HasPrefix(trimmed, "### ") {
		p.flushSection()
		p.curH3 = strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
		return
	}
	if p.curH2 == "" || p.skipSection() || trimmed == "" || trimmed == "---" {
		return
	}

	// Indented lines continue an active list item unless this is a tabbed
	// top-level numbered list (such as AGENTS.md's DAG Order List).
	isIndented := strings.HasPrefix(rawLine, "  ") || strings.HasPrefix(rawLine, "\t")
	if isIndented && len(p.itemLines) > 0 && !reNumberedRule.MatchString(trimmed) {
		p.itemLines = append(p.itemLines, trimmed)
		return
	}
	if m := reNumberedRule.FindStringSubmatch(trimmed); m != nil {
		p.flushItem()
		p.hasItems = true
		p.itemLines = []string{strings.TrimSpace(m[2])}
		return
	}
	if m := reBulletRule.FindStringSubmatch(trimmed); m != nil && !isIndented {
		p.flushItem()
		p.hasItems = true
		p.itemLines = []string{strings.TrimSpace(m[1])}
		return
	}
	if !p.hasItems && !strings.HasPrefix(trimmed, "|") && !strings.HasPrefix(trimmed, "# ") {
		p.proseLines = append(p.proseLines, trimmed)
	}
}

// ParseRuleDir loads all *.mdc and *.md workspace rule files from ruleDir.
// If ruleDir does not exist, it returns nil, nil so optional directories do
// not fail ingestion.
func ParseRuleDir(ruleDir string, surface *schema.SurfaceGraph) ([]Rule, error) {
	entries, err := os.ReadDir(ruleDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read rule dir %q: %w", ruleDir, err)
	}

	idx := newSurfaceIndex(surface)
	var rules []Rule
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".mdc") && !strings.HasSuffix(name, ".md") {
			continue
		}
		p := filepath.Join(ruleDir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read workspace rule %q: %w", p, err)
		}
		parsed, err := parseWorkspaceRuleWithIndex(name, string(raw), idx)
		if err != nil {
			return nil, err
		}
		rules = append(rules, parsed...)
	}

	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return rules, nil
}

// ParseWorkspaceRuleFile parses one workspace rule document (such as a Cursor
// .mdc file with optional YAML frontmatter) into deterministic Rule nodes.
func ParseWorkspaceRuleFile(filename, content string, surface *schema.SurfaceGraph) ([]Rule, error) {
	return parseWorkspaceRuleWithIndex(filename, content, newSurfaceIndex(surface))
}

func parseWorkspaceRuleWithIndex(filename, content string, idx *surfaceIndex) ([]Rule, error) {
	fmRaw, body, hasFM, err := splitFrontmatter(content)
	if err != nil {
		return nil, fmt.Errorf("%w: rule %s: %w", ErrInvalidFrontmatter, filename, err)
	}

	var fm workspaceRuleFrontmatter
	if hasFM {
		if err := unmarshalFrontmatter(fmRaw, &fm); err != nil {
			return nil, fmt.Errorf("%w: rule %s: %w", ErrInvalidFrontmatter, filename, err)
		}
	}

	base := filepath.Base(filename)
	stem := strings.TrimSuffix(strings.TrimSuffix(base, ".mdc"), ".md")
	stemSlug := toKebabSlug(stem)
	source := "workspace/" + base

	sections := splitLevel2Sections(body)
	var rules []Rule

	if len(sections) == 0 {
		trimmed := strings.TrimSpace(body)
		if trimmed == "" {
			return nil, nil
		}
		title := firstMarkdownHeading(trimmed)
		if title == "" {
			title = strings.TrimSpace(fm.Description)
		}
		if title == "" {
			title = stem
		}
		pkgs, syms := idx.extractMentions(trimmed, "")
		rules = append(rules, Rule{
			ID:             fmt.Sprintf("urn:markov:rule:workspace:%s:1", stemSlug),
			Source:         source,
			Category:       stem,
			Modality:       ClassifyModality(trimmed),
			Title:          title,
			Body:           trimmed,
			Scope:          "workspace",
			GovernsTargets: sortedUnique(append(pkgs, syms...)),
		})
		return rules, nil
	}

	seq := 0
	for _, sec := range sections {
		if strings.TrimSpace(sec.body) == "" {
			continue
		}
		seq++
		pkgs, syms := idx.extractMentions(sec.heading+"\n"+sec.body, "")
		rules = append(rules, Rule{
			ID:             fmt.Sprintf("urn:markov:rule:workspace:%s:%d", stemSlug, seq),
			Source:         source,
			Category:       stem,
			Modality:       ClassifyModality(sec.heading + "\n" + sec.body),
			Title:          sec.heading,
			Body:           sec.body,
			Scope:          "workspace",
			GovernsTargets: sortedUnique(append(pkgs, syms...)),
		})
	}

	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return rules, nil
}

func classifyRuleScope(isWikiAgents bool, h2, h3, body string) string {
	if isWikiAgents {
		return "wiki"
	}
	lh2 := strings.ToLower(h2)
	lowerBody := strings.ToLower(body)

	switch {
	case lh2 == "api" || lh2 == "errors":
		if strings.Contains(lowerBody, "mathable") {
			return "pure_math_op"
		}
		return "fallible_boundary"
	case strings.Contains(lh2, "test") || strings.Contains(strings.ToLower(h3), "fuzz"):
		return "tests"
	case strings.Contains(lh2, "documentation") || lh2 == "docs":
		return "docs"
	case strings.Contains(lh2, "example"):
		return "examples"
	case strings.Contains(lh2, "wiki") || strings.Contains(lh2, "knowledge base"):
		return "wiki"
	default:
		return "workflow"
	}
}

func deriveRuleTitle(body string) string {
	firstLine := body
	if nl := strings.IndexByte(firstLine, '\n'); nl != -1 {
		firstLine = firstLine[:nl]
	}
	if m := reLeadingBold.FindStringSubmatch(firstLine); m != nil {
		title := strings.TrimRight(strings.TrimSpace(m[1]), ".:")
		if title != "" {
			return title
		}
	}
	const maxLen = 80
	clean := strings.TrimSpace(firstLine)
	if len(clean) <= maxLen {
		return clean
	}
	if cut := strings.LastIndexByte(clean[:maxLen], ' '); cut > 20 {
		return clean[:cut] + "..."
	}
	return clean[:maxLen] + "..."
}

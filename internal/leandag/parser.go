package leandag

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxSignatureChars = 480
)

var (
	reImportLine     = regexp.MustCompile(`^(public\s+)?import\s+([A-Za-z0-9_.']+)`)
	reNamespaceOpen  = regexp.MustCompile(`^namespace\s+([A-Za-z0-9_.']+)`)
	reSectionOpen    = regexp.MustCompile(`^(?:@\[[^\]]+\]\s*)*(?:public\s+)?section(?:\s+([A-Za-z0-9_.']+))?`)
	reEndScope       = regexp.MustCompile(`^end(?:\s+([A-Za-z0-9_.']+))?`)
	reAttrBlock      = regexp.MustCompile(`@\[([^\]]+)\]`)
	reDeclHeader     = regexp.MustCompile(`^(?:(?:private|protected|noncomputable|unsafe|partial|scoped|local)\s+)*(theorem|lemma|def|abbrev|structure|class|instance|inductive|axiom)\s+([\p{L}_][\p{L}\p{N}_.'₀-₉ₐ-ₜ′]*)`)
	reIdentToken     = regexp.MustCompile(`[\p{L}_][\p{L}\p{N}_.'₀-₉ₐ-ₜ′]*`)
	reTacticLine     = regexp.MustCompile(`^(?:·|\|)?\s*(rw|simp|simpa|exact|apply|refine|intro|intros|rcases|cases|obtain|have|let|calc|ring|linarith|nlinarith|omega|positivity|norm_num|aesop|fun_prop|measurability|continuity|ext|congr|induction|constructor|use|exists|push_neg|by_contra|by_cases|contradiction|trivial|rfl|change|convert|specialize|generalize|clear|subst|dsimp|unfold|field_simp|gcongr|filter_upwards|tendsto|grind)\b`)
	reSorryWord      = regexp.MustCompile(`\bsorry\b`)
	standardAxioms   = []string{"propext", "Quot.sound", "Classical.choice"}
	ignoredIdentsSet = map[string]struct{}{
		"by": {}, "fun": {}, "let": {}, "in": {}, "have": {}, "show": {}, "from": {},
		"where": {}, "match": {}, "with": {}, "if": {}, "then": {}, "else": {}, "do": {},
		"for": {}, "return": {}, "true": {}, "false": {}, "Prop": {}, "Type": {}, "Sort": {},
		"theorem": {}, "lemma": {}, "def": {}, "abbrev": {}, "structure": {}, "class": {},
		"instance": {}, "inductive": {}, "axiom": {}, "private": {}, "protected": {},
		"public": {}, "noncomputable": {}, "open": {}, "variable": {}, "section": {},
		"namespace": {}, "end": {}, "import": {}, "module": {}, "sorry": {},
	}
)

type scopeEntry struct {
	kind    string // "namespace" or "section"
	name    string
	exposed bool
}

type rawDecl struct {
	decl        Declaration
	rawSig      string
	rawBody     string
	hasProof    bool
	proofLines  int
	tacticCount int
	hasSorry    bool
}

// ParseCorpus walks rootDir for *.lean files as untrusted UTF-8 text and builds
// a CorpusGraph containing modules, imports, declarations, static proofs, and
// resolved type/proof dependency edges.
func ParseCorpus(rootDir, corpusName, pinnedSHA string) (*CorpusGraph, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, errors.New("leandag: rootDir MUST be non-empty")
	}
	info, err := os.Stat(rootDir)
	if err != nil {
		return nil, fmt.Errorf("leandag: stat rootDir: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("leandag: rootDir %q is not a directory", rootDir)
	}

	leanFiles, err := collectLeanFiles(rootDir)
	if err != nil {
		return nil, err
	}

	graph := &CorpusGraph{
		CorpusName:    corpusName,
		PinnedSHA:     pinnedSHA,
		StandardAxiom: append([]string(nil), standardAxioms...),
	}

	localModules := make(map[string]Module, len(leanFiles))
	externalModules := make(map[string]Module)
	attrSet := make(map[string]struct{})
	var rawDecls []rawDecl

	for _, absPath := range leanFiles {
		relPath, err := filepath.Rel(rootDir, absPath)
		if err != nil {
			return nil, fmt.Errorf("leandag: rel path %q: %w", absPath, err)
		}
		relSlash := filepath.ToSlash(relPath)
		modName := moduleNameFromRelPath(relSlash)

		rawBytes, err := os.ReadFile(absPath)
		if err != nil {
			return nil, fmt.Errorf("leandag: read %q: %w", absPath, err)
		}

		mod, imports, decls := parseLeanFile(modName, relSlash, string(rawBytes))
		localModules[mod.Name] = mod
		graph.Imports = append(graph.Imports, imports...)
		for _, imp := range imports {
			targetName := strings.TrimPrefix(imp.ToModuleURN, ModuleURNPrefix)
			if _, ok := localModules[targetName]; !ok {
				externalModules[targetName] = Module{
					URN:        imp.ToModuleURN,
					Name:       targetName,
					IsExternal: true,
				}
			}
		}
		for _, rd := range decls {
			for _, a := range rd.decl.Attributes {
				attrSet[a] = struct{}{}
			}
			rawDecls = append(rawDecls, rd)
		}
	}

	// Finalize modules (local overrides external placeholder).
	for name := range localModules {
		delete(externalModules, name)
	}
	graph.Modules = collectSortedModules(localModules, externalModules)
	graph.Attributes = sortedKeys(attrSet)

	resolveAndPopulateDeclarations(graph, rawDecls)
	return graph, nil
}

func collectLeanFiles(rootDir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == ".lake" || name == "lake-packages" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".lean") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("leandag: walk %q: %w", rootDir, err)
	}
	sort.Strings(files)
	return files, nil
}

func moduleNameFromRelPath(relSlash string) string {
	noExt := strings.TrimSuffix(relSlash, ".lean")
	return strings.ReplaceAll(noExt, "/", ".")
}

func parseLeanFile(modName, relPath, content string) (Module, []ImportEdge, []rawDecl) {
	mod := Module{
		URN:        ModuleURN(modName),
		Name:       modName,
		FilePath:   relPath,
		IsExternal: false,
	}

	lines := strings.Split(content, "\n")
	var imports []ImportEdge
	var scopes []scopeEntry
	var pendingAttrs []string
	var decls []rawDecl

	inBlockComment := false
	fileExposed := false

	var current *rawDecl
	var bodyLines []string

	flushDecl := func(cur *rawDecl, endLine int) {
		if cur == nil {
			return
		}
		cur.rawBody = strings.Join(bodyLines, "\n")
		cur.decl.LineEnd = endLine
		finalizeRawDecl(cur)
		decls = append(decls, *cur)
	}

	for idx, rawLine := range lines {
		lineNo := idx + 1
		cleaned, nextBlock := stripComments(rawLine, inBlockComment)
		inBlockComment = nextBlock
		trimmed := strings.TrimSpace(cleaned)

		if trimmed == "" {
			if current != nil {
				bodyLines = append(bodyLines, "")
			}
			continue
		}

		// Top-level column 0 directives/declarations end any active declaration.
		isIndented := len(rawLine) > 0 && (rawLine[0] == ' ' || rawLine[0] == '\t')
		if !isIndented {
			if trimmed == "module" {
				mod.HasModuleHeader = true
				continue
			}
			if m := reImportLine.FindStringSubmatch(trimmed); m != nil {
				vis := "private"
				if strings.TrimSpace(m[1]) != "" {
					vis = "public"
				}
				imports = append(imports, ImportEdge{
					FromModuleURN: mod.URN,
					ToModuleURN:   ModuleURN(m[2]),
					Visibility:    vis,
				})
				continue
			}
			if strings.HasPrefix(trimmed, "@[expose] public section") {
				flushDecl(current, lineNo-1)
				current = nil
				bodyLines = nil
				fileExposed = true
				scopes = append(scopes, scopeEntry{kind: "section", exposed: true})
				continue
			}
			if m := reNamespaceOpen.FindStringSubmatch(trimmed); m != nil {
				flushDecl(current, lineNo-1)
				current = nil
				bodyLines = nil
				scopes = append(scopes, scopeEntry{kind: "namespace", name: m[1]})
				continue
			}
			if m := reSectionOpen.FindStringSubmatch(trimmed); m != nil {
				flushDecl(current, lineNo-1)
				current = nil
				bodyLines = nil
				scopes = append(scopes, scopeEntry{kind: "section", name: m[1], exposed: strings.Contains(trimmed, "@[expose]")})
				continue
			}
			if m := reEndScope.FindStringSubmatch(trimmed); m != nil {
				flushDecl(current, lineNo-1)
				current = nil
				bodyLines = nil
				scopes = popScope(scopes, m[1])
				continue
			}
			if strings.HasPrefix(trimmed, "@[") && reDeclHeader.FindStringSubmatch(trimmed) == nil {
				pendingAttrs = append(pendingAttrs, extractAttrs(trimmed)...)
				continue
			}

			// Check for new top-level declaration.
			attrStripped := strings.TrimSpace(reAttrBlock.ReplaceAllString(trimmed, ""))
			if m := reDeclHeader.FindStringSubmatch(attrStripped); m != nil {
				flushDecl(current, lineNo-1)
				bodyLines = nil

				inlineAttrs := extractAttrs(trimmed)
				allAttrs := mergeUniqueStrings(pendingAttrs, inlineAttrs)
				pendingAttrs = nil

				surfaceKind := m[1]
				rawName := strings.TrimSuffix(m[2], ".")
				qualName := qualifyName(scopes, rawName)
				shortName := lastSegment(qualName)
				kernelKind, isProp := classifyKinds(surfaceKind)
				vis := extractVisibility(attrStripped)
				exposed := fileExposed || isScopeExposed(scopes) || containsString(allAttrs, "expose")

				current = &rawDecl{
					decl: Declaration{
						URN:           DeclarationURN(qualName),
						QualifiedName: qualName,
						ShortName:     shortName,
						ModuleURN:     mod.URN,
						FilePath:      relPath,
						LineStart:     lineNo,
						KernelKind:    kernelKind,
						SurfaceKind:   surfaceKind,
						Visibility:    vis,
						Exposed:       exposed,
						IsProp:        isProp,
						Origin:        OriginCorpusSource,
						Attributes:    allAttrs,
					},
				}
				bodyLines = append(bodyLines, cleaned)
				continue
			}
		}

		if current != nil {
			bodyLines = append(bodyLines, cleaned)
		}
	}

	if current != nil {
		flushDecl(current, len(lines))
	}

	return mod, imports, decls
}

func finalizeRawDecl(rd *rawDecl) {
	fullText := rd.rawBody
	if fullText == "" {
		return
	}

	sigText, proofText, hasAssign := splitSignatureAndProof(fullText)
	rd.rawSig = sigText
	rd.decl.Signature = normalizeSignature(sigText)

	// Only theorem/lemma declarations (kernel_kind == "thm") carry deductive Proof terms.
	// A `def Foo : Prop := ...` defines a proposition type rather than proving one.
	if !rd.decl.IsProp {
		return
	}
	rd.hasProof = hasAssign || rd.decl.SurfaceKind == "theorem" || rd.decl.SurfaceKind == "lemma"
	rd.rawBody = proofText
	rd.proofLines, rd.tacticCount, rd.hasSorry = measureStaticProof(proofText)
}

func splitSignatureAndProof(fullText string) (string, string, bool) {
	if idx := strings.Index(fullText, ":="); idx >= 0 {
		return fullText[:idx], fullText[idx+2:], true
	}
	return fullText, "", false
}

func normalizeSignature(sig string) string {
	fields := strings.Fields(sig)
	joined := strings.Join(fields, " ")
	runes := []rune(joined)
	if len(runes) > maxSignatureChars {
		return string(runes[:maxSignatureChars]) + " ..."
	}
	return joined
}

func measureStaticProof(proofText string) (proofLines int, tacticCount int, hasSorry bool) {
	hasSorry = reSorryWord.MatchString(proofText)
	for _, line := range strings.Split(proofText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		proofLines++
		if reTacticLine.MatchString(trimmed) {
			tacticCount++
		}
	}
	return proofLines, tacticCount, hasSorry
}

func resolveAndPopulateDeclarations(graph *CorpusGraph, rawDecls []rawDecl) {
	byQualified := make(map[string]string, len(rawDecls))
	byShort := make(map[string][]Declaration, len(rawDecls))
	seenDecl := make(map[string]struct{}, len(rawDecls))

	for _, rd := range rawDecls {
		if _, dup := seenDecl[rd.decl.URN]; dup {
			continue
		}
		seenDecl[rd.decl.URN] = struct{}{}
		graph.Declarations = append(graph.Declarations, rd.decl)
		byQualified[rd.decl.QualifiedName] = rd.decl.URN
		byShort[rd.decl.ShortName] = append(byShort[rd.decl.ShortName], rd.decl)

		if rd.decl.IsProp && rd.hasProof {
			sourceLines := rd.decl.LineEnd - rd.decl.LineStart + 1
			if sourceLines < 1 {
				sourceLines = 1
			}
			graph.Proofs = append(graph.Proofs, Proof{
				URN:                ProofURN(rd.decl.QualifiedName, 0),
				DeclarationURN:     rd.decl.URN,
				Revision:           0,
				VerificationStatus: StatusStaticSource,
				SourceLines:        sourceLines,
				ProofLines:         rd.proofLines,
				TacticCount:        rd.tacticCount,
				HasSorry:           rd.hasSorry,
			})
		}
	}

	// Build module import adjacency for short-name resolution preference.
	importedBy := make(map[string]map[string]struct{})
	for _, imp := range graph.Imports {
		if importedBy[imp.FromModuleURN] == nil {
			importedBy[imp.FromModuleURN] = make(map[string]struct{})
		}
		importedBy[imp.FromModuleURN][imp.ToModuleURN] = struct{}{}
	}

	typeEdgeSeen := make(map[DepEdge]struct{})
	proofEdgeSeen := make(map[DepEdge]struct{})

	for _, rd := range rawDecls {
		if _, ok := seenDecl[rd.decl.URN]; !ok {
			continue
		}
		for _, tok := range extractCandidateIdents(rd.rawSig) {
			if targetURN, ok := resolveIdent(tok, rd.decl, byQualified, byShort, importedBy); ok && targetURN != rd.decl.URN {
				edge := DepEdge{FromURN: rd.decl.URN, ToURN: targetURN}
				if _, exists := typeEdgeSeen[edge]; !exists {
					typeEdgeSeen[edge] = struct{}{}
					graph.TypeMentions = append(graph.TypeMentions, edge)
				}
			}
		}
		if rd.decl.IsProp && rd.hasProof {
			proofURN := ProofURN(rd.decl.QualifiedName, 0)
			for _, tok := range extractCandidateIdents(rd.rawBody) {
				if targetURN, ok := resolveIdent(tok, rd.decl, byQualified, byShort, importedBy); ok && targetURN != rd.decl.URN {
					edge := DepEdge{FromURN: proofURN, ToURN: targetURN}
					if _, exists := proofEdgeSeen[edge]; !exists {
						proofEdgeSeen[edge] = struct{}{}
						graph.ProofUses = append(graph.ProofUses, edge)
					}
				}
			}
		}
	}
}

func resolveIdent(
	tok string,
	owner Declaration,
	byQualified map[string]string,
	byShort map[string][]Declaration,
	importedBy map[string]map[string]struct{},
) (string, bool) {
	if urn, ok := byQualified[tok]; ok {
		return urn, true
	}
	// Try prefixing with owner's namespace segments.
	if ns := parentNamespace(owner.QualifiedName); ns != "" {
		if urn, ok := byQualified[ns+"."+tok]; ok {
			return urn, true
		}
	}

	// Dotted tokens (e.g. Nat.succ or HasGramDensity.succ) MUST match by exact
	// suffix, never by bare lastSegment, preventing Nat.succ -> Foo.succ collisions.
	if strings.Contains(tok, ".") {
		suffix := "." + tok
		candidates := byShort[lastSegment(tok)]
		var matched []Declaration
		for _, c := range candidates {
			if strings.HasSuffix(c.QualifiedName, suffix) {
				matched = append(matched, c)
			}
		}
		return pickCandidate(matched, owner, importedBy)
	}

	// Bare tokens (e.g. succ, bind, pi) only match declarations in the same
	// module or directly imported module within a compatible namespace—never
	// unrelated dot-methods across the corpus.
	candidates := byShort[tok]
	if len(candidates) == 0 {
		return "", false
	}
	var compatible []Declaration
	ownerNS := parentNamespace(owner.QualifiedName)
	for _, c := range candidates {
		cNS := parentNamespace(c.QualifiedName)
		if c.ModuleURN == owner.ModuleURN {
			if cNS == ownerNS || cNS == "" || strings.HasPrefix(ownerNS, cNS+".") {
				compatible = append(compatible, c)
			}
			continue
		}
		if _, imp := importedBy[owner.ModuleURN][c.ModuleURN]; imp {
			if cNS == "" || cNS == ownerNS || strings.HasPrefix(ownerNS, cNS+".") {
				compatible = append(compatible, c)
			}
		}
	}
	return pickCandidate(compatible, owner, importedBy)
}

func pickCandidate(
	candidates []Declaration,
	owner Declaration,
	importedBy map[string]map[string]struct{},
) (string, bool) {
	if len(candidates) == 0 {
		return "", false
	}
	if len(candidates) == 1 {
		return candidates[0].URN, true
	}
	for _, c := range candidates {
		if c.ModuleURN == owner.ModuleURN {
			return c.URN, true
		}
	}
	imps := importedBy[owner.ModuleURN]
	for _, c := range candidates {
		if _, ok := imps[c.ModuleURN]; ok {
			return c.URN, true
		}
	}
	return "", false
}

func extractCandidateIdents(text string) []string {
	matches := reIdentToken.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		if _, skip := ignoredIdentsSet[m]; skip {
			continue
		}
		if _, dup := seen[m]; dup {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	return out
}

func stripComments(line string, inBlock bool) (string, bool) {
	var b strings.Builder
	i := 0
	for i < len(line) {
		if inBlock {
			if i+1 < len(line) && line[i] == '-' && line[i+1] == '/' {
				inBlock = false
				i += 2
				continue
			}
			i++
			continue
		}
		if i+1 < len(line) && line[i] == '/' && line[i+1] == '-' {
			inBlock = true
			i += 2
			continue
		}
		if i+1 < len(line) && line[i] == '-' && line[i+1] == '-' {
			break
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String(), inBlock
}

func extractAttrs(line string) []string {
	matches := reAttrBlock.FindAllStringSubmatch(line, -1)
	var out []string
	for _, m := range matches {
		for _, part := range strings.Split(m[1], ",") {
			fields := strings.Fields(strings.TrimSpace(part))
			if len(fields) > 0 {
				out = append(out, fields[0])
			}
		}
	}
	return out
}

func classifyKinds(surfaceKind string) (kernelKind string, isProp bool) {
	switch surfaceKind {
	case "theorem", "lemma":
		return "thm", true
	case "inductive", "structure", "class":
		return "induct", false
	case "axiom":
		return "axiom", false
	default:
		return "def", false
	}
}

func extractVisibility(attrStripped string) string {
	switch {
	case strings.HasPrefix(attrStripped, "private "):
		return "private"
	case strings.HasPrefix(attrStripped, "protected "):
		return "protected"
	default:
		return "public"
	}
}

func qualifyName(scopes []scopeEntry, rawName string) string {
	rawName = strings.TrimSuffix(rawName, ".")
	if strings.HasPrefix(rawName, "_root_.") {
		return strings.TrimPrefix(rawName, "_root_.")
	}
	var nsParts []string
	for _, s := range scopes {
		if s.kind == "namespace" && s.name != "" {
			nsParts = append(nsParts, s.name)
		}
	}
	if len(nsParts) == 0 {
		return rawName
	}
	prefix := strings.Join(nsParts, ".")
	if strings.HasPrefix(rawName, prefix+".") {
		return rawName
	}
	return prefix + "." + rawName
}

func popScope(scopes []scopeEntry, endName string) []scopeEntry {
	if len(scopes) == 0 {
		return scopes
	}
	if endName == "" {
		return scopes[:len(scopes)-1]
	}
	for i := len(scopes) - 1; i >= 0; i-- {
		if scopes[i].name == endName {
			return scopes[:i]
		}
	}
	return scopes[:len(scopes)-1]
}

func isScopeExposed(scopes []scopeEntry) bool {
	for _, s := range scopes {
		if s.exposed {
			return true
		}
	}
	return false
}

func lastSegment(name string) string {
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		return name[idx+1:]
	}
	return name
}

func parentNamespace(qualName string) string {
	if idx := strings.LastIndex(qualName, "."); idx >= 0 {
		return qualName[:idx]
	}
	return ""
}

func mergeUniqueStrings(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, s := range b {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func collectSortedModules(local, ext map[string]Module) []Module {
	out := make([]Module, 0, len(local)+len(ext))
	for _, m := range local {
		out = append(out, m)
	}
	for _, m := range ext {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

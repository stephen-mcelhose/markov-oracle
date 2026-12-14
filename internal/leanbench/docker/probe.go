package docker

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	reElabCommandHB = regexp.MustCompile(`^\[Elab\.command\]\s+\[(\d+(?:\.\d+)?)\]`)
	reDeclHeader    = regexp.MustCompile(`^(?:(?:private|protected|noncomputable|unsafe|partial)\s+)*(?:theorem|lemma|def)\s+([^\s:({\[<]+)`)
)

func shortDeclName(theoremName string) string {
	trimmed := strings.TrimSpace(theoremName)
	if idx := strings.LastIndex(trimmed, "."); idx >= 0 {
		return trimmed[idx+1:]
	}
	return trimmed
}

// InjectDeclarationProfiler inserts Lean 4 per-declaration heartbeat profiler
// options immediately before the target declaration (and any attached doc
// comment or @[...] attribute block). If the declaration is not found, it
// returns candidateCode unchanged.
func InjectDeclarationProfiler(candidateCode, theoremName string) string {
	full := strings.TrimSpace(theoremName)
	short := shortDeclName(full)
	if full == "" {
		return candidateCode
	}

	lines := strings.Split(candidateCode, "\n")
	declIdx := -1
	for i, line := range lines {
		m := reDeclHeader.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) < 2 {
			continue
		}
		ident := m[1]
		if ident == full || ident == short || strings.HasSuffix(full, "."+ident) {
			declIdx = i
			break
		}
	}
	if declIdx < 0 {
		return candidateCode
	}

	// Walk upward across immediately preceding @[...] attributes and /-- ... -/
	// doc comments so `set_option ... in` binds to the whole declaration command.
	insertIdx := declIdx
	for insertIdx > 0 {
		prev := strings.TrimSpace(lines[insertIdx-1])
		if strings.HasPrefix(prev, "@[") {
			insertIdx--
			continue
		}
		if strings.HasSuffix(prev, "-/") {
			docStart := insertIdx - 1
			for docStart > 0 && !strings.HasPrefix(strings.TrimSpace(lines[docStart]), "/--") {
				docStart--
			}
			if strings.HasPrefix(strings.TrimSpace(lines[docStart]), "/--") {
				insertIdx = docStart
				continue
			}
		}
		break
	}

	profilerLines := []string{
		"set_option Elab.async false in",
		"set_option trace.profiler true in",
		"set_option trace.profiler.useHeartbeats true in",
		"set_option trace.profiler.threshold 0 in",
	}
	out := make([]string, 0, len(lines)+len(profilerLines))
	out = append(out, lines[:insertIdx]...)
	out = append(out, profilerLines...)
	out = append(out, lines[insertIdx:]...)
	return strings.Join(out, "\n")
}

// ParseDeclarationHeartbeats extracts the exact raw Lean 4 heartbeat count
// emitted by `trace.profiler.useHeartbeats` for the target declaration's
// `[Elab.command]` trace block.
func ParseDeclarationHeartbeats(output, theoremName string) (int, bool) {
	full := strings.TrimSpace(theoremName)
	short := shortDeclName(full)
	if full == "" {
		return 0, false
	}

	lines := strings.Split(output, "\n")
	for i := 0; i < len(lines); i++ {
		m := reElabCommandHB.FindStringSubmatch(lines[i])
		if len(m) < 2 {
			continue
		}
		// Collect the header + indented continuation lines of this [Elab.command] entry
		// (stopping before child [Elab.step] / next [Elab.command] lines).
		var block strings.Builder
		block.WriteString(lines[i])
		for j := i + 1; j < len(lines); j++ {
			trimmed := strings.TrimSpace(lines[j])
			if strings.HasPrefix(trimmed, "[") {
				break
			}
			block.WriteByte('\n')
			block.WriteString(lines[j])
		}
		text := block.String()
		if matchesDeclBlock(text, full, short) {
			val, err := strconv.ParseFloat(m[1], 64)
			if err == nil && val > 0 {
				return int(math.Round(val)), true
			}
		}
	}
	return 0, false
}

func matchesDeclBlock(block, full, short string) bool {
	for _, kw := range []string{"theorem ", "lemma ", "def "} {
		if strings.Contains(block, kw+full) || strings.Contains(block, kw+short) {
			return true
		}
	}
	return false
}

// StripProfilerTraceLines removes Lean 4 `trace.profiler` tree output
// (`[Elab.*]`, `[Meta.*]`, `[Kernel]`, `[addDecl]`, and their indented
// continuation lines) while preserving real Lean compiler diagnostics
// (`file:line:col: error: ...`, `warning: ...`, etc.).
func StripProfilerTraceLines(raw string) string {
	var kept []string
	inTraceBlock := false
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if isProfilerTraceHeader(trimmed) {
			inTraceBlock = true
			continue
		}
		if inTraceBlock {
			// Indented lines immediately following a trace header belong to that
			// trace node; any non-indented non-trace line ends the trace block.
			if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				continue
			}
			inTraceBlock = false
		}
		if trimmed != "" {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func isProfilerTraceHeader(trimmed string) bool {
	for _, prefix := range []string{"[Elab.", "[Meta.", "[Kernel]", "[addDecl]", "[Compiler."} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

// BuildCheckScratchFile creates a self-contained Lean 4 scratch file combining
// the candidate proof with an embedded Lean 4 metaprogram that extracts exact
// kernel axioms, Expr.size, and used constants as JSON between exact markers.
// Any `import ...` lines inside candidateCode (e.g., when stashed lemmas are
// prepended before a Mathlib candidate) are hoisted and deduplicated at the top
// of the file so Lean 4 always sees a valid import header.
func BuildCheckScratchFile(moduleImport, theoremName, candidateCode string) string {
	hasModuleHeader := false
	seenImports := map[string]bool{"Lean": true}
	var imports []string
	addImport := func(prefix, mod string) {
		m := strings.TrimSpace(mod)
		if m == "" || seenImports[m] {
			return
		}
		seenImports[m] = true
		imports = append(imports, prefix+m)
	}
	addImport("import ", moduleImport)

	var bodyLines []string
	for _, line := range strings.Split(candidateCode, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "module" && len(bodyLines) == 0 {
			hasModuleHeader = true
			continue
		}
		if strings.HasPrefix(trimmed, "public import ") {
			addImport("public import ", strings.TrimPrefix(trimmed, "public import "))
			continue
		}
		if strings.HasPrefix(trimmed, "import ") {
			addImport("import ", strings.TrimPrefix(trimmed, "import "))
			continue
		}
		bodyLines = append(bodyLines, line)
	}

	var b strings.Builder
	if hasModuleHeader {
		b.WriteString("module\n\n")
	}
	b.WriteString("import Lean\n")
	for _, impLine := range imports {
		b.WriteString(impLine)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
	body = InjectDeclarationProfiler(body, theoremName)
	b.WriteString(body)
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf(`section __MarkovOracleProbe
open Lean

private def __exprNodeCount : Expr → Nat
  | .app f a => 1 + __exprNodeCount f + __exprNodeCount a
  | .lam _ t body _ => 1 + __exprNodeCount t + __exprNodeCount body
  | .forallE _ t body _ => 1 + __exprNodeCount t + __exprNodeCount body
  | .letE _ t v body _ => 1 + __exprNodeCount t + __exprNodeCount v + __exprNodeCount body
  | .mdata _ e => 1 + __exprNodeCount e
  | .proj _ _ e => 1 + __exprNodeCount e
  | _ => 1

#eval show MetaM Unit from do
  let env ← getEnv
  let target : Name := %q.toName
  let some ci := env.find? target
    | throwError s!"oracle: declaration '{target}' not found in environment"
  let axioms ← Lean.collectAxioms target
  let axList := axioms.toList.map (fun (n : Name) => Json.str n.toString)
  let valOpt : Option Expr := match ci with
    | .thmInfo ti => some ti.value
    | .defnInfo di => some di.value
    | .opaqueInfo oi => some oi.value
    | _ => none
  let exprSize := match valOpt with
    | some v => __exprNodeCount v
    | none => 0
  let usedConsts := match valOpt with
    | some v => (v.getUsedConstants.toList.map (fun (n : Name) => Json.str n.toString))
    | none => []
  let hasSorry := axioms.contains `+"`sorryAx"+`
  let rawHeartbeats ← IO.getNumHeartbeats
  let heartbeats := rawHeartbeats / 1000
  let payload : Json := Json.mkObj [
    ("theorem_name", Json.str target.toString),
    ("has_sorry", Json.bool hasSorry),
    ("axioms", Json.arr axList.toArray),
    ("expr_size", Json.num exprSize),
    ("heartbeats", Json.num heartbeats),
    ("used_constants", Json.arr usedConsts.toArray)
  ]
  IO.println "MARKOV_LEAN_BEGIN"
  IO.println payload.compress
  IO.println "MARKOV_LEAN_END"

end __MarkovOracleProbe
`, theoremName))
	return b.String()
}

// BuildModuleExportScratchFile creates a Lean 4 scratch file that imports
// moduleName and exports all declarations defined in that module from the
// kernel Environment as JSON between exact markers.
func BuildModuleExportScratchFile(moduleName string) string {
	return fmt.Sprintf(`import Lean
import %s

section __MarkovOracleExport
open Lean

private def __exprNodeCount : Expr → Nat
  | .app f a => 1 + __exprNodeCount f + __exprNodeCount a
  | .lam _ t body _ => 1 + __exprNodeCount t + __exprNodeCount body
  | .forallE _ t body _ => 1 + __exprNodeCount t + __exprNodeCount body
  | .letE _ t v body _ => 1 + __exprNodeCount t + __exprNodeCount v + __exprNodeCount body
  | .mdata _ e => 1 + __exprNodeCount e
  | .proj _ _ e => 1 + __exprNodeCount e
  | _ => 1

private def __kernelKind : ConstantInfo → String
  | .thmInfo _ => "thm"
  | .defnInfo _ => "def"
  | .inductInfo _ => "induct"
  | .ctorInfo _ => "ctor"
  | .recInfo _ => "rec"
  | .axiomInfo _ => "axiom"
  | .opaqueInfo _ => "opaque"
  | .quotInfo _ => "quot"

#eval show MetaM Unit from do
  let env ← getEnv
  let modName : Name := %q.toName
  let some modIdx := env.getModuleIdx? modName
    | throwError s!"oracle: module '{modName}' not found in environment"
  let mdata := env.header.moduleData[modIdx.toNat]!
  let mut decls : Array Json := #[]
  for i in [:mdata.constNames.size] do
    let n := mdata.constNames[i]!
    let ci := mdata.constants[i]!
    let isProp := match ci with | .thmInfo _ => true | _ => false
    let valOpt : Option Expr := match ci with
      | .thmInfo ti => some ti.value
      | .defnInfo di => some di.value
      | .opaqueInfo oi => some oi.value
      | _ => none
    let exprSize := match valOpt with | some v => __exprNodeCount v | none => 0
    let typeUses := ci.type.getUsedConstants.toList.map (fun (c : Name) => Json.str c.toString)
    let proofUses := match valOpt with
      | some v => v.getUsedConstants.toList.map (fun (c : Name) => Json.str c.toString)
      | none => []
    let axioms ← if isProp then Lean.collectAxioms n else pure #[]
    let axList := axioms.toList.map (fun (a : Name) => Json.str a.toString)
    decls := decls.push (Json.mkObj [
      ("qualified_name", Json.str n.toString),
      ("kernel_kind", Json.str (__kernelKind ci)),
      ("is_prop", Json.bool isProp),
      ("expr_size", Json.num exprSize),
      ("axioms", Json.arr axList.toArray),
      ("type_uses", Json.arr typeUses.toArray),
      ("proof_uses", Json.arr proofUses.toArray)
    ])
  let payload : Json := Json.mkObj [
    ("module", Json.str modName.toString),
    ("declarations", Json.arr decls)
  ]
  IO.println "MARKOV_LEAN_BEGIN"
  IO.println payload.compress
  IO.println "MARKOV_LEAN_END"

end __MarkovOracleExport
`, moduleName, moduleName)
}

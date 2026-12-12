package docker

import (
	"fmt"
	"strings"
)

// BuildCheckScratchFile creates a self-contained Lean 4 scratch file combining
// the candidate proof with an embedded Lean 4 metaprogram that extracts exact
// kernel axioms, Expr.size, and used constants as JSON between exact markers.
// Any `import ...` lines inside candidateCode (e.g., when stashed lemmas are
// prepended before a Mathlib candidate) are hoisted and deduplicated at the top
// of the file so Lean 4 always sees a valid import header.
func BuildCheckScratchFile(moduleImport, theoremName, candidateCode string) string {
	seenImports := map[string]bool{"Lean": true}
	var imports []string
	addImport := func(mod string) {
		m := strings.TrimSpace(mod)
		if m == "" || seenImports[m] {
			return
		}
		seenImports[m] = true
		imports = append(imports, m)
	}
	addImport(moduleImport)

	var bodyLines []string
	for _, line := range strings.Split(candidateCode, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "import ") {
			addImport(strings.TrimPrefix(trimmed, "import "))
			continue
		}
		bodyLines = append(bodyLines, line)
	}

	var b strings.Builder
	b.WriteString("import Lean\n")
	for _, mod := range imports {
		b.WriteString("import ")
		b.WriteString(mod)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(strings.TrimSpace(strings.Join(bodyLines, "\n")))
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
  let payload : Json := Json.mkObj [
    ("theorem_name", Json.str target.toString),
    ("has_sorry", Json.bool hasSorry),
    ("axioms", Json.arr axList.toArray),
    ("expr_size", Json.num exprSize),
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

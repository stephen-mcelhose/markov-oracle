package leandag

import (
	"sort"
	"strings"
)

// RankHotspots ranks Prop declarations by (proof_lines * in_degree) descending,
// where in_degree counts incoming [:USES_IN_PROOF] edges from other proofs.
// Declarations with proof_lines < minProofLines are excluded.
func RankHotspots(corpus *CorpusGraph, minProofLines, limit int) []Hotspot {
	if corpus == nil {
		return nil
	}

	inDegree := make(map[string]int, len(corpus.Declarations))
	for _, edge := range corpus.ProofUses {
		inDegree[edge.ToURN]++
	}

	proofByDecl := make(map[string]Proof, len(corpus.Proofs))
	for _, p := range corpus.Proofs {
		proofByDecl[p.DeclarationURN] = p
	}

	var hotspots []Hotspot
	for _, d := range corpus.Declarations {
		if !d.IsProp {
			continue
		}
		p, ok := proofByDecl[d.URN]
		if !ok || p.ProofLines < minProofLines {
			continue
		}
		deg := inDegree[d.URN]
		score := p.ProofLines * deg
		hotspots = append(hotspots, Hotspot{
			DeclarationURN: d.URN,
			QualifiedName:  d.QualifiedName,
			ModuleName:     strings.TrimPrefix(d.ModuleURN, ModuleURNPrefix),
			FilePath:       d.FilePath,
			LineStart:      d.LineStart,
			ProofLines:     p.ProofLines,
			TacticCount:    p.TacticCount,
			InDegree:       deg,
			Score:          score,
			HasSorry:       p.HasSorry,
			Signature:      d.Signature,
		})
	}

	sort.Slice(hotspots, func(i, j int) bool {
		if hotspots[i].Score != hotspots[j].Score {
			return hotspots[i].Score > hotspots[j].Score
		}
		if hotspots[i].ProofLines != hotspots[j].ProofLines {
			return hotspots[i].ProofLines > hotspots[j].ProofLines
		}
		return hotspots[i].QualifiedName < hotspots[j].QualifiedName
	})

	if limit > 0 && len(hotspots) > limit {
		return hotspots[:limit]
	}
	return hotspots
}

package selfimprove

import "fmt"

func generateParameterizedEntityCypher(fromURN, toURN string, count int) (string, map[string]any, string) {
	const cypher = "MATCH (a {id: $from_id}), (b {id: $to_id}) " +
		"MERGE (a)-[r:SEE_ALSO {created_by: 'oracle_optimizer'}]->(b) " +
		"SET r.weight = $weight RETURN count(r)"

	params := map[string]any{
		"from_id": fromURN,
		"to_id":   toURN,
		"weight":  float64(count),
	}

	rationale := fmt.Sprintf(
		"Verified trajectories traversed %s -> %s (%d time(s)). Adding a parameterized [:SEE_ALSO] edge reduces expected discovery hops measured by solve.MFPTDelta.",
		fromURN, toURN, count,
	)

	return cypher, params, rationale
}

func generatePruneCypher(fromURN, toURN string) (string, map[string]any, string) {
	const cypher = "MATCH (a {id: $from_id})-[r:SEE_ALSO {created_by: 'oracle_optimizer'}]->(b {id: $to_id}) " +
		"DELETE r RETURN count(r)"

	params := map[string]any{
		"from_id": fromURN,
		"to_id":   toURN,
	}

	rationale := fmt.Sprintf(
		"Existing optimizer shortcut %s -> %s had zero observed traversals in the recent trajectory window; advisory prune proposed to maintain graph sparsity.",
		fromURN, toURN,
	)

	return cypher, params, rationale
}

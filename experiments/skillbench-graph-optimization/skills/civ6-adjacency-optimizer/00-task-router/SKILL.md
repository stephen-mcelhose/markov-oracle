---
name: 00-task-router
description: Backbone-spoke orchestrator for multi-skill civ6-adjacency-optimizer tasks. Activate FIRST to route across sqlite-map-parser, hex-grid-spatial, civ6lib, and map-optimization-strategy while preventing file-discovery and write_file failure loops.
---

```yaml
procedure:
  name: civ6-adjacency-backbone-router
  goal: Coordinate all 4 Civ6 adjacency skills in dependency order with zero blind read_file guesses.
  steps:
    - id: s1_discover_workspace
      action: Run one `find . -maxdepth 3` shell command FIRST to locate the SQLite map database, existing scripts, and required output path. Do not guess file paths with repeated `read_file` calls.
      outputs: [db_path, output_path]
    - id: s2_parse_sqlite_map
      depends_on: [s1_discover_workspace]
      action: Activate `sqlite-map-parser` to inspect tables and extract all hex tiles, terrain, features, rivers, and resources into structured JSON.
      inputs: [db_path]
      outputs: [map_json]
    - id: s3_load_spatial_and_rules
      depends_on: [s2_parse_sqlite_map]
      action: Activate `hex-grid-spatial` and `civ6lib` to compute odd-r hex neighbors and exact Gathering Storm district placement/adjacency rules.
      inputs: [map_json]
      outputs: [adjacency_evaluator]
    - id: s4_optimize_and_verify
      depends_on: [s3_load_spatial_and_rules]
      action: Activate `map-optimization-strategy` to find the optimal valid district placement, write the output file via Python (`pathlib.Path.write_text`), and run a self-check verifying legality and score before finishing.
      inputs: [adjacency_evaluator, output_path]
      outputs: [verified_solution]
```

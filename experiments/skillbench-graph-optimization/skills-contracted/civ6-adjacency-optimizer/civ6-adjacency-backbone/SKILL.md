---
name: civ6-adjacency-backbone
description: Schema-bearing contracted skill for Civilization 6 (Gathering Storm) district adjacency optimization. Bundles SQLite map parsing, odd-r hex grid utilities, Civ6 placement/adjacency rule engines, and optimization solver with anti-trap discovery and output gates.
---

```yaml
procedure:
  name: civ6-adjacency-contracted-backbone
  goal: Discover workspace files without blind read_file guesses, parse the map, optimize legal Civ6 district placements using bundled scripts/, and write verified output via Python.
  anti_trap_rules:
    - NEVER guess file paths with repeated `read_file` calls. ALWAYS run `find . -maxdepth 3` in step 1 first.
    - NEVER use the `write_file` tool (known harness bug). ALWAYS write Python scripts and output files via `run_shell_command` using `pathlib.Path(...).write_text(...)`.
  bundled_scripts:
    explore_schema:
      path: scripts/explore_schema.py
      purpose: Inspect SQLite map database tables and extract hex tiles, terrain, features, rivers, and resources.
    hex_utils:
      path: scripts/hex_utils.py
      functions: [get_neighbors(x, y), hex_distance(x1, y1, x2, y2), is_adjacent(x1, y1, x2, y2), get_tiles_in_range(x, y, r), get_direction_to_neighbor(x1, y1, x2, y2)]
    placement_rules:
      path: scripts/placement_rules.py
      purpose: Tile dataclass, DistrictType enum, and Civ6 Gathering Storm district placement legality validators.
    adjacency_rules:
      path: scripts/adjacency_rules.py
      purpose: Exact Civ6 Gathering Storm district adjacency bonus calculator.
    optimize:
      path: scripts/optimize.py
      purpose: Spatial constraint optimization solver for maximizing total district adjacency score.
  references:
    - references/adjacency-rules.md
    - references/placement-rules.md
    - references/algorithm-details.md
    - references/extraction-patterns.md
  steps:
    - id: s1_discover_workspace
      action: Run one `run_shell_command` executing `find . -maxdepth 3` to locate the exact scenario JSON / SQLite map DB and required output path.
      outputs: [scenario_path, output_path]
    - id: s2_parse_and_validate_map
      depends_on: [s1_discover_workspace]
      action: Run a Python script via `run_shell_command` (adding this skill's `scripts/` dir to `sys.path`) importing `explore_schema`, `hex_utils`, `placement_rules`, and `adjacency_rules` to load all tiles and verify valid placement candidates.
      inputs: [scenario_path]
      outputs: [parsed_map]
    - id: s3_optimize_and_write_output
      depends_on: [s2_parse_and_validate_map]
      action: Run `scripts/optimize.py` (or import it in Python) to compute the maximum-score legal district placement, validate every placement with `placement_rules` and total score with `adjacency_rules`, write the required output to `output_path` using `pathlib.Path(output_path).write_text(...)`, and verify the written file in-shell.
      inputs: [parsed_map, output_path]
      outputs: [verified_solution]
```

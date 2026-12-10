---
name: 00-task-router
description: Backbone-spoke orchestrator for multi-skill travel-planning tasks. Activate FIRST to route across search-cities, search-flights, search-driving-distance, search-accommodations, search-restaurants, and search-attractions without redundant shell loops or write_file failures.
---

```yaml
procedure:
  name: travel-planning-backbone-router
  goal: Coordinate the 6 travel-planning skills in a minimal-hop DAG and pass terminal output verification.
  steps:
    - id: s1_discover_workspace
      action: Run one `ls -la` shell check to inspect the task workspace and expected output file path before reading or writing files.
      outputs: [workspace_layout, output_path]
    - id: s2_route_geography_and_transit
      depends_on: [s1_discover_workspace]
      action: Activate `search-cities`, `search-flights`, and `search-driving-distance` together; query all candidate cities and transit legs in a single batched Python script rather than separate shell invocations per city.
      inputs: [workspace_layout]
      outputs: [candidate_cities, transit_options]
    - id: s3_route_local_venues
      depends_on: [s2_route_geography_and_transit]
      action: Activate `search-accommodations`, `search-restaurants`, and `search-attractions` for the chosen cities; aggregate all venue filters and budget constraints in one Python script.
      inputs: [candidate_cities, transit_options]
      outputs: [itinerary_data]
    - id: s4_write_and_verify_output
      depends_on: [s3_route_local_venues]
      action: Write the final itinerary to the exact required output path using Python (`pathlib.Path.write_text` after `parent.mkdir(parents=True, exist_ok=True)`) and verify file existence, non-empty size, and budget/constraint compliance before finishing.
      inputs: [output_path, itinerary_data]
      outputs: [verified_itinerary]
```

---
name: travel-planning-backbone
description: Schema-bearing contracted skill for end-to-end U.S. travel-planning tasks. Bundles all 6 search scripts (cities, flights, driving distance, accommodations, restaurants, attractions) with exact CLI/Python interfaces and anti-trap file-writing gates.
---

```yaml
procedure:
  name: travel-planning-contracted-backbone
  goal: Query real bundled travel datasets via scripts/ in minimal shell calls and write a constraint-verified itinerary without using write_file.
  anti_trap_rules:
    - NEVER hardcode or invent cities, distances, prices, or venues; ALWAYS query the bundled scripts under this skill's `scripts/` directory.
    - NEVER use the `write_file` tool (known harness bug: "content must be a string"). ALWAYS write scripts and final output files using `run_shell_command` with Python (`pathlib.Path(...).write_text(...)`).
    - Batch multiple lookups into a single Python script executed via `run_shell_command` to minimize tool calls.
  bundled_scripts:
    search_cities:
      path: scripts/search_cities.py
      cli: 'python scripts/search_cities.py --state "<Full State Name>"'
      notes: Must pass full state name (e.g. "Ohio", not "OH").
    search_driving_distance:
      path: scripts/search_driving_distance.py
      cli: 'python scripts/search_driving_distance.py --origin "<city>" --destination "<city>" --mode "<driving|taxi>"'
    search_flights:
      path: scripts/search_flights.py
      cli: 'python scripts/search_flights.py --origin "<city>" --destination "<city>" --date "YYYY-MM-DD"'
      python: 'from search_flights import Flights; Flights().run(origin, destination, date)'
    search_accommodations:
      path: scripts/search_accommodations.py
      cli: 'python scripts/search_accommodations.py --city "<city>"'
      python: 'from search_accommodations import Accommodations; Accommodations().run(city)'
    search_restaurants:
      path: scripts/search_restaurants.py
      cli: 'python scripts/search_restaurants.py --city "<city>" [--annotation]'
    search_attractions:
      path: scripts/search_attractions.py
      cli: 'python scripts/search_attractions.py --city "<city>"'
      python: 'from search_attractions import Attractions; Attractions().run(city)'
  steps:
    - id: s1_inspect_workspace_and_query_cities
      action: Run one `run_shell_command` to check `ls -la /app` (confirm required output path) AND run `scripts/search_cities.py --state "<state>"` to get valid cities.
      outputs: [output_path, valid_cities]
    - id: s2_batch_query_transit_and_venues
      depends_on: [s1_inspect_workspace_and_query_cities]
      action: Run ONE Python script via `run_shell_command` (adding this skill's `scripts/` dir to `sys.path`) that queries driving distances/flights, accommodations (filtering pet/room/night constraints), restaurants, and attractions for the chosen cities, printing compact JSON summaries.
      inputs: [valid_cities]
      outputs: [verified_dataset_records]
    - id: s3_compute_budget_and_write_output
      depends_on: [s2_batch_query_transit_and_venues]
      action: Assemble the complete day-by-day itinerary strictly from `verified_dataset_records`, verify total cost <= budget and all constraints in Python, write the final file to `output_path` via `pathlib.Path(output_path).write_text(...)`, and print a verification check (`ls -la` + total cost).
      inputs: [output_path, verified_dataset_records]
      outputs: [verified_itinerary]
```

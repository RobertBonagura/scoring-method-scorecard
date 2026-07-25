# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project status

This repository is pre-implementation. It currently contains only design/planning docs (`BRAIN_DUMP.md`, `docs/THE_SCORING_METHOD.md`) — no source code, build system, dependency manifest, or tests exist yet. There are no build, lint, or test commands to run. Once code is added (expected: Go backend), this file should be updated with the actual commands.

## What this project is

A backend service for a virtual golf scorecard app implementing "The Scoring Method" (a course-management/practice system — full rules in `docs/THE_SCORING_METHOD.md`). The mobile client is out of scope for this repo; this repo builds the backend API the mobile client (and a minimal debug web UI) will call.

The two functional requirements driving the design (see `BRAIN_DUMP.md`):
1. A user can play a round and record Scoring Method stats for all 18 holes.
2. After a round is complete, the user receives an assessment and a recommended practice plan derived from their scorecard.

## Design source of truth

`BRAIN_DUMP.md` is the living design doc and should be treated as authoritative for entities, API shape, and architecture decisions — read it before making structural changes, and keep it in sync as the design evolves (it is expected to change as the project moves from planning to implementation).

It's being written as a systems-design-interview exercise: architecture choices (Go, EKS, Aurora Postgres) are deliberately chosen to be justified by the stated non-functional requirements (99.99% availability, no data loss, p95 < 300ms), not just to practice the technology. When proposing architecture changes, tie them back to those requirements rather than defaulting to "best practice."

Schema notation convention used in `BRAIN_DUMP.md`'s Data Schema section — follow this style when extending it:
- Entities as `field_name: type` lines, with `(PK)` / `(FK -> Entity.id)` annotated explicitly.
- Shared value sets declared once as `enum Name { VALUES }` and referenced by name from entity fields, rather than inlined per-field.
- Endpoints written as `METHOD /path` followed by explicit `Request:` / `Response <status>:` bodies — no bare endpoint should be added without both.

## Domain model essentials

The scoring model is not standard golf scoring — it's graded per-hole against a 100-yard "scoring zone," not strokes-to-par. Four things get recorded per hole:
- **Enter Scoring Zone**: did the player reach within 100 yards in regulation (strokes = par − 2)? Graded ✓ / X / O (O = penalty/OB/unplayable).
- **Down in 3**: once inside the zone, holed out in ≤3 more shots? Graded ✓ / X.
- **Putts 4ft & Under**: made a putt inside 4ft? Graded ✓ / X / + (+ = bonus, made a longer putt).
- **Total Putts**: raw count.

The end-of-round assessment (FR2) is a rules-based diagnosis over these aggregates (e.g., high zone-entry % but low down-in-3 % → wedge/short-game practice; multiple short-putt X's → putting drills; multiple O's → club-selection/course-management practice). See `docs/THE_SCORING_METHOD.md` §3 for the exact scenario→diagnosis mappings — any assessment logic implemented later should match these documented scenarios rather than inventing new heuristics.

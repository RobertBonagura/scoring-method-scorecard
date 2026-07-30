# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project status

Early implementation. FR1 is complete — a user can start a round, record Scoring Method grades for
all 18 holes, and publish it:

- `POST /courses/{course_id}/start_round`
- `GET /scorecards` (optional `user_id` / `status` / `limit` filters; returns summaries, not full cards)
- `GET /scorecards/{scorecard_id}`
- `PATCH /scorecards/{scorecard_id}/scores/{score_id}`
- `POST /scorecards/{scorecard_id}/publish`
- `DELETE /scorecards/{scorecard_id}`
- `/healthz` and `/readyz`

The React debug client in `client/` covers all of them. Not yet built: the FR2 assessment engine,
and any Docker/EKS deployment.

Two things about `PATCH` scores are load-bearing and easy to break:

- An omitted field and an explicit `null` are different. Omitted leaves the column alone; `null`
  clears the grade back to "not recorded". This is why the `UpdateScore` query pairs each column
  with a `set_` flag instead of the usual `COALESCE(param, column)`, and why `internal/api` decodes
  into an `optional[T]` rather than a plain pointer — `encoding/json` cannot otherwise tell absent
  from null.
- `publish` refuses a card with unrecorded holes (409 `incomplete_scorecard`, with the hole numbers
  in `details.missing_holes`). A hole counts as recorded once it has all four grades; `total_strokes`
  is not required.

## Commands

| Command | Does |
| --- | --- |
| `make db-up` / `make db-down` | Start / stop local Postgres via Docker Compose |
| `make migrate` / `make migrate-down` | Apply / roll back goose migrations |
| `make sqlc` | Regenerate `internal/store` |
| `make run` / `make build` | Run / compile the API |
| `make test` | `go test ./...` |
| `make db-psql` | `psql` shell inside the container |
| `make client-install` / `make client-dev` / `make client-build` | Debug web client: install, serve on :5173, typecheck + build |

There is no linter configured; use `gofmt -l .` and `go vet ./...`.

`goose` and `sqlc` are pinned as Go tools in `go.mod` — invoke them as `go tool goose` / `go tool
sqlc`, never assume a global install.

## Code layout and conventions

```
cmd/api/            entrypoint, wiring, graceful shutdown
internal/api/       HTTP: router, middleware, handlers, hand-written wire types
internal/round/     domain logic
internal/db/        pgx pool + transaction runner
internal/store/     sqlc-GENERATED — never hand-edit; change db/queries and run `make sqlc`
db/migrations/      goose migrations (never edit an applied one; add a new file)
db/queries/         SQL that sqlc compiles into internal/store
client/             React + Vite debug web client — self-contained, own package.json/tsconfig
```

- `internal/round` depends on the `Querier` / `TxRunner` interfaces it declares, not on pgx. Keep it
  that way — it is what lets the domain tests run without a database.
- HTTP response structs in `internal/api` are hand-written rather than reusing generated store
  types, so the wire contract does not silently change when the schema does.
- Multi-row writes go through `TxRunner.InTx`. Anything that must be all-or-nothing (like a
  scorecard plus its 18 score rows) belongs in one transaction.
- Errors: domain packages return sentinel errors / typed errors; `internal/api` owns the mapping
  from those to status codes and the `{"error":{"code","message","details"}}` envelope.
- `client/` is a debugging tool, not the product — the real client is the mobile app, out of scope
  here. Keep it dependency-light (React + Vite only) and only surface endpoints that actually exist.
  It calls same-origin relative paths through the Vite dev proxy, so the Go server needs no CORS
  handling; a new top-level API path must be added to `proxy` in `client/vite.config.ts`.
- `client/src/types.ts` mirrors the wire contract by hand, for the same reason `internal/api` does.
  When a response shape changes, both sides get updated deliberately.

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

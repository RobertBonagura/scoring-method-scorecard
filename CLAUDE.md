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

Two clients call them: the Flutter app in `client/` (the primary one) and the React debug client in
`debug-client/`. Not yet built: course discovery (`GET /courses`), auth, the FR2 assessment engine,
and any Docker/EKS deployment. FR2 is deliberately on the back burner behind client work.

Because there is no `GET /courses` and no auth yet, both clients hardcode the seed course and user
UUIDs from `db/migrations/00002_seed_course.sql`. That is a known stopgap, not a pattern to copy.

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
| `make client-get` / `make client-run` / `make client-analyze` / `make client-test` | Flutter client: pub get, run in Chrome, analyze, test |
| `make debug-client-install` / `make debug-client-dev` / `make debug-client-build` | Debug web client: install, serve on :5173, typecheck + build |

There is no linter configured; use `gofmt -l .` and `go vet ./...`. For the Flutter client, use
`make client-analyze`.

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
client/             Flutter mobile app — the primary client, self-contained
debug-client/       React + Vite debug web client — self-contained, own package.json/tsconfig
```

- `internal/round` depends on the `Querier` / `TxRunner` interfaces it declares, not on pgx. Keep it
  that way — it is what lets the domain tests run without a database.
- HTTP response structs in `internal/api` are hand-written rather than reusing generated store
  types, so the wire contract does not silently change when the schema does.
- Multi-row writes go through `TxRunner.InTx`. Anything that must be all-or-nothing (like a
  scorecard plus its 18 score rows) belongs in one transaction.
- Errors: domain packages return sentinel errors / typed errors; `internal/api` owns the mapping
  from those to status codes and the `{"error":{"code","message","details"}}` envelope.
- `client/` is the Flutter app and the product. Keep it dependency-light (`http` only, `setState`
  plus one `ChangeNotifier` — no routing or state-management packages) and only surface endpoints
  that actually exist. Its API base URL comes from `--dart-define=API_BASE_URL`, so it is never
  hardcoded to a host.
- `debug-client/` is a debugging tool, not the product. Keep it dependency-light (React + Vite only).
  It calls same-origin relative paths through the Vite dev proxy, so it needs no CORS; a new
  top-level API path must be added to `proxy` in `debug-client/vite.config.ts`.
- CORS exists only for the Flutter client running in a browser, which is served from its own origin.
  It is off unless `CORS_ALLOWED_ORIGINS` is set, and the middleware is left out of the chain
  entirely when unset — keep it that way rather than defaulting it to `*`.
- The wire contract is mirrored by hand in three places: `internal/api`, `debug-client/src/types.ts`
  and `client/lib/models/`. That is deliberate — a response shape change should be a decision in each
  consumer, not a silent regeneration — but at a fourth consumer, generate from an OpenAPI spec.
- The Flutter client builds `PATCH` bodies by inserting only the keys it means to change, with an
  explicit `null` to clear a grade. Never serialize a whole model with nulls for untouched fields:
  that would wipe grades, for the absent-vs-null reason above.

## What this project is

A virtual golf scorecard app implementing "The Scoring Method" (a course-management/practice system — full rules in `docs/THE_SCORING_METHOD.md`). The repo holds the Go backend API, the Flutter mobile app that is its primary client, and a minimal React debug UI.

The mobile app was originally out of scope here and is not any more — the user experience is now the priority, and FR2 is deferred behind it.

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

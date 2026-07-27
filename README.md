# Scoring Method Scorecard — Backend

A Go backend for a virtual golf scorecard built around **The Scoring Method**, a course-management
system by PGA professional Will Robins that grades you against a 100-yard "scoring zone" rather than
strokes-to-par. Full rules: [docs/THE_SCORING_METHOD.md](docs/THE_SCORING_METHOD.md).

The mobile client is out of scope for this repo — this is the API that client will call. The design
is being worked as a systems-design exercise, so the architecture choices are meant to be justified
by the non-functional requirements (99.99% availability, no data loss, p95 < 300ms). [BRAIN_DUMP.md](BRAIN_DUMP.md) is the design source of truth.

## Stack

| Concern | Choice | Why |
| --- | --- | --- |
| HTTP | stdlib `net/http` | Go 1.22+ `ServeMux` matches on method + path pattern. No router dependency. |
| DB driver | `pgx/v5` (pgxpool) | Native Postgres protocol and pooling, for the p95 latency target. |
| Queries | [`sqlc`](https://sqlc.dev) | Plain SQL in, type-safe Go out. No ORM hiding the query plans. |
| Migrations | [`goose`](https://github.com/pressly/goose) | Plain up/down SQL files. |
| Local DB | Postgres 17 via Docker Compose | Mirrors the Aurora Postgres target. |

`goose` and `sqlc` are pinned as Go tools in `go.mod`, so there is nothing to install globally —
`go tool goose` / `go tool sqlc` work on a fresh clone.

## Prerequisites

- Go 1.26+ (`go.mod` pins it; older toolchains download it automatically unless you have set
  `GOTOOLCHAIN=local`)
- Docker (for local Postgres)

## Quickstart

```bash
make db-up      # start Postgres and wait until healthy
make migrate    # create the schema and seed a sample 18-hole course
make run        # serve on :8080
```

Then, in another shell:

```bash
curl -s localhost:8080/healthz
# {"status":"ok"}

# The seed migration creates these fixed IDs so this works on a fresh database.
COURSE=11111111-1111-4111-8111-111111111111
USER=22222222-2222-4222-8222-222222222222

curl -s -X POST localhost:8080/courses/$COURSE/start_round \
  -H 'content-type: application/json' \
  -d "{\"user_id\":\"$USER\"}" | jq
```

That returns a `201` with a new scorecard and one blank score row per hole.

> If port 8080 is taken, run `PORT=8081 make run`.

## Make targets

| Target | Does |
| --- | --- |
| `make db-up` / `make db-down` | Start / stop Postgres (the volume survives `db-down`) |
| `make db-psql` | Open a `psql` shell in the container |
| `make migrate` / `make migrate-down` | Apply / roll back migrations |
| `make sqlc` | Regenerate `internal/store` from `db/queries` + `db/migrations` |
| `make run` / `make build` | Run / compile the API |
| `make test` | Run all tests |

Configuration is read from the environment; see [.env.example](.env.example). `DATABASE_URL` is
required and the server refuses to start without it.

## API

All error responses share one envelope:

```json
{ "error": { "code": "course_not_found", "message": "course not found", "details": {} } }
```

### `GET /healthz`

Liveness. Always `200` while the process is up; deliberately does not touch the database, so a
database blip drains traffic instead of triggering a restart loop.

### `GET /readyz`

Readiness. `200` when the database is reachable, `503` with `code: "not_ready"` when it is not.

### `POST /courses/{course_id}/start_round`

Creates a scorecard and pre-creates one blank score row per hole, in a single transaction.

Request:

```json
{ "user_id": "uuid" }
```

`201` response:

```json
{
  "id": "uuid",
  "course_id": "uuid",
  "user_id": "uuid",
  "date": "2026-07-25",
  "status": "IN_PROGRESS",
  "scores": [
    {
      "id": "uuid",
      "hole_id": "uuid",
      "hole_number": 1,
      "par": 4,
      "yards": 412,
      "enter_zone_result": null,
      "down_in_three_result": null,
      "short_putt_result": null,
      "total_putts": null,
      "total_strokes": null
    }
  ]
}
```

The score rows are created up front and returned inline because the client needs a `score_id` to
address each hole when recording it. `null` grades mean "not yet played", which is distinct from
every graded outcome.

Errors: `400` `invalid_course_id` / `invalid_user_id` / `invalid_body`, `404` `course_not_found` /
`user_not_found`, `409` `round_in_progress` (with the in-progress `scorecard_id` in `details` so the
client can resume), `422` `course_has_no_holes`.

## Layout

```
cmd/api/            entrypoint, wiring, graceful shutdown
internal/api/       HTTP: router, middleware, handlers, wire types
internal/round/     domain logic for playing a round
internal/db/        pgx pool + transaction runner
internal/store/     sqlc-generated — do not hand-edit; run `make sqlc`
db/migrations/      goose migrations
db/queries/         SQL that sqlc compiles into internal/store
```

`internal/round` depends on interfaces (`Querier`, `TxRunner`), not on pgx, which is what lets the
domain tests run without a database.

## Status and roadmap

Working today: the schema, health/readiness probes, and `POST /courses/{id}/start_round`.

Next:

1. `PATCH /scorecards/{id}/scores/{score_id}` and `POST /scorecards/{id}/publish` — completes FR1.
2. The end-of-round assessment and practice plan (FR2), following the scenarios in
   [docs/THE_SCORING_METHOD.md](docs/THE_SCORING_METHOD.md) §3.
3. A minimal debug web UI for exercising the API.
4. Dockerfile, Kubernetes manifests, EKS — wiring `/healthz` and `/readyz` to the liveness and
   readiness probes.

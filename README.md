# Scoring Method Scorecard

A virtual golf scorecard built around **The Scoring Method**, a course-management system by PGA
professional Will Robins that grades you against a 100-yard "scoring zone" rather than
strokes-to-par. Full rules: [docs/THE_SCORING_METHOD.md](docs/THE_SCORING_METHOD.md).

Three pieces: a Go API, the Flutter app in `client/` that is its primary client, and a React debug
UI in `debug-client/`. The design is being worked as a systems-design exercise, so the architecture
choices are meant to be justified by the non-functional requirements (99.99% availability, no data
loss, p95 < 300ms). [BRAIN_DUMP.md](BRAIN_DUMP.md) is the design source of truth.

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
- Flutter, for the app in `client/` only — `brew install --cask flutter`. Running it on the iOS
  simulator additionally needs full Xcode; Chrome works without it.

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

That returns a `201` with a new scorecard and one blank score row per hole. The rest of the round
lifecycle, using the `id` from that response:

```bash
CARD=<scorecard_id from the 201>

curl -s localhost:8080/scorecards | jq                    # summaries, newest first
curl -s "localhost:8080/scorecards?status=IN_PROGRESS" | jq
curl -s localhost:8080/scorecards/$CARD | jq              # the full card

# record a hole, using a score id from the card above
SCORE=<score id from the card>
curl -s -X PATCH localhost:8080/scorecards/$CARD/scores/$SCORE \
  -H 'content-type: application/json' \
  -d '{"enter_zone_result":"CHECK","down_in_three_result":"X","short_putt_result":"CHECK","total_putts":2}' | jq

curl -s -X POST localhost:8080/scorecards/$CARD/publish | jq   # closes the round out
curl -s -i -X DELETE localhost:8080/scorecards/$CARD     # 204, scores cascade
```

`publish` returns `409 incomplete_scorecard` until every hole has all four grades, listing the ones
still missing in `details.missing_holes`.

A user may hold only one `IN_PROGRESS` card at a time, so a second `start_round` returns `409` until
the open one is published or deleted. The `409` body carries the open card's id in
`details.scorecard_id` so the client can resume it.

> If port 8080 is taken, run `PORT=8081 make run`.

## Clients

### Flutter app (`client/`)

The primary client: pick up a round, grade it hole by hole, publish it.

```bash
make client-get       # once
make client-run       # opens in Chrome
```

Running in a browser makes the app cross-origin to the API, so the server needs CORS — which it
leaves off entirely unless asked. `make client-run` pins the web port to 5100 so this origin stays
the same across restarts:

```bash
CORS_ALLOWED_ORIGINS=http://localhost:5100 make run
```

On the iOS simulator or a device that step is unnecessary, since native HTTP requests have no origin.
Point the app somewhere other than `localhost:8080` with `API_BASE_URL=... make client-run` — an
Android emulator needs `http://10.0.2.2:8080` to reach the host.

See [client/README.md](client/README.md).

### Debug web client (`debug-client/`)

A small React app that exercises every endpoint and shows the raw request/response for each call.
It reaches the API through the Vite dev proxy, so it is same-origin and needs no CORS:

```bash
make debug-client-install   # once
make debug-client-dev       # http://localhost:5173
```

See [debug-client/README.md](debug-client/README.md).

## Make targets

| Target | Does |
| --- | --- |
| `make db-up` / `make db-down` | Start / stop Postgres (the volume survives `db-down`) |
| `make db-psql` | Open a `psql` shell in the container |
| `make migrate` / `make migrate-down` | Apply / roll back migrations |
| `make sqlc` | Regenerate `internal/store` from `db/queries` + `db/migrations` |
| `make run` / `make build` | Run / compile the API |
| `make test` | Run all tests |
| `make client-get` / `make client-run` | Install deps / run the Flutter client in Chrome |
| `make client-analyze` / `make client-test` | Analyze / test the Flutter client |
| `make debug-client-install` / `make debug-client-dev` | Install / serve the debug web client on :5173 |

Configuration is read from the environment; see [.env.example](.env.example). `DATABASE_URL` is
required and the server refuses to start without it.

For the schema, the migration and codegen workflow, and an admin runbook, see
[docs/DATABASE.md](docs/DATABASE.md).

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

### `GET /scorecards/{scorecard_id}`

`200` with the same body as the `start_round` `201`. The card and its scores are read in one
transaction so they cannot come from different snapshots.

Errors: `400` `invalid_scorecard_id`, `404` `scorecard_not_found`.

### `GET /scorecards`

Card summaries, newest first. Optional query parameters: `user_id`, `status`
(`IN_PROGRESS` | `PUBLISHED`), and `limit` (1–200, default 50).

```json
{
  "scorecards": [
    {
      "id": "uuid",
      "course_id": "uuid",
      "course_name": "Sample Links (Par 72)",
      "user_id": "uuid",
      "date": "2026-07-30",
      "status": "IN_PROGRESS",
      "hole_count": 18,
      "holes_recorded": 7
    }
  ]
}
```

Summaries, not full cards: 50 cards would otherwise carry 900 score rows nobody asked for, which is
the wrong default under a p95 < 300ms budget. `holes_recorded` counts holes with a non-null
`enter_zone_result`, which is enough to show progress; fetch the card itself by id. The response is
an object rather than a bare array so pagination fields can be added later without breaking clients.

Errors: `400` `invalid_user_id` / `invalid_status` / `invalid_limit`.

### `PATCH /scorecards/{scorecard_id}/scores/{score_id}`

Records or corrects the grades for one hole. Every field is optional, but the body must set at least
one. Returns the single updated score, not the whole card — this fires once per hole as the player
walks the course, and re-sending 18 rows on every tap is the wrong default under a p95 < 300ms
budget.

```json
{
  "enter_zone_result": "CHECK",
  "down_in_three_result": "X",
  "short_putt_result": "PLUS",
  "total_putts": 2,
  "total_strokes": 5
}
```

An omitted field and an explicit `null` mean different things. Omitted leaves the column alone;
`null` clears that grade back to "not recorded", which is how a player undoes a mis-tap. Collapsing
the two — the usual `COALESCE(param, column)` update — would make a wrong grade impossible to
retract, so the `UpdateScore` query pairs each column with a `set_` flag instead, and the HTTP layer
decodes into an `optional[T]` because `encoding/json` cannot tell absent from null with a plain
pointer.

Grades are validated before they reach Postgres, so a bad value is a `400` naming the field rather
than a failed enum cast surfacing as a `500`.

The card is read `FOR UPDATE` first. That rejects edits to a published card — once a round is closed
its grades are the history FR2 assesses, not a draft — and holding the lock across the write stops a
concurrent publish landing between the status check and the update. The score is matched on
`scorecard_id` as well as `id`, so a score belonging to another card is not reachable through this
card's URL.

Errors: `400` `invalid_scorecard_id` / `invalid_score_id` / `invalid_body` / `empty_patch` /
`invalid_<field>`, `404` `scorecard_not_found` / `score_not_found`, `409` `scorecard_published`.

### `POST /scorecards/{scorecard_id}/publish`

Flips the card to `PUBLISHED` and returns it in full — this is the last call of a round, so the
client wants the final card. Publishing is what frees the user to start their next round, since only
one `IN_PROGRESS` card per user is permitted.

The status is read under a row lock and written in the same transaction, so two concurrent publishes
serialise and the second gets a `409` rather than silently re-publishing.

It also refuses a card with unrecorded holes. FR2's assessment reads the round as a whole, so a
diagnosis drawn from 11 of 18 holes would be a wrong answer rather than a partial one. A hole counts
as recorded once it has all four grades; `total_strokes` is not required, being context for the
player rather than one of the four things The Scoring Method grades. The completeness check runs
under the same lock as the status flip, so a `PATCH` cannot un-record a hole in between.

Errors: `400` `invalid_scorecard_id`, `404` `scorecard_not_found`, `409` `already_published` /
`incomplete_scorecard` (with the outstanding hole numbers in `details.missing_holes`).

### `DELETE /scorecards/{scorecard_id}`

`204` with no body. Hard delete; the score rows go with it via `ON DELETE CASCADE`. Deleting an
`IN_PROGRESS` card is how a user abandons an unfinished round, and it also releases the
one-active-round-per-user index.

Errors: `400` `invalid_scorecard_id`, `404` `scorecard_not_found`.

Published cards are deletable too, deliberately — it is the only way to remove a round — but that
sits awkwardly against the "no data loss" NFR. If published rounds become the history FR2 assessments
are derived from, this should become a soft delete or refuse published cards with a `409`.

## Layout

```
cmd/api/            entrypoint, wiring, graceful shutdown
internal/api/       HTTP: router, middleware, handlers, wire types
internal/round/     domain logic for playing a round
internal/db/        pgx pool + transaction runner
internal/store/     sqlc-generated — do not hand-edit; run `make sqlc`
db/migrations/      goose migrations
db/queries/         SQL that sqlc compiles into internal/store
client/             Flutter app — the primary client (self-contained; own pubspec)
debug-client/       React + Vite debug web client (self-contained; own package.json)
```

`internal/round` depends on interfaces (`Querier`, `TxRunner`), not on pgx, which is what lets the
domain tests run without a database.

## Status and roadmap

FR1 is done: a user can start a round, record Scoring Method grades for all 18 holes, and publish
it. That plus the schema, the health/readiness probes, listing and deleting rounds, a debug web
client covering all of it, and a Flutter app for playing a round hole by hole.

The current focus is the user experience, so FR2 is deliberately deferred. Next, in order — each one
written up in [backlog/](backlog/), with its constraints and the decisions still open:

1. Course discovery — `GET /courses` (search) and `GET /courses/{id}` with its holes. Until this
   exists both clients hardcode the seed course UUID, which is the app's biggest gap.
2. Auth — JWT with Sign in with Apple/Google, so `user_id` comes from a verified token instead of
   the request body.
3. A local-first write queue in the Flutter app, so a round survives a course with no signal. The
   API needs no changes for this: `PATCH` assigns fields rather than incrementing, so replaying a
   queued write is idempotent, and one scorecard per device means no merge. A bulk sync endpoint is
   a round-trip optimization to add only if 18 individual writes prove to be a problem.
4. The end-of-round assessment and practice plan (FR2), following the scenarios in
   [docs/THE_SCORING_METHOD.md](docs/THE_SCORING_METHOD.md) §3.
5. Dockerfile, Kubernetes manifests, EKS — wiring `/healthz` and `/readyz` to the liveness and
   readiness probes.

# Plan 01 — Backend Bootstrap

## Context

The repo is currently docs-only: `BRAIN_DUMP.md`, `docs/THE_SCORING_METHOD.md`, `CLAUDE.md`, `LICENSE`. There is no Go module, no database, no server, and no README. Everything designed in `BRAIN_DUMP.md` is still on paper.

The goal of this first milestone is to turn the design into a running vertical slice: a Postgres database with the real schema, a Go web server, and one endpoint working end-to-end — `POST /courses/{course_id}/start_round`. That endpoint is the right first choice because it exercises every layer (HTTP routing → request validation → a multi-statement transaction → typed DB access → JSON response), so once it works the remaining endpoints are fill-in-the-blank.

Deliberately **out of scope** for this milestone: EKS/Aurora/caching, auth, the assessment engine (FR2), and the debug web UI. Those get their own plans once the local stack runs.

### Stack decisions (confirmed with user)

| Concern | Choice | Why |
|---|---|---|
| HTTP | stdlib `net/http` | Go 1.22+ `ServeMux` handles `"POST /courses/{course_id}/start_round"` and `r.PathValue()` natively. Zero deps, and the whole request path is explainable in an interview. |
| DB driver | `pgx/v5` (pgxpool) | Native Postgres protocol, connection pooling, best-in-class performance for the p95 < 300ms target. |
| Queries | `sqlc` | Plain SQL in, type-safe Go out. No ORM hiding the query plans. |
| Migrations | `goose` | Simple up/down SQL files, installable as a Go tool (no global install). |
| Local DB | Docker Compose Postgres 17 | `psql` isn't installed locally; Compose v5 is. |

Local toolchain verified: Go 1.25.5, Docker 29.5.3, Compose v5.1.4.

---

## Target layout

```
├── README.md                       # new
├── go.mod / go.sum                 # new
├── docker-compose.yml              # new — postgres 17 + volume
├── Makefile                        # new — db-up, migrate, sqlc, run, test
├── sqlc.yaml                       # new
├── .env.example                    # new
├── .gitignore                      # new
├── cmd/api/main.go                 # new — wiring + graceful shutdown
├── internal/
│   ├── config/config.go            # new — env → Config struct
│   ├── api/
│   │   ├── router.go               # new — ServeMux + middleware chain
│   │   ├── middleware.go           # new — request ID, logging, recover
│   │   ├── errors.go               # new — JSON error envelope
│   │   ├── health.go               # new — /healthz, /readyz
│   │   └── rounds.go               # new — StartRound handler
│   ├── round/service.go            # new — domain logic for starting a round
│   └── store/                      # sqlc output (generated, committed)
└── db/
    ├── migrations/
    │   ├── 00001_init.sql          # new — enums + 5 tables
    │   └── 00002_seed_course.sql   # new — one 18-hole course
    └── queries/
        ├── courses.sql             # new
        └── rounds.sql              # new
```

---

## Steps

### 1. README

Write `README.md` covering: what the project is (one paragraph, link `docs/THE_SCORING_METHOD.md`), the stack table above, prerequisites (Go 1.25+, Docker), a **Quickstart** (`make db-up && make migrate && make run`, then a `curl` against `/healthz`), the API endpoints as currently designed, and a short "Project status / roadmap" section marking FR2 and EKS as not-yet-built. Link to `BRAIN_DUMP.md` as the design source of truth.

### 2. Module + tooling

```
go mod init github.com/robertbonagura/scoring-method-scorecard
go get github.com/jackc/pgx/v5
go get -tool github.com/pressly/goose/v3/cmd/goose
go get -tool github.com/sqlc-dev/sqlc/cmd/sqlc
```

The `-tool` directive (Go 1.24+) pins both tools in `go.mod` so they run as `go tool goose` / `go tool sqlc` with no global installs — worth it so the Makefile works on a fresh checkout.

`.gitignore`: `/bin/`, `.env`, `*.local`.

### 3. Database up

`docker-compose.yml` — single `postgres:17-alpine` service, port `5432`, named volume for durability across restarts, `POSTGRES_DB=scorecard`, and a `healthcheck` using `pg_isready` so `make migrate` can wait on it.

`.env.example` with `DATABASE_URL=postgres://postgres:postgres@localhost:5432/scorecard?sslmode=disable` and `PORT=8080`.

### 4. Schema migration — `db/migrations/00001_init.sql`

Translate the `BRAIN_DUMP.md` Data Schema directly. Use **native Postgres enum types** (`zone_result`, `down_in_three`, `short_putt`, `scorecard_status`) — sqlc generates real Go constant types from them, which keeps invalid grades unrepresentable in the handler layer.

Tables in FK order: `users`, `courses`, `holes`, `scorecards`, `scores`.

Points where the migration must go beyond what `BRAIN_DUMP.md` currently spells out:

- **`scores` result columns are nullable.** `start_round` pre-creates 18 blank `scores` rows so that `PATCH /scorecards/{id}/scores/{score_id}` has a `score_id` to address. Un-played holes therefore have `NULL` grades. `total_putts` / `total_strokes` likewise nullable.
- **`holes`**: `UNIQUE (course_id, number)`, and `CHECK (number BETWEEN 1 AND 18)`.
- **`scores`**: `UNIQUE (scorecard_id, hole_id)` — one grade row per hole per card. Note `BRAIN_DUMP.md` names this column `scorecard`; use `scorecard_id` for consistency with the other FKs and update the doc.
- **`scorecards`**: partial unique index `WHERE status = 'IN_PROGRESS'` on `(user_id)` so a user can't hold two open rounds — cheap guard that prevents a whole class of client bugs.
- `created_at timestamptz NOT NULL DEFAULT now()` on every table.
- Index `scores(scorecard_id)` — every read of a card fetches its scores.

`00002_seed_course.sql` inserts one real 18-hole course (name, par, yards, handicap per hole) plus one test user, so there is something to start a round against immediately. Keep it in a migration rather than a separate seed script for now — it's the fastest path to a working `curl`.

### 5. sqlc

`sqlc.yaml`: engine `postgresql`, schema `db/migrations`, queries `db/queries`, output `internal/store`, `sql_package: pgx/v5`, `emit_json_tags: true`, `emit_pointers_for_null_types: true`, and `overrides` mapping `uuid` → `github.com/google/uuid.UUID`.

Queries needed for this slice, in `db/queries/`:
- `GetCourse :one`
- `ListHolesByCourse :many` (ordered by `number`)
- `GetActiveScorecardForUser :one`
- `CreateScorecard :one`
- `CreateScoresForScorecard :copyfrom` (bulk-insert the 18 blank rows)
- `GetScorecardWithScores` — as `GetScorecard :one` + `ListScoresByScorecard :many`, assembled in Go rather than one join query.

Run `go tool sqlc generate` and **commit** `internal/store/` so a fresh clone builds without codegen.

### 6. Server skeleton — `cmd/api/main.go`

- Load config from env (`internal/config`), fail fast on a missing `DATABASE_URL`.
- `pgxpool.New` with a `context` ping at startup; tune `MaxConns` from config.
- Build the router, wrap in `http.Server` with `ReadHeaderTimeout` / `WriteTimeout` / `IdleTimeout` set.
- **Graceful shutdown**: listen for `SIGINT`/`SIGTERM`, `server.Shutdown(ctx)` with a timeout, then `pool.Close()`. This is required, not polish — it's what makes rolling deploys on EKS not drop in-flight requests, and it ties straight back to the 99.99% availability requirement.

`internal/api/middleware.go`: request ID, structured request logging via `log/slog`, and a `recover` that returns a 500 JSON envelope instead of killing the connection. Compose them as a small `func(http.Handler) http.Handler` chain — no framework needed.

`internal/api/health.go`:
- `GET /healthz` → always 200, no DB touch (k8s **liveness**).
- `GET /readyz` → `pool.Ping` with a short timeout, 503 on failure (k8s **readiness**).

Splitting these now means the k8s manifests later just point at the right path — a DB blip should drain traffic, not restart pods.

### 7. First endpoint — `POST /courses/{course_id}/start_round`

Handler in `internal/api/rounds.go`, logic in `internal/round/service.go`.

Flow:
1. Parse `course_id` from `r.PathValue("course_id")`, decode `{user_id}` from the body; 400 on malformed UUIDs.
2. Verify course exists → 404 if not.
3. Reject if the user already has an `IN_PROGRESS` scorecard → **409 Conflict** with the existing scorecard ID in the error body.
4. **In one transaction** (`pool.Begin` → `store.New(tx)`): insert the `scorecards` row, load the course's holes, bulk-insert one blank `scores` row per hole, commit. Atomicity here is the point — a card with 11 of 18 score rows would be silently broken.
5. Respond `201` with the scorecard **including its scores array**, each entry carrying `id`, `hole_number`, `par`, `yards`. Note: `BRAIN_DUMP.md` says `Response 201: Scorecard`; the client needs the `score_id`s to issue PATCHes, so the response must embed them. Update the doc.

Keep HTTP types (`internal/api`) separate from generated store types — hand-write the response structs so the wire format doesn't shift every time the schema does.

### 8. Tests

Two, both cheap and both worth having:
- `internal/round/service_test.go` — the 409 duplicate-round rule and the "one score row per hole" invariant, against a fake store interface.
- `internal/api/rounds_test.go` — `httptest` round-trip for the 400 (bad UUID) and 404 (unknown course) paths.

Skip integration tests against real Postgres this milestone; add `testcontainers-go` in a later plan once there are more queries to justify it.

### 9. Sync `BRAIN_DUMP.md`

`CLAUDE.md` designates it the source of truth, so fold back the four deltas above: nullable score result columns, `scorecard` → `scorecard_id`, the `start_round` 201 body embedding scores, and the new 409 response. Add the `/healthz` + `/readyz` endpoints in the documented `METHOD /path` + `Request:`/`Response:` style.

### 10. Update `CLAUDE.md`

It currently says "no build, lint, or test commands to run." Replace the Project status section with the real commands (`make db-up`, `make migrate`, `make sqlc`, `make run`, `make test`) and note that `internal/store/` is generated — never hand-edit it.

---

## Verification

```bash
make db-up                 # compose up -d, waits for pg_isready
make migrate               # go tool goose up
make sqlc                  # regenerate; git diff should be empty
make run                   # server on :8080

curl -s localhost:8080/healthz                    # {"status":"ok"}
curl -s localhost:8080/readyz                     # {"status":"ok"}

COURSE=$(<id from seed migration>)
USER=$(<id from seed migration>)

# happy path → 201, scorecard with 18 scores
curl -s -X POST localhost:8080/courses/$COURSE/start_round \
  -H 'content-type: application/json' -d "{\"user_id\":\"$USER\"}" | jq

# same call again → 409
# bad course uuid → 404 ; malformed body → 400
```

Then confirm in the DB that the transaction landed whole:

```bash
docker compose exec postgres psql -U postgres -d scorecard \
  -c "SELECT s.id, count(sc.*) FROM scorecards s
      JOIN scores sc ON sc.scorecard_id = s.id GROUP BY s.id;"
# expect exactly 18 per scorecard
```

Finally `make test`, and kill the server with Ctrl-C to confirm graceful shutdown logs rather than an abrupt exit.

---

## Next plans (not this milestone)

1. `PATCH /scorecards/{id}/scores/{score_id}` + `POST /scorecards/{id}/publish` — completes FR1.
2. FR2 assessment engine — rules over the aggregates, matching the three scenarios in `docs/THE_SCORING_METHOD.md` §3.
3. Debug web UI.
4. Dockerfile → k8s manifests → EKS, wiring `/healthz` and `/readyz` to the probes.

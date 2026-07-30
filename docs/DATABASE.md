# Database Guide

How the database layer of this service is put together today, and what you need to know to change
it, run it, and operate it.

Scope: local development against Postgres 17 in Docker Compose. The production target is Aurora
PostgreSQL on AWS (see [BRAIN_DUMP.md](../BRAIN_DUMP.md)), but nothing is deployed yet — the
[Production notes](#production-notes-aurora) section flags what would have to change.

---

## 1. The moving parts

Six things make up "the database" in this repo. They are separate on purpose, and three of them are
generated or derived, so knowing which file is the source of truth matters.

| Piece | Lives in | Source of truth? | Owned by |
| --- | --- | --- | --- |
| Schema definition | `db/migrations/*.sql` | **Yes** | You (hand-written goose SQL) |
| Seed data | `db/migrations/00002_seed_course.sql` | **Yes** | You |
| Query definitions | `db/queries/*.sql` | **Yes** | You (hand-written SQL) |
| Type-safe Go bindings | `internal/store/` | No — generated | `sqlc`, via `make sqlc` |
| Connection pool + transactions | `internal/db/db.go` | **Yes** | You |
| Local Postgres instance | `docker-compose.yml` | **Yes** | You |

The dependency arrow runs one way:

```
db/migrations/  ──┐
                  ├──> sqlc ──> internal/store/ ──> internal/round/ ──> internal/api/
db/queries/     ──┘
```

`sqlc` reads the **migrations** to learn the schema and the **queries** to learn what you want to
run, then emits Go. It never touches a live database. That means a schema change is not real to the
Go code until you run `make sqlc`, and a query that does not compile against the migrations is a
build-time failure rather than a 3 a.m. runtime one.

### Tool versions

`goose` and `sqlc` are pinned as Go tools in `go.mod` — there is nothing to install globally, and
everyone gets the same version:

```
github.com/pressly/goose/v3 v3.27.3   -> go tool goose
github.com/sqlc-dev/sqlc    v1.31.1   -> go tool sqlc
```

Always invoke them as `go tool goose` / `go tool sqlc` (which is what the Makefile does). A globally
installed `goose` or `sqlc` on your `$PATH` may be a different version and can generate different
output.

---

## 2. Running the database locally

### Start / stop

```bash
make db-up     # docker compose up -d --wait postgres  (blocks until pg_isready passes)
make db-down   # docker compose down — KEEPS the data volume
make db-psql   # psql shell inside the container
make migrate   # apply all pending migrations
```

The compose service:

| Setting | Value |
| --- | --- |
| Image | `postgres:17-alpine` |
| Container | `scorecard-postgres` |
| User / password | `postgres` / `postgres` |
| Database | `scorecard` |
| Port | `5432` published to the host |
| Volume | named volume `pgdata` → `/var/lib/postgresql/data` |
| Healthcheck | `pg_isready -U postgres -d scorecard`, every 2s, 15 retries |

The healthcheck plus `--wait` is what makes `make db-up && make migrate` safe to run back to back in
a script — `db-up` does not return until Postgres accepts connections.

### Resetting

`make db-down` deliberately keeps the volume, so your data survives a restart. To wipe and start
clean:

```bash
docker compose down -v   # removes the pgdata volume
make db-up && make migrate
```

### Connection string

Every consumer reads the same `DATABASE_URL`. The default (Makefile and `.env.example`) is:

```
postgres://postgres:postgres@localhost:5432/scorecard?sslmode=disable
```

Override it per-invocation for any target:

```bash
make migrate DATABASE_URL="postgres://user:pass@otherhost:5432/scorecard?sslmode=require"
```

The app reads it straight from the environment (`internal/config/config.go`) and **fails at startup
if it is unset** — there is no fallback to a default database, so a misconfigured deployment crashes
loudly instead of quietly serving errors.

Other database-relevant environment variables:

| Var | Default | Effect |
| --- | --- | --- |
| `DATABASE_URL` | *(required)* | pgx connection string |
| `DB_MAX_CONNS` | `10` | `pgxpool` max connections **per process** |
| `PORT` | `8080` | HTTP listen port |
| `LOG_LEVEL` | `info` | slog level |

---

## 3. Schema

Applied objects, as of migration `00002`:

```
Tables:   users, courses, holes, scorecards, scores, goose_db_version
Enums:    zone_result, down_in_three, short_putt, scorecard_status
Indexes:  10 (see §3.4)
```

### 3.1 Enums

These are **native Postgres enum types**, not text with a `CHECK`. That is deliberate: sqlc turns a
native enum into a real Go constant type (`store.ZoneResult`, etc.), so an invalid grade is
unrepresentable above the store layer rather than being caught at runtime.

| Type | Values | Scorecard meaning |
| --- | --- | --- |
| `zone_result` | `CHECK`, `X`, `O` | Entered the 100-yard scoring zone in regulation: yes / no / penalty-OB-unplayable |
| `down_in_three` | `CHECK`, `X` | Holed out in ≤3 shots once inside the zone |
| `short_putt` | `CHECK`, `X`, `PLUS` | Made a putt ≤4 ft; `PLUS` = bonus, made a longer one |
| `scorecard_status` | `IN_PROGRESS`, `PUBLISHED` | Card lifecycle |

`CHECK` and `PLUS` are the ASCII spellings of the ✓ and + marks on the paper scorecard
(`docs/THE_SCORING_METHOD.md` §2). `CHECK` here has nothing to do with SQL `CHECK` constraints.

> **Gotcha when adding an enum value.** A new value cannot be *used* in the same transaction that
> added it, and goose wraps each migration in a transaction. See
> [§4.4](#44-adding-a-value-to-an-enum).

### 3.2 Tables

```sql
users
  id         uuid PK  DEFAULT gen_random_uuid()
  name       text NOT NULL
  handicap   real                       -- nullable: a new player may not have one
  created_at timestamptz NOT NULL DEFAULT now()

courses
  id         uuid PK  DEFAULT gen_random_uuid()
  name       text NOT NULL
  created_at timestamptz NOT NULL DEFAULT now()

holes
  id         uuid PK  DEFAULT gen_random_uuid()
  course_id  uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE
  number     int  NOT NULL CHECK (number BETWEEN 1 AND 18)
  yards      int  NOT NULL CHECK (yards > 0)
  par        int  NOT NULL CHECK (par BETWEEN 3 AND 5)
  handicap   int  NOT NULL CHECK (handicap BETWEEN 1 AND 18)
  created_at timestamptz NOT NULL DEFAULT now()
  UNIQUE (course_id, number)

scorecards
  id         uuid PK  DEFAULT gen_random_uuid()
  course_id  uuid NOT NULL REFERENCES courses(id)      -- no ON DELETE: RESTRICT
  user_id    uuid NOT NULL REFERENCES users(id)        -- no ON DELETE: RESTRICT
  date       date NOT NULL DEFAULT CURRENT_DATE
  status     scorecard_status NOT NULL DEFAULT 'IN_PROGRESS'
  created_at timestamptz NOT NULL DEFAULT now()

scores
  id                   uuid PK  DEFAULT gen_random_uuid()
  scorecard_id         uuid NOT NULL REFERENCES scorecards(id) ON DELETE CASCADE
  hole_id              uuid NOT NULL REFERENCES holes(id)      -- no ON DELETE: RESTRICT
  enter_zone_result    zone_result        -- NULL = not yet recorded
  down_in_three_result down_in_three      -- NULL = not yet recorded
  short_putt_result    short_putt         -- NULL = not yet recorded
  total_putts          int CHECK (total_putts   >= 0)
  total_strokes        int CHECK (total_strokes >  0)
  created_at           timestamptz NOT NULL DEFAULT now()
  updated_at           timestamptz NOT NULL DEFAULT now()
  UNIQUE (scorecard_id, hole_id)
```

`gen_random_uuid()` is built into Postgres 13+, so **no `pgcrypto` extension is required**. Do not
add one; Aurora PostgreSQL 13+ has it too.

### 3.3 The design decisions worth knowing before you change anything

**Nullable grade columns are load-bearing.** `start_round` pre-creates one blank `scores` row per
hole so the client has a `score_id` to `PATCH` against. A hole that has not been played holds NULL,
and NULL is a *distinct state* from every graded outcome — it is not the same as an `X`. If you ever
make these `NOT NULL` with a default, you destroy the "not yet played" state and the end-of-round
assessment (FR2) will grade unplayed holes as failures.

**One active round per user is enforced in the database, not in Go.**

```sql
CREATE UNIQUE INDEX scorecards_one_active_per_user
    ON scorecards (user_id)
    WHERE status = 'IN_PROGRESS';
```

A partial unique index. `internal/round/service.go` reads for an active card first *and* catches
SQLSTATE `23505` from the insert, because the read-then-insert has a race window that only the index
can close. If you drop or weaken this index, a retried `start_round` silently leaves two open cards
and the client has no way to pick.

**`scores UNIQUE (scorecard_id, hole_id)`** guarantees one grade row per hole per card, which is
what lets `CreateScores` use a bulk `COPY` without worrying about duplicates.

**Cascade behaviour is asymmetric and that is intentional.** Deleting a course cascades to its holes
(a hole has no meaning without its course), and deleting a scorecard cascades to its scores. But
`scorecards → courses/users` and `scores → holes` have **no** `ON DELETE`, so they default to
`RESTRICT`: you cannot delete a course or a user that has ever been played. Recorded rounds are not
supposed to be silently destroyed by an admin cleaning up a course list.

### 3.4 Indexes

| Index | Table | Purpose |
| --- | --- | --- |
| `users_pkey`, `courses_pkey`, `holes_pkey`, `scorecards_pkey`, `scores_pkey` | all | Primary keys |
| `holes_course_id_number_key` | holes | `UNIQUE (course_id, number)`; also serves `ListHolesByCourse` |
| `scorecards_one_active_per_user` | scorecards | Partial unique — one open round per user; also serves `GetActiveScorecardForUser` |
| `scores_scorecard_id_hole_id_key` | scores | `UNIQUE (scorecard_id, hole_id)` |
| `scores_scorecard_id_idx` | scores | Every read of a card fetches all its scores |

`scores_scorecard_id_idx` is technically redundant with the leading column of
`scores_scorecard_id_hole_id_key` and could be dropped to save a write on every insert — it is kept
as an explicit statement of the access pattern. If you are tuning write throughput, this is the
first thing to reconsider.

Missing FK indexes are noted in [§8](#8-known-gaps).

### 3.5 Seed data

`00002_seed_course.sql` inserts one user, one course, and its 18 holes with **fixed UUIDs** so the
README's curl examples work against a fresh database:

```
course 11111111-1111-4111-8111-111111111111   "Sample Links (Par 72)"
user   22222222-2222-4222-8222-222222222222   "Test Player" (handicap 14.2)
```

**This is a migration, so it runs everywhere `make migrate` runs, including production.** That is a
deliberate convenience for a pre-production project and a thing to remove or gate before any real
deployment. See [§8](#8-known-gaps).

---

## 4. Migrations (goose)

### 4.1 How it works

Plain SQL files in `db/migrations/`, versioned by their numeric prefix, with `-- +goose Up` and
`-- +goose Down` sections. goose tracks what has been applied in a `goose_db_version` table it
creates automatically:

```
 id | version_id | is_applied |          tstamp
----+------------+------------+----------------------------
  1 |          0 | t          | 2026-07-25 09:41:24
  2 |          1 | t          | 2026-07-25 09:41:24
  3 |          2 | t          | 2026-07-25 09:41:24
```

Each migration runs inside a transaction, so a failure rolls the whole file back — you never get a
half-applied schema.

```bash
make migrate                                       # up: apply everything pending
make migrate-down                                  # down: roll back ONE migration
go tool goose -dir db/migrations status            # what is applied  (needs env, see below)
go tool goose -dir db/migrations version           # current version
go tool goose -dir db/migrations validate          # parse the files without running them
```

`validate` is worth running in CI — it catches a malformed annotation or a missing `Down` section
before a deploy discovers it.

The bare `go tool goose` invocations need the driver and connection string in the environment; the
Makefile sets them for you. To run one by hand:

```bash
GOOSE_DRIVER=postgres \
GOOSE_DBSTRING="postgres://postgres:postgres@localhost:5432/scorecard?sslmode=disable" \
go tool goose -dir db/migrations status
```

### 4.2 The rules

1. **Never edit a migration that has been applied anywhere.** goose keys off the version number, not
   the file contents, so an edit to `00001_init.sql` will simply never run again on a database that
   already has it — and your local database and everyone else's will silently diverge. Add a new
   file instead. This is non-negotiable once anything but your laptop has the schema.
2. **Always write the `Down` section.** `make migrate-down` is the escape hatch during a bad deploy.
   A migration with an empty or wrong `Down` is a one-way door.
3. **Number sequentially with the zero-padded prefix** (`00003_add_assessments.sql`). goose defaults
   to timestamp-based versions, so pass `-s` to get sequential ones:

   ```bash
   go tool goose -dir db/migrations -s create add_assessments sql
   ```
4. **Run `make sqlc` after any schema change**, then `make test`. Skipping this is the single most
   common way to break the build: the Go in `internal/store/` still describes the old schema.

### 4.3 The `StatementBegin` / `StatementEnd` annotations

`00001_init.sql` wraps its whole body in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
Those markers tell goose "do not try to split this on semicolons, send it as one unit". They exist
for statements that legitimately contain semicolons (function bodies, `DO $$ ... $$` blocks), and
using them around a whole file works fine — but note that an error inside the block is reported
against the block, not the individual statement, which makes debugging a large migration harder.
For a new small migration you can leave them off entirely.

### 4.4 Adding a value to an enum

The one migration shape that needs special handling. Adding the value alone is fine and needs no
annotation — verified against this repo's Postgres 17:

```sql
-- +goose Up
ALTER TYPE zone_result ADD VALUE 'SOMETHING_NEW';

-- +goose Down
-- Postgres cannot remove a value from an enum; see below.
```

Two things to internalise:

- **A new enum value cannot be used in the same transaction that added it.** Since Postgres 12 the
  `ALTER TYPE ... ADD VALUE` itself runs happily inside a transaction, so a migration that only adds
  values works as-is. But the moment the same migration *references* the new value — a backfill
  `UPDATE`, a new column default, a partial index predicate — it fails with:

  ```
  ERROR:  unsafe use of new value "SOMETHING_NEW" of enum type zone_result
  HINT:   New enum values must be committed before they can be used.
  ```

  Two ways out: split it into two migrations (add the value, then use it), or mark the migration
  `-- +goose NO TRANSACTION` so each statement autocommits. Splitting is safer — with
  `NO TRANSACTION` a failure halfway through leaves the migration partly applied.
- **Postgres cannot drop an enum value.** A real rollback means creating a new type, `ALTER TABLE
  ... ALTER COLUMN ... TYPE new_type USING ...`, and dropping the old one — which takes an
  `ACCESS EXCLUSIVE` lock on the table. Plan enum changes as forward-only.

### 4.5 Deployment note

Migrations are read from `db/migrations/` **on disk at run time** (`-dir db/migrations`); they are
not embedded in the API binary. Whatever runs them in production — a Kubernetes `Job`, an init
container, a CI step — needs the SQL files present. Do not run them from the API pods themselves:
with multiple replicas you get N concurrent migration attempts. (goose takes a lock, so this is
mostly safe rather than corrupting, but it makes rollouts slow and failures confusing.)

---

## 5. Queries and code generation (sqlc)

### 5.1 Configuration

`sqlc.yaml`:

```yaml
version: "2"
sql:
  - engine: postgresql
    schema: db/migrations      # schema is read from the migrations
    queries: db/queries        # your SQL
    gen:
      go:
        package: store
        out: internal/store
        sql_package: pgx/v5
        emit_json_tags: true
        emit_pointers_for_null_types: true    # nullable col -> *T, not sql.NullT
        emit_empty_slices: true               # :many returns [] not nil
        overrides:                            # uuid -> github.com/google/uuid.UUID
```

`emit_pointers_for_null_types: true` is why `Score.EnterZoneResult` is `*ZoneResult` and
`Score.TotalPutts` is `*int32`. It is what makes "NULL means not yet played" natural to express in
Go. If you turn it off, every nullable field becomes a `NullXxx` struct and a lot of call sites
change.

### 5.2 Writing a query

Queries live in `db/queries/*.sql`, one file per rough domain area (`users.sql`, `courses.sql`,
`rounds.sql`). Each gets a magic comment naming the generated method and its cardinality:

```sql
-- name: GetCourse :one          -> (Course, error), pgx.ErrNoRows when missing
-- name: ListHolesByCourse :many -> ([]Hole, error)
-- name: CreateScorecard :one    -> uses RETURNING *
-- name: CreateScores :copyfrom  -> bulk COPY, returns (int64, error)
```

`:exec`, `:execrows`, and `:batchexec` are also available and will be needed for the upcoming
`PATCH` and `publish` endpoints.

`CreateScores :copyfrom` is worth calling out — it compiles to a Postgres `COPY`, so the 18 blank
score rows go in as one protocol operation instead of 18 round trips. That directly serves the
p95 < 300 ms target. `copyfrom` cannot use `RETURNING`, which is why `StartRound` re-reads the rows
with `ListScoresByScorecard` afterwards.

### 5.3 Regenerating

```bash
make sqlc        # go tool sqlc generate
```

Rules:

- **Never hand-edit anything in `internal/store/`.** Every file there starts with
  `// Code generated by sqlc. DO NOT EDIT.` and the next `make sqlc` will discard your change.
  Change `db/queries/` or `db/migrations/` and regenerate.
- sqlc validates your SQL against the migrations. A typo'd column name is a `make sqlc` failure, not
  a runtime error — this is the main reason the schema lives in migrations rather than a separate
  `schema.sql`.
- Commit the generated output. It is part of the build.

Full loop for a schema change:

```bash
# 1. write db/migrations/00003_xxx.sql (Up and Down)
# 2. write or update db/queries/*.sql
make migrate      # apply locally
make sqlc         # regenerate internal/store
make test         # domain tests run without a database; they will catch signature drift
go vet ./... && gofmt -l .
```

---

## 6. How the application talks to the database

### 6.1 Connection pool

`internal/db/db.go` is the only file outside `internal/store/` that imports pgx. It owns:

```go
cfg.MaxConns        = DB_MAX_CONNS   // default 10
cfg.MaxConnLifetime = time.Hour
cfg.MaxConnIdleTime = 30 * time.Minute
```

`Connect` pings with a 5-second timeout before returning, so the process refuses to start against an
unreachable database rather than coming up and failing every request.

**`MaxConns` is per process.** With 10 replicas at the default you are asking Postgres for up to 100
connections; stock `max_connections` is 100 and Aurora scales it with instance size. Size
`DB_MAX_CONNS × replicas` against the actual server limit before scaling out, and consider RDS Proxy
or pgbouncer rather than raising `max_connections`.

`MaxConnLifetime = 1h` matters for Aurora specifically: it guarantees connections are recycled, so
after a failover promotes a new writer, stale connections drain within an hour instead of pinning to
a demoted node.

### 6.2 Transactions

`round.Service` never sees pgx. It declares two interfaces it needs — `Querier` (the subset of
generated methods) and `TxRunner` — and `internal/db` adapts the pool to them. That indirection is
what lets `internal/round/service_test.go` run with no database at all.

`TxRunner.InTx` begins a transaction, hands `fn` a `*store.Queries` bound to it, commits on success
and rolls back on any error or panic (the deferred `Rollback` is a no-op after `Commit`).

**Anything that must be all-or-nothing goes through `InTx`.** `StartRound` is the model: it reads
the course, reads the user, checks for an active round, inserts the scorecard, and bulk-inserts 18
score rows — all in one transaction. A card holding 11 of 18 rows would be a silently unfinishable
round. Doing the validation reads *inside* the same transaction also narrows the check-then-act
window; the partial unique index closes what remains.

Isolation level is the pgx default, **READ COMMITTED**. Nothing currently depends on anything
stronger; the uniqueness guarantee comes from the index, not from isolation.

### 6.3 Error mapping

Domain packages return sentinel/typed errors; `internal/api` maps them to status codes. The two
database-specific translations:

| Database signal | Becomes |
| --- | --- |
| `pgx.ErrNoRows` | `round.ErrCourseNotFound` / `ErrUserNotFound` → HTTP 404 |
| SQLSTATE `23505` (unique violation) | `round.ErrActiveRound` → HTTP 409 `round_in_progress` |

If you add a constraint that the application can plausibly violate, add the matching SQLSTATE
translation too, or clients get a bare 500.

### 6.4 Health probes

- `GET /healthz` — liveness. **Deliberately does not touch the database.** A database blip should
  drain traffic via readiness, not restart every pod.
- `GET /readyz` — readiness. `pool.Ping` with a 2-second timeout; `503 not_ready` on failure, so an
  instance that cannot serve is pulled from the load balancer.

Keep that split. Wiring liveness to the database is how a brief failover turns into a full restart
storm.

---

## 7. Admin runbook

### Inspect

```bash
make db-psql                      # psql shell in the container

# inside psql:
\dt                               # tables
\d+ scores                        # one table in full: columns, constraints, indexes
\dT+                              # enum types and their values
\di                               # indexes
SELECT * FROM goose_db_version ORDER BY id;
```

From the host without a shell:

```bash
docker exec scorecard-postgres psql -U postgres -d scorecard -c '\d+ scorecards'
```

### Backup and restore (local)

```bash
# dump
docker exec scorecard-postgres pg_dump -U postgres -d scorecard -Fc > scorecard.dump

# restore into a clean database
docker exec -i scorecard-postgres pg_restore -U postgres -d scorecard --clean --if-exists < scorecard.dump

# schema only, useful for diffing what migrations actually produced
docker exec scorecard-postgres pg_dump -U postgres -d scorecard --schema-only > schema.sql
```

### Verify the schema matches the migrations

A database that drifted from `db/migrations/` is the failure mode goose cannot detect for you.
Cheapest check:

```bash
docker compose down -v && make db-up && make migrate    # rebuild from scratch
docker exec scorecard-postgres pg_dump -U postgres -d scorecard --schema-only > /tmp/fresh.sql
# diff /tmp/fresh.sql against a dump of the suspect database
```

### Common tasks

**Add a course.** There is no admin endpoint yet, so this is SQL. Holes must be 1–18 with unique
numbers per course:

```sql
INSERT INTO courses (name) VALUES ('Pebble Beach') RETURNING id;
INSERT INTO holes (course_id, number, yards, par, handicap) VALUES
  ('<course-id>', 1, 380, 4, 6),
  ...;
```

**Find a stuck round.** The partial unique index means a user with an abandoned card cannot start a
new one — they get a 409. To see them:

```sql
SELECT s.id, u.name, c.name AS course, s.date
FROM scorecards s
JOIN users u ON u.id = s.user_id
JOIN courses c ON c.id = s.course_id
WHERE s.status = 'IN_PROGRESS'
ORDER BY s.date;
```

Resolve by publishing (`UPDATE scorecards SET status='PUBLISHED' WHERE id = ...`) or deleting the
card (which cascades its scores). There is no "abandon round" endpoint yet.

**Check a card's completeness:**

```sql
SELECT h.number, s.enter_zone_result, s.down_in_three_result,
       s.short_putt_result, s.total_putts, s.total_strokes
FROM scores s JOIN holes h ON h.id = s.hole_id
WHERE s.scorecard_id = '<id>'
ORDER BY h.number;
```

### Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `DATABASE_URL is required` at startup | Env var unset | Export it or use `make run`, which sets the default |
| `ping database: ... connection refused` | Postgres not running | `make db-up` |
| `make migrate` hangs | Container still starting | `docker compose ps`; `--wait` should prevent this |
| Port 5432 already allocated | Another Postgres on the host | Stop it, or change the published port in `docker-compose.yml` and `DATABASE_URL` |
| sqlc: `column "x" does not exist` | Query references a column no migration creates | Fix the query or add the migration — sqlc reads `db/migrations`, not the live database |
| Go build fails on `store.XxxParams` after a schema change | Forgot to regenerate | `make sqlc` |
| `409 round_in_progress` for a user you expect to be free | Abandoned `IN_PROGRESS` card | See "Find a stuck round" |
| `unsafe use of new value ... of enum type` | Migration adds an enum value and uses it in the same transaction | Split into two migrations ([§4.4](#44-adding-a-value-to-an-enum)) |

---

## 8. Known gaps

Real issues in the current state, not hypotheticals. Worth knowing before you build on top of them.

**`scores.updated_at` is never written.** It has `DEFAULT now()` and `NOT NULL`, but nothing sets it
on update — there is no trigger, and no `UPDATE` statement exists yet. The column is currently
always equal to `created_at`. When `PATCH /scorecards/{id}/scores/{score_id}` lands it must either
set `updated_at = now()` explicitly in the query or a `BEFORE UPDATE` trigger must be added. Do not
assume the column is meaningful today.

**Foreign keys without covering indexes.** `scores.hole_id`, `scorecards.course_id`, and
`scorecards.user_id` are all `RESTRICT` FKs with no index on the child side. Every delete or update
of a parent row has to sequentially scan the child table to check the constraint. Harmless at
current data volumes, worth fixing before real traffic.

**`scorecards.date` uses `CURRENT_DATE`,** which resolves in the *server's* time zone (UTC in the
container). A player teeing off at 6 p.m. in Hawaii gets tomorrow's date on their card. If round
dates matter to users, the client should send the date or the schema should store a timestamptz plus
the player's zone.

**Seed data ships in a migration.** `00002_seed_course.sql` inserts a test user and course wherever
migrations run. Its `Down` also deletes the course and user — which will *fail* once any scorecard
references them, because those FKs are `RESTRICT`. Roll back `00002` only on a database with no
recorded rounds. Before any real deployment, move seeding out of `db/migrations/` into a separate
dev-only step.

**Credentials are `postgres`/`postgres` and the app connects as the superuser.** Fine locally.
Production wants a dedicated least-privilege role — `SELECT, INSERT, UPDATE, DELETE` on the
application tables, no `CREATE`, and a separate migration role that does have DDL rights.

**`sslmode=disable` everywhere,** including `.env.example`. Aurora requires TLS; that default must
not follow the config into production.

**`handicap real`.** A float for a value that is always one decimal place. `numeric(3,1)` would be
exact. Cosmetic, but it is a schema change, so it gets cheaper the sooner it happens.

**No optimistic concurrency on `scores`.** Two clients patching the same hole is last-write-wins.
Whether that matters depends on whether one round can be open on two devices — worth deciding before
the `PATCH` endpoint ships.

---

## 9. Production notes (Aurora)

Nothing is deployed yet. What changes when it is, tied to the stated non-functional requirements
(99.99% availability, no data loss, p95 < 300 ms):

**Availability.** Aurora PostgreSQL with a writer plus at least one reader in a second AZ; failover
is DNS-based, so the application must reconnect rather than assume a stable endpoint —
`MaxConnLifetime = 1h` already helps, and pgx retries on a dead connection. Point the app at the
cluster **writer** endpoint. The current workload is entirely writes-then-immediate-reads inside one
transaction, so there is nothing to route to a reader yet; the FR2 assessment reads would be the
first candidate.

**Durability.** Aurora's storage layer replicates six ways across three AZs, which is the
"no data loss" requirement met at the infrastructure level. Add backup retention and a tested PITR
restore procedure — untested backups are not backups.

**Latency.** The pieces that serve p95 < 300 ms today are the `COPY`-based bulk insert, the single
round trip per request, and connection pooling. Watch `pg_stat_statements` for the `start_round`
transaction. The BRAIN_DUMP's proposed cache for players in an active round is the next lever if the
read path becomes the bottleneck.

**Migrations in the cluster.** Run them as a Kubernetes `Job` or CI step, not from the API pods
([§4.5](#45-deployment-note)). The pods should come up against a schema that already exists.

**Connection limits.** Aurora's `max_connections` scales with instance class. Budget
`DB_MAX_CONNS × replica count` plus headroom for migrations and admin sessions, and prefer RDS Proxy
over raising the limit — connection storms during a failover are a classic way to turn a 30-second
blip into a multi-minute outage.

---

## Reference

| File | What it is |
| --- | --- |
| `docker-compose.yml` | Local Postgres 17 service and volume |
| `Makefile` | Every database command; `DATABASE_URL` default |
| `.env.example` | Environment variables the app reads |
| `sqlc.yaml` | Code generation config |
| `db/migrations/00001_init.sql` | Schema: enums, five tables, indexes |
| `db/migrations/00002_seed_course.sql` | Test user + 18-hole sample course, fixed UUIDs |
| `db/queries/*.sql` | Hand-written SQL that sqlc compiles |
| `internal/db/db.go` | Pool configuration, `TxRunner.InTx` |
| `internal/store/` | Generated — do not edit |
| `internal/round/service.go` | Transaction usage, error mapping |
| [`BRAIN_DUMP.md`](../BRAIN_DUMP.md) | Design source of truth for schema and API |
| [`docs/THE_SCORING_METHOD.md`](THE_SCORING_METHOD.md) | What the enum values mean |

# 01 — Course discovery

**Status:** not started. **Executed by:** —

## Why

Both clients hardcode the course UUID seeded by `db/migrations/00002_seed_course.sql` —
`client/lib/seed_ids.dart` and `debug-client/src/components/StartRoundForm.tsx:8`. That means the app
only works against a freshly seeded database and can only ever play one course, which is the single
biggest gap between it and something a person could use.

It is also what gives the Flutter app a real first screen. Today `RoundsScreen` opens on a list of
rounds and a start button wired to a constant; with search it opens on "where are you playing?".

## What

Two endpoints, designed into `BRAIN_DUMP.md`'s APIs section in its notation (`METHOD /path` with
explicit `Request:` / `Response <status>:` bodies) before they are built:

- `GET /courses` — search by name. Returns summaries: `id`, `name`, and enough to disambiguate two
  courses with the same name. Paginated as an object, not a bare array, matching the choice already
  made and justified for `GET /scorecards`.
- `GET /courses/{id}` — one course with its holes (`number`, `par`, `yards`, `handicap`), so the
  client can show the card before a round starts.

Then a course search screen in `client/`, and `seed_ids.dart`'s course constant deleted. The debug
client should get a course picker too, or it stops being able to exercise the flow.

## Constraints and gotchas

- **Search needs real data to be worth anything.** One seeded course makes any search UI untestable.
  Decide where courses come from — an import from a public dataset, or an admin write path — before
  building the screen. This is the part of the item most likely to be underestimated.
- **`Course` currently has only `id` and `name`** (`BRAIN_DUMP.md:35`). Search by name alone is
  ambiguous across cities; adding location fields is a schema migration, and migrations that have
  been applied are never edited — add a new file.
- **p95 < 300ms applies here too.** Name search wants an index rather than a `LIKE '%…%'` scan;
  Postgres `pg_trgm` is the obvious fit and needs an extension in a migration.
- `debug-client/vite.config.ts` needs `/courses` added to `proxy` — it is a new top-level path, and
  the debug client calls same-origin relative paths.
- The Flutter client stays dependency-light per `CLAUDE.md`: `http` only, `setState` plus one
  `ChangeNotifier`. A search screen does not justify a routing package.
- Wire types are mirrored by hand in `internal/api`, `debug-client/src/types.ts` and
  `client/lib/models/`. Three consumers is the stated ceiling before generating from an OpenAPI spec
  — this item adds types to all three, so it is worth checking whether that ceiling has arrived.

## Done when

A user can search for a course, pick it, and start a round on it; `seed_ids.dart` no longer holds a
course id; `BRAIN_DUMP.md` documents both endpoints.

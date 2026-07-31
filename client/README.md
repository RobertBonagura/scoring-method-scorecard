# Scoring Method — Flutter client

The primary client: start a round, grade it hole by hole, publish it. The React app in
`../debug-client/` is a separate thing — a tool for poking at the API by hand.

## Run it

The API has to be up first. Running in a browser makes this app cross-origin to the API, so the
server needs the origin allowlisted; it leaves CORS off entirely otherwise.

```sh
make db-up && make migrate                                 # from the repo root
CORS_ALLOWED_ORIGINS=http://localhost:5100 make run        # in one terminal
make client-get && make client-run                         # in another
```

`make client-run` pins the web port to 5100 so that origin stays predictable. On the iOS simulator
or a real device none of the CORS setup applies — native HTTP requests carry no `Origin`.

Point the app at a different API with `API_BASE_URL=... make client-run`. An Android emulator needs
`http://10.0.2.2:8080`, since it cannot see the host's `localhost`.

```sh
make client-analyze   # static analysis
make client-test      # unit + widget tests
```

## What it covers

Only what the backend implements today:

| Screen | Calls |
| --- | --- |
| Rounds list | `GET /scorecards`, `DELETE /scorecards/{id}` |
| Start round | `POST /courses/{course_id}/start_round` |
| Hole entry | `GET /scorecards/{id}`, `PATCH /scorecards/{id}/scores/{score_id}` |
| Summary | `POST /scorecards/{id}/publish` |

There is no course picker and no sign-in, because `GET /courses` and auth do not exist yet. Until
they do, `lib/seed_ids.dart` hardcodes the seed course and user from
`db/migrations/00002_seed_course.sql`. That file is the one to delete when those land.

## Layout

```
lib/
  main.dart                 app + theme
  seed_ids.dart             the two hardcoded UUIDs, and why
  api/client.dart           HTTP, ApiResult, and the PATCH body builder
  models/scorecard.dart     wire types, mirrored by hand
  state/round_store.dart    the active round; optimistic writes
  screens/                  rounds, hole entry, summary
  widgets/                  grade selector, count stepper
```

## Things worth knowing before changing it

**Absent and null are different in a PATCH.** Omitting a field leaves the column alone; sending an
explicit `null` clears the grade back to "not recorded". `ScoreEdit` builds its body by inserting
only the keys being changed, and `Patch<T>` is what distinguishes "not mentioned" (a null `Patch`)
from "set this to null" (a `Patch` holding null). Never serialize a whole model into a PATCH — that
sends nulls for untouched fields and wipes grades. `test/score_edit_test.dart` pins this down.

**Re-tapping a selected grade clears it.** That is the only way to undo a mis-tap, and the only UI
path that exercises the explicit-null contract above.

**Writes are optimistic.** A tap updates local state and returns immediately; the PATCH follows, and
a failure rolls the change back and shows it. This is also the shape an offline queue drops into:
the local write already happens first, so queueing means not awaiting the network.

**The wire types are hand-written**, matching `internal/api` and `debug-client/src/types.ts`. Three
hand-maintained copies is deliberate — a contract change should be a decision in each consumer — but
a fourth consumer is the point to generate from an OpenAPI spec instead.

**A hole counts as recorded once it has all four grades.** `total_strokes` is not one of them. This
mirrors the server's publish rule; if they disagree, publish returns `409 incomplete_scorecard` and
the summary screen sends the player back to the holes it names.

## Not built yet

Offline play. Recording a round in a dead zone needs a local queue in this app — the API needs no
changes for it, since `PATCH` assigns fields rather than incrementing, so replaying a queued write
is idempotent, and one scorecard per device means there is nothing to merge.

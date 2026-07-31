# Plan 02 — Flutter Client Against the Existing API

## Context

The priority has shifted: the Flutter mobile app becomes the primary client, and the React app in
`client/` is demoted to a debugging tool. FR2 (the assessment engine) goes on the back burner.

This plan builds a Flutter app that exercises **the API exactly as it stands today** — no auth, no
course discovery, no bulk sync endpoint. Those were considered and deliberately deferred:

- **Auth** (JWT + Sign in with Apple/Google) is agreed as the eventual design, but nothing in the
  current API needs it to function, and adding it first would block the app on work that isn't
  visible to a user.
- **Course discovery** (`GET /courses`) doesn't exist, so the app hardcodes the seed course UUID
  exactly as `client/src/components/StartRoundForm.tsx:8` does today. This is the first thing to
  build after this plan.
- **Offline sync** needs no new endpoints. `PATCH .../scores/{score_id}` assigns fields rather than
  incrementing, so replaying a queued write is naturally idempotent; with one scorecard per device
  a client-side queue is sufficient. A bulk endpoint is a round-trip optimization for later.

Confirmed constraints driving the UI: **hole-by-hole entry** while walking (not bulk entry at the
turn), and **one scorecard per device** (no multi-device merge).

### Toolchain reality — read before starting

`flutter` and `dart` are not installed. Neither is Xcode (only Command Line Tools) nor the Android
SDK. After installing Flutter, **Chrome is the only target that will run** — `flutter run -d macos`
also requires full Xcode.

That has a backend consequence. Flutter web from Chrome makes genuine cross-origin requests to
`:8080`, and the Go server has no CORS handling at all — `CLAUDE.md` notes the Vite dev proxy is
precisely why it has never needed any. So a dev-gated CORS middleware is a required part of this
plan, not optional polish.

Installing Xcode later (~15GB) unlocks the iOS simulator, where CORS becomes irrelevant because
native HTTP has no origin. The app code is identical either way; only the base URL changes.

---

## Step 1 — Restructure the two clients

`git mv client debug-client` and scaffold Flutter into a new `client/`.

Files that reference the old path and must be updated:

- `Makefile` — rename `client-install` / `client-dev` / `client-build` to `debug-client-*` and fix
  the `cd client` paths; add the new `client-*` targets from Step 5.
- `README.md` — Quickstart, Make targets table, and Layout section.
- `CLAUDE.md` — the Commands table, the Code layout block, and the `client/` convention bullets,
  which currently describe the React app as `client/`.
- `debug-client/README.md` — its own self-references.

`debug-client/vite.config.ts` needs no content change; its proxy still points at `:8080`.
`debug-client/.gitignore` already covers `node_modules/` and `dist/`, and nothing under `dist/` is
tracked, so the move is clean.

## Step 2 — Dev-gated CORS middleware (backend)

The only backend change in this plan, and only because Flutter web needs it.

- `internal/config/config.go` — add `CORSAllowedOrigins []string` read from a comma-separated
  `CORS_ALLOWED_ORIGINS`. Empty (the default) means the middleware is not installed at all, so the
  production posture is unchanged unless explicitly opted into. Follows the existing `envOr` /
  fail-fast style.
- `internal/api/middleware.go` — add a `cors(origins []string) middleware` alongside `requestID`,
  `logging` and `recoverer`. It must echo an allowed `Origin`, allow `GET, POST, PATCH, DELETE,
  OPTIONS` and `Content-Type`, and answer preflight `OPTIONS` with `204` before routing. Preflight
  matters here: the hole-entry screen sends `PATCH` with `Content-Type: application/json`, which is
  not a CORS-simple request.
- `internal/api/router.go` — append to the existing `chain(...)` call, conditionally.
- `.env.example` — document `CORS_ALLOWED_ORIGINS`, commented out.

Test in `internal/api`: a preflight `OPTIONS` returns 204 with the right headers for an allowed
origin, and no CORS headers at all when the config is empty.

## Step 3 — Scaffold the Flutter app

```
flutter create --project-name scorecard_client --platforms=web,ios,android client
```

Generating the `ios/` and `android/` folders now costs nothing and avoids regenerating later.

Keep it dependency-light, mirroring the debug client's `http`-only posture: add `http` and nothing
else. Four screens do not justify `go_router`, and `setState` plus a single `ChangeNotifier` for the
active round is enough state management — no Riverpod/Bloc.

Base URL via `--dart-define=API_BASE_URL=...`, defaulting to `http://localhost:8080`. Android
emulators later need `http://10.0.2.2:8080`, which is why this is a define rather than a constant.

```
client/lib/
  main.dart
  api/client.dart          # mirrors debug-client/src/api.ts
  models/scorecard.dart    # mirrors debug-client/src/types.ts, hand-written
  state/round_store.dart   # ChangeNotifier holding the active round
  screens/{rounds,start_round,hole_entry,summary}.dart
  widgets/grade_selector.dart
```

## Step 4 — API client and models

Port the debug client's `ApiResult<T>` shape (`debug-client/src/api.ts:11-21`) to Dart: return a
result object carrying `ok` / `status` / `data` / `error` rather than throwing, so error envelopes
are handled as data. The `{"error":{"code","message","details"}}` envelope decodes into one
`ApiError` class, and `details` stays a raw map so `missing_holes` and `scorecard_id` are reachable.

Models are hand-written to mirror the wire contract, for the same reason `internal/api` and
`debug-client/src/types.ts` are. Note this makes **three** hand-maintained copies of the contract —
the point at which generating from an OpenAPI spec starts to pay for itself. Worth doing before a
fourth consumer exists, but not in this plan.

The one subtlety to get right: `PATCH` must distinguish an omitted field from an explicit `null`,
since that distinction is load-bearing (`CLAUDE.md`). In Dart, build the request map by inserting
keys only for fields the caller is actually changing, and insert an explicit `null` when clearing a
grade. Never serialize a whole struct with nulls for untouched fields — that would silently wipe
grades.

## Step 5 — Screens

**Rounds list** — `GET /scorecards`. In-progress cards first, tap to resume, plus a start button.

**Start round** — `POST /courses/{course_id}/start_round` with the hardcoded seed course and user
UUIDs, in one `lib/seed_ids.dart` with a comment naming `GET /courses` and auth as what replaces
each. On `409 round_in_progress`, read `details.scorecard_id` and offer to resume that card rather
than surfacing an error — the API already returns exactly what's needed for this.

**Hole entry** — the core screen, and the reason hole-by-hole matters. A `PageView` of 18 holes,
one per page, swiping between them. Each page shows hole number, par and yards, then the four
Scoring Method inputs: Enter Scoring Zone (✓/X/O), Down in 3 (✓/X), Putts ≤4ft (✓/X/+), and a
stepper for total putts, with total strokes optional.

Tapping the already-selected grade clears it back to `null`. This is worth building deliberately: it
is the only UI path that exercises the explicit-null contract, and it's what makes a mis-tapped
grade undoable.

Each change updates local state immediately and fires the `PATCH` in the background, reverting and
showing a snackbar on failure. Optimistic update is the right default for a screen used one-handed
on a golf course, and it's the shape a local-first queue slots into later.

**Summary / publish** — client-side tallies (zone entries, down-in-3, short putts made, total putts)
and a publish button. On `409 incomplete_scorecard`, read `details.missing_holes` and link back to
those specific holes.

## Step 6 — Makefile and docs

New targets: `client-get` (`flutter pub get`), `client-run` (`flutter run -d chrome` with the
`--dart-define`), `client-analyze` (`flutter analyze`), `client-test`.

Update `README.md` and `CLAUDE.md` together: the layout blocks, the commands table, and the status
section — which currently names FR2 as the next milestone (`README.md:295-300`) and needs to reflect
the reprioritization. `CLAUDE.md` also states the mobile client is out of scope for this repo, which
this plan makes false.

---

## Verification

```bash
make db-up && make migrate
CORS_ALLOWED_ORIGINS=http://localhost:PORT make run    # port that flutter run reports

make client-get
make client-run
```

End to end in the app: start a round → grade all 18 holes → confirm a second `start_round` offers to
resume rather than erroring → clear a grade by re-tapping it → publish with a hole missing and
confirm it points back at that hole → publish for real.

Then confirm the writes actually landed, rather than trusting the UI:

```bash
make db-psql
# SELECT count(*) FROM scores WHERE enter_zone_result IS NOT NULL;
# SELECT status FROM scorecards ORDER BY created_at DESC LIMIT 1;
```

Regression checks, since this plan moves and touches shared things:

```bash
make debug-client-install && make debug-client-dev   # the React client still works post-rename
go test ./... && go vet ./... && gofmt -l .          # CORS middleware and its test
cd client && flutter analyze
```

## Out of scope, in the order I'd do them next

1. `GET /courses` (search) + `GET /courses/{id}` — retires `seed_ids.dart`'s course constant and
   gives the app a real first screen.
2. Auth (JWT + Sign in with Apple/Google) — retires the user constant.
3. Local-first queue in the app, then a bulk sync endpoint if 18 round-trips prove annoying.
4. FR2 assessment engine.

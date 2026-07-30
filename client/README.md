# Debug web client

A small React + Vite app for poking at the backend by hand. It is a debugging tool, not the product
— the real client is the mobile app, which is out of scope for this repo (see `BRAIN_DUMP.md`).

## Run it

The API has to be up first:

```sh
make db-up && make migrate && make run   # from the repo root, in one terminal
make client-dev                          # in another — http://localhost:5173
```

`npm install` runs once via `make client-install` (or `cd client && npm install`).

## What it covers

Only what the backend actually implements today:

| Panel | Endpoint |
| --- | --- |
| Probes | `GET /healthz`, `GET /readyz` |
| Start a round | `POST /courses/{course_id}/start_round` |
| Scorecard | renders the 201 response (read-only — there is no `PATCH` yet) |
| Request log | every call's status, duration, `X-Request-Id`, and raw JSON both ways |

The form is prefilled with the UUIDs from `db/migrations/00002_seed_course.sql`, so it works against
a freshly migrated database with no lookups.

Starting a second round for the same user returns `409 round_in_progress` by design (the partial
unique index on `scorecards`). To get back to a clean slate:

```sh
make db-psql
DELETE FROM scorecards WHERE user_id = '22222222-2222-4222-8222-222222222222';
```

## How it talks to the API

All calls use same-origin relative paths (`/healthz`, `/courses/...`) and the Vite dev server proxies
them to `http://localhost:8080` — see `vite.config.ts`. That means the browser only ever sees one
origin, so the Go server needs no CORS handling. Point them elsewhere with
`VITE_API_TARGET=http://host:port make client-dev`.

Adding an endpoint to the proxy list is required for any new top-level API path.

## Layout

```
src/types.ts               wire types mirroring internal/api's response structs
src/api.ts                 fetch wrapper: returns non-2xx instead of throwing, logs every call
src/App.tsx                page shell, scorecard state, request log state
src/components/            one component per panel
```

`src/api.ts` deliberately never throws on an HTTP error. Surfacing the error envelope
(`{error:{code,message,details}}`) is the point of the tool, so `ApiResult` carries `ok`, `status`,
and the parsed `error` and lets each panel decide how to show it.

The scorecard from the last `start_round` is cached in `localStorage` so a page reload does not lose
it — there is no `GET /scorecards/{id}` to re-fetch it with yet. Drop that once there is.

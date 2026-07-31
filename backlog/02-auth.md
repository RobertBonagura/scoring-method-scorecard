# 02 — Auth

**Status:** not started. **Executed by:** —

## Why

`user_id` arrives in the request body of `POST /courses/{course_id}/start_round` and is filtered on
in `GET /scorecards`. Any caller can therefore start a round as anyone and read anyone's rounds.
That is fine for a seeded single-user database and not fine for anything else.

It also retires the second constant in `client/lib/seed_ids.dart`, and it is what the
one-active-round-per-user index (`BRAIN_DUMP.md:71`) actually means once there is more than one user.

## What

JWT, with Sign in with Apple and Google as the identity providers — agreed in `plans/02` as the
eventual design. The server verifies the provider token, mints its own JWT, and derives `user_id`
from the verified claim instead of the body.

- Middleware in `internal/api` that verifies the token and puts the user id in the request context.
- `start_round` stops reading `user_id` from the body; `GET /scorecards` scopes to the caller.
- A `User` row created on first sign-in, keyed to the provider subject — `BRAIN_DUMP.md:30` has
  `User` with `name` and `handicap` but no provider identity columns yet, so that is a new migration.
- Sign-in in the Flutter app, plus token storage and refresh.

## Constraints and gotchas

- **This changes the wire contract of two existing endpoints**, so it is a coordinated change across
  `internal/api`, `client/lib/models/`, and `debug-client/src/types.ts`.
- **The debug client is the awkward part.** It exists to poke the API by hand; making it do a real
  OAuth flow defeats that. Decide deliberately: a dev-only token endpoint gated on an env var (the
  same shape as the existing `CORS_ALLOWED_ORIGINS` gate, which is off unless set), or accept that
  the debug client needs a pasted token.
- **Authorization is separate from authentication and easy to forget.** `GET /scorecards/{id}`,
  `PATCH`, `publish` and `DELETE` are all addressed by id today with no ownership check. Every one of
  them needs to reject another user's card — and per the reasoning already applied to
  `score_not_found`, "not yours" and "does not exist" should return the same thing rather than
  leaking which ids exist.
- Token verification hits the provider's JWKS. Cache the keys; a network call per request is a
  direct hit to the p95 < 300ms budget, and a provider outage should not take the API down.
- Keep `/healthz` and `/readyz` unauthenticated — the probes cannot carry a token.

## Done when

No endpoint trusts a client-supplied `user_id`; a second user cannot see or edit the first user's
rounds; `seed_ids.dart` is deleted; `BRAIN_DUMP.md` documents the sign-in endpoints and the changed
request bodies.

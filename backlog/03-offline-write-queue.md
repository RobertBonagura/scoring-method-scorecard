# 03 — Local-first write queue in the Flutter app

**Status:** not started. **Executed by:** —

## Why

The app is used walking a golf course, which is exactly where signal is not a given. Today every
grade tap awaits a `PATCH`; on a dead hole the write fails, `RoundStore.applyEdit` rolls the value
back, and the player sees "Not saved" for something they did correctly. Losing four holes' grades to
a signal hole is the difference between a usable app and a notepad.

## What

Persist the round locally and treat the network as a background sync rather than the source of truth.

- A local store for the card and a queue of pending edits, surviving app restart.
- `applyEdit` stops awaiting the network: it writes locally, enqueues, and returns.
- A drainer that replays the queue when connectivity returns.
- UI for the state that now exists — pending vs synced — since "saved" no longer means "on the
  server". Publish must refuse, or warn, while the queue is non-empty.

## Constraints and gotchas

- **The API needs no changes.** `PATCH` assigns fields rather than incrementing, so replaying a
  queued write is naturally idempotent, and one scorecard per device means there is no merge to
  perform. A bulk sync endpoint is a round-trip optimization to add only if 18 individual writes
  prove to be a problem — not part of this item.
- **`RoundStore` is already shaped for this**, deliberately: the local write happens first and the
  server response only overwrites it afterwards (`client/lib/state/round_store.dart:42`). The change
  is not awaiting, plus persistence.
- **Rollback-on-failure has to be re-thought, not just removed.** Right now every failure rolls back.
  With a queue, a transport failure must *not* roll back (that is the whole point) but a 409
  `scorecard_published` or a 400 still must — those will never succeed on replay. The queue needs to
  distinguish retryable from terminal, and surface terminal ones to the player.
- **Trusting the server's echo conflicts with queueing.** `applyEdit` currently overwrites local
  state with the response. If two edits to the same hole are queued, a late response to the first
  would clobber the second. Last-write-wins per field, or drop the echo entirely.
- Dependency-light is a stated constraint (`CLAUDE.md`): `http` only, `setState` plus one
  `ChangeNotifier`. Persistence needs *something* — pick the smallest thing that works and note the
  exception deliberately rather than pulling in a state-management package alongside it.
- Interacts with [02](02-auth.md): a queued write replayed after a token expires must refresh rather
  than drop the edit.

## Done when

A round played in airplane mode is complete and correct in the app, and lands on the server intact
once signal returns.

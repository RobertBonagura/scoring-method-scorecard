# Backlog

Work that is agreed on but not started, one file per item, numbered in the order I would do them.

This is deliberately not `plans/`. A file here states **why** something is worth building, **what**
it has to do, and the constraints already known about it — enough to pick it up cold. It is not an
implementation plan. When an item gets picked up, the plan for it is written into `plans/` as the
next numbered plan, and the backlog file records which plan executed it.

`plans/` is therefore the record of work that shipped; `backlog/` is the queue in front of it.

| # | Item | Blocks |
| --- | --- | --- |
| [01](01-course-discovery.md) | Course discovery — `GET /courses`, `GET /courses/{id}` | The app having a real first screen |
| [02](02-auth.md) | Auth — JWT + Sign in with Apple/Google | Trusting `user_id`; multi-user anything |
| [03](03-offline-write-queue.md) | Local-first write queue in the Flutter app | Playing a round with no signal |
| [04](04-fr2-assessment.md) | FR2 — assessment and practice plan | Nothing; it is the second product requirement |
| [05](05-deploy-eks.md) | Dockerfile, Kubernetes manifests, EKS | Any claim about the availability NFR |
| [06](06-hole-entry-follow-ups.md) | Hole entry follow-ups | Nothing; small client polish |

Ordering rationale: 01 and 02 both retire hardcoded UUIDs (`client/lib/seed_ids.dart`,
`debug-client/src/components/StartRoundForm.tsx:8`), which is the app's biggest gap — it currently
only works against a freshly seeded database. 03 is what makes the app usable on a real course,
where signal is not a given. 04 is FR2, deliberately behind the user experience per `CLAUDE.md`. 05
is the deployment story the non-functional requirements in `BRAIN_DUMP.md` are written against.

`BRAIN_DUMP.md` stays the design source of truth. Items 01 and 02 add endpoints it does not describe
yet, so each one's design goes into its Data Schema / APIs sections — in that file's notation —
before or as it is built, not after.

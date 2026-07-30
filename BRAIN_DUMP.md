# Brain Dump
This file is used for intial brainstorming about what I want to build in this repo.

# Background
My motivation is inspired by The Scoring Method scorecard. It is a system for course management while golfing. I want to create the backend interface by which clients will interact with a virtual scorecard application. Users will select courses, and use the client application (mobile) to keep their Scoring Method score.

To understand what the Scoring Method is, see `./docs/THE_SCORING_METHOD.md`. I want the mobile application to implement this scorecard and allow the user to update it. But from a technical implementation perspective, I don't want to focus on implementing this. Instead, I'd prefer to have a very basic web app interface by which I can debug and call APIs tom the backend similar to what APIs the front-end would need to make.

# Technical Implementation
I want to treat this as a 'Systems Design Interview' problem. I am going to brainstorm how to make this project scale, and then build it! A note about some technologies, I want to think about EKS (Elastic Kubnernetes) and writing in Golang. These are skills I want to develop. I need to think about how I can design a solution where these technolgoies make sense to use. While I am making this project to develop my skills in these areas, I need the selection of these technolgies to be justified and not purely for the sake of using them.

# Functional Requirements:
1. As a User I should be able to play a round of gold and keep my score for all 18 holes based on the Scoring Method scorecard.
2. After entering my score for 18 holes, I should be given an assessment and recomended a training plan based on my scorecard.

# Non-functional Requirements:
1. Needs to maintain 99.99% Availability.
2. Need durability of data so that data is never lost.
3. Maintain p95 latency of 300ms

# High-level Architecture:
We assume client mobile application is taken care of. The backend will be a Web Server written in Go and deployed to EKS so that it can scale up and down as needed, and is available in multi-AZ. There will also be AWS Aurora PostgreSQL so that it is highly available. We can also cache players that are in active round for even faster latency.

# Data Schema

enum ZoneResult { CHECK, X, O }
enum DownInThree { CHECK, X }
enum ShortPutt { CHECK, X, PLUS }

User:
- id: UUID (PK)
- name: string
- handicap: float

Course:
- id: UUID (PK)
- name: string

Hole:
- id: UUID (PK)
- course_id: UUID (FK -> Course.id)
- number: int
- yards: int
- par: int
- handicap: int

Scorecard:
- id: UUID (PK)
- course_id: UUID (FK -> Course.id)
- user_id: UUID (FK -> User.id)
- date: date
- status: enum { IN_PROGRESS, PUBLISHED }

Score:
- id: UUID (PK)
- scorecard_id: UUID ( FK -> Scorecard.id)
- hole_id: UUID (FK -> Hole.id)
- enter_zone_result: ZoneResult?
- down_in_three_result: DownInThree?
- short_putt_result: ShortPutt?
- total_putts: int?
- total_strokes: int?

Notes on the grade fields being nullable: `start_round` pre-creates one Score row per hole so the
client has a `score_id` to PATCH against. A hole that has not been played yet therefore holds NULL,
which is a distinct state from every graded outcome — it is not the same as an X.

Constraints worth stating explicitly:
- Hole: UNIQUE (course_id, number)
- Score: UNIQUE (scorecard_id, hole_id) — one grade row per hole per card
- Scorecard: partial UNIQUE index on (user_id) WHERE status = IN_PROGRESS, so a user cannot hold two
  open rounds. This makes a duplicated or retried start_round fail loudly instead of leaving the
  client to disambiguate two active cards.

# APIs:

Every non-2xx response uses one envelope:
{ error: { code: string, message: string, details?: object } }

POST /courses/{course_id}/start_round
Request: 
{
    user_id: UUID
}
Response 201: Scorecard + its Scores
{
    id: UUID,
    course_id: UUID,
    user_id: UUID,
    date: date,
    status: IN_PROGRESS,
    scores: [
        {
            id: UUID,
            hole_id: UUID,
            hole_number: int,
            par: int,
            yards: int,
            enter_zone_result: ZoneResult?,
            down_in_three_result: DownInThree?,
            short_putt_result: ShortPutt?,
            total_putts: int?,
            total_strokes: int?
        }
    ]
}
Response 400: invalid_course_id | invalid_user_id | invalid_body
Response 404: course_not_found | user_not_found
Response 409: round_in_progress — details.scorecard_id carries the open card so the client can resume
Response 422: course_has_no_holes

The 201 embeds the scores rather than returning the bare Scorecard: the client cannot issue any
PATCH without the score_ids, so returning them here saves a mandatory follow-up round trip.

Creating the scorecard and its 18 score rows happens in one transaction. A card holding 11 of 18
rows would be a silently unfinishable round, so partial success is not an acceptable outcome.

GET /scorecards/{scorecard_id}
Response 200: Scorecard + its Scores (same body as the start_round 201)
Response 400: invalid_scorecard_id
Response 404: scorecard_not_found

The scorecard and its scores are read in one transaction, so the two cannot come from different
snapshots — a publish landing between them would otherwise return an IN_PROGRESS status next to
scores read after it was published.

GET /scorecards
Query: user_id?: UUID, status?: ScorecardStatus, limit?: int (1..200, default 50)
Response 200:
{
    scorecards: [
        {
            id: UUID,
            course_id: UUID,
            course_name: string,
            user_id: UUID,
            date: date,
            status: ScorecardStatus,
            hole_count: int,
            holes_recorded: int
        }
    ]
}
Response 400: invalid_user_id | invalid_status | invalid_limit

The list returns summaries, not full cards: 50 cards would otherwise carry 900 score rows nobody
asked for, which is the wrong default under a p95 < 300ms budget. `holes_recorded` counts the holes
with a non-null enter_zone_result, which is enough to show round progress; the caller fetches
GET /scorecards/{id} for the card itself. The response is an object rather than a bare array so
pagination fields can be added without a breaking change, and `limit` is capped so one caller cannot
ask for every round ever played.

DELETE /scorecards/{scorecard_id}
Response 204: no body
Response 400: invalid_scorecard_id
Response 404: scorecard_not_found

Hard delete; the score rows go with it via ON DELETE CASCADE. Deleting an IN_PROGRESS card is how a
user abandons a round they did not finish, and it also releases the one-active-round-per-user index.
Published cards are deletable too — deliberately, since this is the only way to remove a round —
but that is in tension with the "no data loss" NFR: if published rounds become the history that FR2
assessments are derived from, this should become a soft delete (a deleted_at column) or refuse
published cards with a 409.

PATCH /scorecards/{scorecard_id}/scores/{score_id}
Request: every field optional; at least one must be present
{
    enter_zone_result?: ZoneResult | null,
    down_in_three_result?: DownInThree | null,
    short_putt_result?: ShortPutt | null,
    total_putts?: int | null,
    total_strokes?: int | null
}
Response 200: the single updated Score
{
    id: UUID,
    hole_id: UUID,
    hole_number: int,
    par: int,
    yards: int,
    enter_zone_result: ZoneResult?,
    down_in_three_result: DownInThree?,
    short_putt_result: ShortPutt?,
    total_putts: int?,
    total_strokes: int?
}
Response 400: invalid_scorecard_id | invalid_score_id | invalid_body | empty_patch
            | invalid_enter_zone_result | invalid_down_in_three_result | invalid_short_putt_result
            | invalid_total_putts | invalid_total_strokes
Response 404: scorecard_not_found | score_not_found
Response 409: scorecard_published

An omitted field and an explicit `null` mean different things: omitted leaves the column as it is,
`null` clears the grade back to "not recorded". Collapsing the two — the usual
`COALESCE(param, column)` update — would make a mis-tapped grade impossible to undo, so the SQL
pairs each column with a `set_` flag instead.

Only the patched hole comes back, not the whole card. This endpoint fires once per hole as the
player walks the course, and re-sending 18 rows on every tap is the wrong default under a
p95 < 300ms budget.

Grade strings are validated in the HTTP layer rather than being passed through to Postgres, so an
unknown value is a 400 naming the field instead of a failed enum cast surfacing as a 500. Same for
the `total_putts >= 0` / `total_strokes > 0` bounds, which mirror the table's CHECK constraints.

The scorecard is read `FOR UPDATE` before the write. That is what rejects an edit to a published
card — once a round is closed its grades are the history FR2 assesses, not a draft — and holding the
lock across the update stops a concurrent publish from landing between the status check and the
write. The score is matched on `scorecard_id` as well as `id`, so a score belonging to another card
is not reachable through this card's URL; that case and a genuinely missing score are both
`score_not_found`, since telling them apart would leak whether an id exists elsewhere.

POST /scorecards/{scorecard_id}/publish
Response 200: Scorecard + its Scores, with status PUBLISHED
Response 400: invalid_scorecard_id
Response 404: scorecard_not_found
Response 409: already_published | incomplete_scorecard — details.missing_holes lists the hole
             numbers still unrecorded, so the client can send the player back to them

Publishing is what closes a round out, and therefore what frees the user to start the next one —
the partial unique index only permits one IN_PROGRESS card per user. The whole card comes back
rather than just the new status: this is the last call of a round, so the client wants the final
card to display.

The status is read under a row lock (SELECT ... FOR UPDATE) and written in the same transaction, so
two concurrent publishes serialise and the second gets the 409 instead of silently re-publishing.

Publish refuses a card with unrecorded holes. The FR2 assessment reads the round as a whole, so a
diagnosis drawn from 11 of 18 holes would be a wrong answer rather than a partial one. A hole counts
as recorded once it has all four grades — enter_zone_result, down_in_three_result, short_putt_result
and total_putts. `total_strokes` is deliberately not required: it is context for the player, not one
of the four things The Scoring Method grades. The completeness check runs under the same row lock as
the status flip, so a PATCH cannot un-record a hole in between.

GET /healthz
Response 200: { status: "ok" }
Liveness probe. Does not touch the database on purpose — a database blip should drain traffic via
readiness, not restart pods via liveness.

GET /readyz
Response 200: { status: "ok" }
Response 503: { error: { code: "not_ready", ... } }
Readiness probe. Pings the database, so an instance that cannot serve is pulled from the load
balancer rather than returning errors.



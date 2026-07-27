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

PATCH /scorecards/{scorecard_id}/scores/{score_id}
Request:
{
    enter_zone_result?: ZoneResult,
    down_in_three_result?: DownInThree,
    short_putt_result?: ShortPutt,
    total_putts?: int
    total_strokes?: int
}
Response 200: Score

POST /scorecards/{scorecard_id}/publish
Response 200: Scorecard {status: PUBLISHED }

GET /healthz
Response 200: { status: "ok" }
Liveness probe. Does not touch the database on purpose — a database blip should drain traffic via
readiness, not restart pods via liveness.

GET /readyz
Response 200: { status: "ok" }
Response 503: { error: { code: "not_ready", ... } }
Readiness probe. Pings the database, so an instance that cannot serve is pulled from the load
balancer rather than returning errors.



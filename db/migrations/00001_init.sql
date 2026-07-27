-- +goose Up
-- +goose StatementBegin

-- Grade enums from The Scoring Method scorecard (docs/THE_SCORING_METHOD.md §2).
-- Native Postgres enums so sqlc emits real Go constant types and invalid
-- grades are unrepresentable above the store layer.
CREATE TYPE zone_result AS ENUM ('CHECK', 'X', 'O');
CREATE TYPE down_in_three AS ENUM ('CHECK', 'X');
CREATE TYPE short_putt AS ENUM ('CHECK', 'X', 'PLUS');
CREATE TYPE scorecard_status AS ENUM ('IN_PROGRESS', 'PUBLISHED');

CREATE TABLE users (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    handicap   real,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE courses (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE holes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id  uuid NOT NULL REFERENCES courses (id) ON DELETE CASCADE,
    number     int NOT NULL CHECK (number BETWEEN 1 AND 18),
    yards      int NOT NULL CHECK (yards > 0),
    par        int NOT NULL CHECK (par BETWEEN 3 AND 5),
    handicap   int NOT NULL CHECK (handicap BETWEEN 1 AND 18),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (course_id, number)
);

CREATE TABLE scorecards (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id  uuid NOT NULL REFERENCES courses (id),
    user_id    uuid NOT NULL REFERENCES users (id),
    date       date NOT NULL DEFAULT CURRENT_DATE,
    status     scorecard_status NOT NULL DEFAULT 'IN_PROGRESS',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- A player can only be on one course at a time. Enforcing it here means a
-- retried or duplicated start_round call fails loudly instead of leaving two
-- open cards that the client has to disambiguate.
CREATE UNIQUE INDEX scorecards_one_active_per_user
    ON scorecards (user_id)
    WHERE status = 'IN_PROGRESS';

-- start_round pre-creates one blank row per hole so the client has a score_id
-- to PATCH against. Un-played holes therefore carry NULL grades: NULL means
-- "not yet recorded", which is distinct from any of the graded outcomes.
CREATE TABLE scores (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    scorecard_id         uuid NOT NULL REFERENCES scorecards (id) ON DELETE CASCADE,
    hole_id              uuid NOT NULL REFERENCES holes (id),
    enter_zone_result    zone_result,
    down_in_three_result down_in_three,
    short_putt_result    short_putt,
    total_putts          int CHECK (total_putts >= 0),
    total_strokes        int CHECK (total_strokes > 0),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (scorecard_id, hole_id)
);

-- Every read of a scorecard fetches all of its scores.
CREATE INDEX scores_scorecard_id_idx ON scores (scorecard_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE scores;
DROP INDEX IF EXISTS scorecards_one_active_per_user;
DROP TABLE scorecards;
DROP TABLE holes;
DROP TABLE courses;
DROP TABLE users;
DROP TYPE scorecard_status;
DROP TYPE short_putt;
DROP TYPE down_in_three;
DROP TYPE zone_result;
-- +goose StatementEnd

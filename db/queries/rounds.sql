-- name: GetActiveScorecardForUser :one
SELECT * FROM scorecards
WHERE user_id = $1 AND status = 'IN_PROGRESS';

-- name: CreateScorecard :one
INSERT INTO scorecards (course_id, user_id)
VALUES ($1, $2)
RETURNING *;

-- name: CreateScores :copyfrom
INSERT INTO scores (scorecard_id, hole_id)
VALUES ($1, $2);

-- name: GetScorecard :one
SELECT * FROM scorecards
WHERE id = $1;

-- GetScorecardForUpdate takes a row lock so publish can read the current status
-- and write the new one without a concurrent publish slipping between the two.
-- name: GetScorecardForUpdate :one
SELECT * FROM scorecards
WHERE id = $1
FOR UPDATE;

-- ListScorecards returns card summaries, newest first. The scores themselves are
-- deliberately left out: a list of 50 cards would otherwise carry 900 score rows
-- that the caller almost never needs. The recorded counts give enough to show
-- progress, and GET /scorecards/{id} fetches the full card.
--
-- Both filters are optional. The `narg IS NULL OR column = narg` form is how a
-- single prepared statement serves all four filter combinations; the casts are
-- required so Postgres can infer the parameter types.
-- name: ListScorecards :many
SELECT
    sc.*,
    c.name AS course_name,
    count(s.id)                                        AS hole_count,
    count(s.enter_zone_result)                         AS holes_recorded
FROM scorecards sc
JOIN courses c ON c.id = sc.course_id
LEFT JOIN scores s ON s.scorecard_id = sc.id
WHERE (sqlc.narg('user_id')::uuid IS NULL OR sc.user_id = sqlc.narg('user_id')::uuid)
  AND (sqlc.narg('status')::scorecard_status IS NULL OR sc.status = sqlc.narg('status')::scorecard_status)
GROUP BY sc.id, c.name
ORDER BY sc.date DESC, sc.created_at DESC
LIMIT sqlc.arg('row_limit');

-- name: PublishScorecard :one
UPDATE scorecards
SET status = 'PUBLISHED'
WHERE id = $1
RETURNING *;

-- DeleteScorecard reports the rows affected so the caller can tell "deleted" from
-- "never existed" without a preceding read. Score rows go with it via the
-- ON DELETE CASCADE on scores.scorecard_id.
-- name: DeleteScorecard :execrows
DELETE FROM scorecards
WHERE id = $1;

-- ListScoresByScorecard joins holes so the response can carry hole number, par
-- and yards without a second round trip. Ordered by hole number so the client
-- can render the card directly.
-- name: ListScoresByScorecard :many
SELECT
    s.*,
    h.number AS hole_number,
    h.par    AS hole_par,
    h.yards  AS hole_yards
FROM scores s
JOIN holes h ON h.id = s.hole_id
WHERE s.scorecard_id = $1
ORDER BY h.number;

-- UpdateScore applies a partial update to one hole's line on a card.
--
-- Each column is paired with a set_ flag rather than written as the usual
-- COALESCE(narg, column): PATCH has to tell an absent field (leave the column
-- alone) from an explicit null (clear the grade back to "not recorded"), and
-- COALESCE collapses both onto "leave alone" — which would make a mis-tapped
-- grade impossible to undo.
--
-- scorecard_id in the WHERE clause is a scoping check, not an optimisation: a
-- score id belonging to another card must not be reachable through this card's
-- URL. Zero rows updated is what the caller reports as a 404.
--
-- The UPDATE is wrapped in a CTE so the returned row can be joined back to holes
-- and carry the same hole context as ListScoresByScorecard.
-- name: UpdateScore :one
WITH updated AS (
    UPDATE scores
    SET enter_zone_result = CASE WHEN sqlc.arg('set_enter_zone_result')::bool
            THEN sqlc.narg('enter_zone_result')::zone_result
            ELSE enter_zone_result END,
        down_in_three_result = CASE WHEN sqlc.arg('set_down_in_three_result')::bool
            THEN sqlc.narg('down_in_three_result')::down_in_three
            ELSE down_in_three_result END,
        short_putt_result = CASE WHEN sqlc.arg('set_short_putt_result')::bool
            THEN sqlc.narg('short_putt_result')::short_putt
            ELSE short_putt_result END,
        total_putts = CASE WHEN sqlc.arg('set_total_putts')::bool
            THEN sqlc.narg('total_putts')::int
            ELSE total_putts END,
        total_strokes = CASE WHEN sqlc.arg('set_total_strokes')::bool
            THEN sqlc.narg('total_strokes')::int
            ELSE total_strokes END,
        updated_at = now()
    WHERE scores.id = sqlc.arg('id')
      AND scores.scorecard_id = sqlc.arg('scorecard_id')
    RETURNING *
)
SELECT
    u.*,
    h.number AS hole_number,
    h.par    AS hole_par,
    h.yards  AS hole_yards
FROM updated u
JOIN holes h ON h.id = u.hole_id;

-- ListUngradedHoles returns the numbers of the holes on a card that are not
-- fully recorded — what publish refuses on, since the FR2 assessment is only
-- meaningful over a whole round. total_strokes is deliberately not required: it
-- is context for the player, not one of the four Scoring Method grades.
-- name: ListUngradedHoles :many
SELECT h.number
FROM scores s
JOIN holes h ON h.id = s.hole_id
WHERE s.scorecard_id = $1
  AND (s.enter_zone_result IS NULL
    OR s.down_in_three_result IS NULL
    OR s.short_putt_result IS NULL
    OR s.total_putts IS NULL)
ORDER BY h.number;

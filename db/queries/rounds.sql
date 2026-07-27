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

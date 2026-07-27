-- name: GetCourse :one
SELECT * FROM courses
WHERE id = $1;

-- name: ListHolesByCourse :many
SELECT * FROM holes
WHERE course_id = $1
ORDER BY number;

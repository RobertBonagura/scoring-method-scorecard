/// Fixed IDs from `db/migrations/00002_seed_course.sql`.
///
/// These are a stopgap, not a pattern. The API has no `GET /courses` yet, so
/// there is nothing to populate a course picker from, and no auth, so there is
/// no token to derive a user from. Both constants disappear when those land:
/// the course one to a course search screen, the user one to a signed-in
/// identity. The debug web client hardcodes the same two values today.
library;

const seedCourseId = '11111111-1111-4111-8111-111111111111';
const seedUserId = '22222222-2222-4222-8222-222222222222';

// Package round holds the domain logic for playing a round of golf under
// The Scoring Method (see docs/THE_SCORING_METHOD.md).
package round

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/robertbonagura/scoring-method-scorecard/internal/store"
)

// Querier is the subset of the generated store this package needs. Depending on
// the interface rather than *store.Queries is what lets the service be tested
// without a database.
type Querier interface {
	GetCourse(ctx context.Context, id uuid.UUID) (store.Course, error)
	GetUser(ctx context.Context, id uuid.UUID) (store.User, error)
	ListHolesByCourse(ctx context.Context, courseID uuid.UUID) ([]store.Hole, error)
	GetActiveScorecardForUser(ctx context.Context, userID uuid.UUID) (store.Scorecard, error)
	CreateScorecard(ctx context.Context, arg store.CreateScorecardParams) (store.Scorecard, error)
	CreateScores(ctx context.Context, arg []store.CreateScoresParams) (int64, error)
	ListScoresByScorecard(ctx context.Context, scorecardID uuid.UUID) ([]store.ListScoresByScorecardRow, error)
}

// TxRunner runs fn inside a database transaction.
type TxRunner interface {
	InTx(ctx context.Context, fn func(Querier) error) error
}

var (
	ErrCourseNotFound   = errors.New("course not found")
	ErrUserNotFound     = errors.New("user not found")
	ErrCourseHasNoHoles = errors.New("course has no holes")
)

// ErrActiveRound is returned when the user already has a round in progress. It
// carries the existing scorecard ID so the client can resume rather than guess.
type ErrActiveRound struct {
	ScorecardID uuid.UUID
}

func (e ErrActiveRound) Error() string {
	return fmt.Sprintf("user already has an active round (scorecard %s)", e.ScorecardID)
}

// Round is a scorecard together with its per-hole score rows.
type Round struct {
	Scorecard store.Scorecard
	Scores    []store.ListScoresByScorecardRow
}

type Service struct {
	tx TxRunner
}

func NewService(tx TxRunner) *Service {
	return &Service{tx: tx}
}

// StartRound creates a scorecard for the user on the given course and
// pre-creates one blank score row per hole.
//
// The whole thing runs in a single transaction: a scorecard holding 11 of 18
// score rows would be a silently broken card that the client cannot finish, so
// partial success is not an acceptable outcome. Reading the course and checking
// for an existing active round inside the same transaction also closes the
// check-then-act window between validation and insert.
func (s *Service) StartRound(ctx context.Context, courseID, userID uuid.UUID) (*Round, error) {
	var result Round

	err := s.tx.InTx(ctx, func(q Querier) error {
		if _, err := q.GetCourse(ctx, courseID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrCourseNotFound
			}
			return fmt.Errorf("get course: %w", err)
		}

		if _, err := q.GetUser(ctx, userID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUserNotFound
			}
			return fmt.Errorf("get user: %w", err)
		}

		switch active, err := q.GetActiveScorecardForUser(ctx, userID); {
		case err == nil:
			return ErrActiveRound{ScorecardID: active.ID}
		case errors.Is(err, pgx.ErrNoRows):
			// No round in progress — this is the expected path.
		default:
			return fmt.Errorf("check for active round: %w", err)
		}

		holes, err := q.ListHolesByCourse(ctx, courseID)
		if err != nil {
			return fmt.Errorf("list holes: %w", err)
		}
		if len(holes) == 0 {
			return ErrCourseHasNoHoles
		}

		card, err := q.CreateScorecard(ctx, store.CreateScorecardParams{
			CourseID: courseID,
			UserID:   userID,
		})
		if err != nil {
			// The partial unique index on (user_id) WHERE status='IN_PROGRESS'
			// catches a concurrent duplicate that slipped past the read above.
			if isUniqueViolation(err) {
				return ErrActiveRound{}
			}
			return fmt.Errorf("create scorecard: %w", err)
		}

		params := make([]store.CreateScoresParams, 0, len(holes))
		for _, h := range holes {
			params = append(params, store.CreateScoresParams{
				ScorecardID: card.ID,
				HoleID:      h.ID,
			})
		}
		inserted, err := q.CreateScores(ctx, params)
		if err != nil {
			return fmt.Errorf("create scores: %w", err)
		}
		if int(inserted) != len(holes) {
			return fmt.Errorf("created %d score rows for %d holes", inserted, len(holes))
		}

		scores, err := q.ListScoresByScorecard(ctx, card.ID)
		if err != nil {
			return fmt.Errorf("list scores: %w", err)
		}

		result = Round{Scorecard: card, Scores: scores}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

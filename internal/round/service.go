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
	GetScorecard(ctx context.Context, id uuid.UUID) (store.Scorecard, error)
	GetScorecardForUpdate(ctx context.Context, id uuid.UUID) (store.Scorecard, error)
	ListScorecards(ctx context.Context, arg store.ListScorecardsParams) ([]store.ListScorecardsRow, error)
	UpdateScore(ctx context.Context, arg store.UpdateScoreParams) (store.UpdateScoreRow, error)
	ListUngradedHoles(ctx context.Context, scorecardID uuid.UUID) ([]int32, error)
	PublishScorecard(ctx context.Context, id uuid.UUID) (store.Scorecard, error)
	DeleteScorecard(ctx context.Context, id uuid.UUID) (int64, error)
}

// TxRunner runs fn inside a database transaction.
type TxRunner interface {
	InTx(ctx context.Context, fn func(Querier) error) error
}

var (
	ErrCourseNotFound    = errors.New("course not found")
	ErrUserNotFound      = errors.New("user not found")
	ErrCourseHasNoHoles  = errors.New("course has no holes")
	ErrScorecardNotFound = errors.New("scorecard not found")
	ErrScoreNotFound     = errors.New("score not found on this scorecard")
	ErrAlreadyPublished  = errors.New("scorecard is already published")
	ErrScorecardClosed   = errors.New("scorecard is published and no longer editable")
	ErrEmptyPatch        = errors.New("patch changes nothing")
)

// ErrActiveRound is returned when the user already has a round in progress. It
// carries the existing scorecard ID so the client can resume rather than guess.
type ErrActiveRound struct {
	ScorecardID uuid.UUID
}

func (e ErrActiveRound) Error() string {
	return fmt.Sprintf("user already has an active round (scorecard %s)", e.ScorecardID)
}

// ErrIncompleteScorecard is returned when publish is asked to close a card that
// still has unrecorded holes. It carries the hole numbers so the client can send
// the player straight back to the ones they missed.
type ErrIncompleteScorecard struct {
	MissingHoles []int32
}

func (e ErrIncompleteScorecard) Error() string {
	return fmt.Sprintf("scorecard has %d unrecorded hole(s): %v", len(e.MissingHoles), e.MissingHoles)
}

// Score is one hole's line on a scorecard: the hole's own details alongside the
// four Scoring Method grades, each nil until the player records that hole.
//
// It exists rather than reusing a generated store type because two different
// queries — the card read and the single-score update — return exactly this
// information under two different generated structs. Normalising here means the
// HTTP layer has one shape to render instead of two identical ones.
type Score struct {
	ID                uuid.UUID
	HoleID            uuid.UUID
	HoleNumber        int32
	Par               int32
	Yards             int32
	EnterZoneResult   *store.ZoneResult
	DownInThreeResult *store.DownInThree
	ShortPuttResult   *store.ShortPutt
	TotalPutts        *int32
	TotalStrokes      *int32
}

// Round is a scorecard together with its per-hole score rows.
type Round struct {
	Scorecard store.Scorecard
	Scores    []Score
}

// Optional is a tri-state field for a partial update. Set reports whether the
// caller mentioned the field at all; Value is nil when they mentioned it as
// null. Keeping the two apart is what lets a caller clear one mis-tapped grade
// back to "not recorded" without every field they left out being cleared too.
type Optional[T any] struct {
	Set   bool
	Value *T
}

// ScorePatch is a partial update to one hole's line. Every field defaults to the
// zero Optional, which means "not mentioned, leave the column alone".
type ScorePatch struct {
	EnterZoneResult   Optional[store.ZoneResult]
	DownInThreeResult Optional[store.DownInThree]
	ShortPuttResult   Optional[store.ShortPutt]
	TotalPutts        Optional[int32]
	TotalStrokes      Optional[int32]
}

// IsEmpty reports whether the patch would change nothing at all.
func (p ScorePatch) IsEmpty() bool {
	return !p.EnterZoneResult.Set &&
		!p.DownInThreeResult.Set &&
		!p.ShortPuttResult.Set &&
		!p.TotalPutts.Set &&
		!p.TotalStrokes.Set
}

func scoresFromRows(rows []store.ListScoresByScorecardRow) []Score {
	scores := make([]Score, 0, len(rows))
	for _, r := range rows {
		scores = append(scores, Score{
			ID:                r.ID,
			HoleID:            r.HoleID,
			HoleNumber:        r.HoleNumber,
			Par:               r.HolePar,
			Yards:             r.HoleYards,
			EnterZoneResult:   r.EnterZoneResult,
			DownInThreeResult: r.DownInThreeResult,
			ShortPuttResult:   r.ShortPuttResult,
			TotalPutts:        r.TotalPutts,
			TotalStrokes:      r.TotalStrokes,
		})
	}
	return scores
}

func scoreFromUpdate(r store.UpdateScoreRow) Score {
	return Score{
		ID:                r.ID,
		HoleID:            r.HoleID,
		HoleNumber:        r.HoleNumber,
		Par:               r.HolePar,
		Yards:             r.HoleYards,
		EnterZoneResult:   r.EnterZoneResult,
		DownInThreeResult: r.DownInThreeResult,
		ShortPuttResult:   r.ShortPuttResult,
		TotalPutts:        r.TotalPutts,
		TotalStrokes:      r.TotalStrokes,
	}
}

// ListFilter narrows a ListRounds query. A nil UserID or Status means "any";
// Limit is expected to already be clamped by the caller.
type ListFilter struct {
	UserID *uuid.UUID
	Status *store.ScorecardStatus
	Limit  int32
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

		result = Round{Scorecard: card, Scores: scoresFromRows(scores)}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// GetRound loads a scorecard and its score rows.
//
// The two reads run in one transaction so the card and its scores come from the
// same snapshot. Without that, a publish landing between them could return a
// card still marked IN_PROGRESS alongside scores read after it was published.
func (s *Service) GetRound(ctx context.Context, scorecardID uuid.UUID) (*Round, error) {
	var result Round

	err := s.tx.InTx(ctx, func(q Querier) error {
		card, err := q.GetScorecard(ctx, scorecardID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrScorecardNotFound
			}
			return fmt.Errorf("get scorecard: %w", err)
		}

		scores, err := q.ListScoresByScorecard(ctx, card.ID)
		if err != nil {
			return fmt.Errorf("list scores: %w", err)
		}

		result = Round{Scorecard: card, Scores: scoresFromRows(scores)}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// ListRounds returns scorecard summaries matching the filter, newest first.
// Summaries carry counts rather than the score rows themselves — see the query
// comment in db/queries/rounds.sql.
func (s *Service) ListRounds(ctx context.Context, filter ListFilter) ([]store.ListScorecardsRow, error) {
	var rows []store.ListScorecardsRow

	err := s.tx.InTx(ctx, func(q Querier) error {
		var err error
		rows, err = q.ListScorecards(ctx, store.ListScorecardsParams{
			UserID:   filter.UserID,
			Status:   filter.Status,
			RowLimit: filter.Limit,
		})
		if err != nil {
			return fmt.Errorf("list scorecards: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// PublishRound closes out a round, flipping it from IN_PROGRESS to PUBLISHED.
// Publishing is what frees the user to start their next round, since the partial
// unique index only permits one IN_PROGRESS card per user.
//
// The read takes a row lock, so two concurrent publishes serialise and the
// second one sees PUBLISHED and is rejected rather than silently re-publishing.
//
// Publish also refuses a card with unrecorded holes: the FR2 assessment reads
// the round as a whole, and a diagnosis drawn from 11 of 18 holes would be a
// wrong answer rather than a partial one. The completeness check runs under the
// same lock as the status flip, so a PATCH cannot un-record a hole in between.
func (s *Service) PublishRound(ctx context.Context, scorecardID uuid.UUID) (*Round, error) {
	var result Round

	err := s.tx.InTx(ctx, func(q Querier) error {
		card, err := q.GetScorecardForUpdate(ctx, scorecardID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrScorecardNotFound
			}
			return fmt.Errorf("get scorecard: %w", err)
		}
		if card.Status == store.ScorecardStatusPUBLISHED {
			return ErrAlreadyPublished
		}

		ungraded, err := q.ListUngradedHoles(ctx, card.ID)
		if err != nil {
			return fmt.Errorf("list ungraded holes: %w", err)
		}
		if len(ungraded) > 0 {
			return ErrIncompleteScorecard{MissingHoles: ungraded}
		}

		published, err := q.PublishScorecard(ctx, card.ID)
		if err != nil {
			return fmt.Errorf("publish scorecard: %w", err)
		}

		scores, err := q.ListScoresByScorecard(ctx, published.ID)
		if err != nil {
			return fmt.Errorf("list scores: %w", err)
		}

		result = Round{Scorecard: published, Scores: scoresFromRows(scores)}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// PatchScore records or corrects the grades for one hole and returns that hole's
// updated line.
//
// Only the fields the caller mentioned are written — see the UpdateScore query
// for how absent and explicitly-null are kept apart at the SQL level.
//
// The scorecard is read FOR UPDATE first, for two reasons. It is what rejects an
// edit to a published card: a round's grades are what FR2 assesses, so once the
// card is closed they are history, not a draft. And holding the lock across the
// update means a publish cannot land between the status check and the write,
// which would otherwise let a grade change slip into an already-closed round.
func (s *Service) PatchScore(ctx context.Context, scorecardID, scoreID uuid.UUID, patch ScorePatch) (*Score, error) {
	if patch.IsEmpty() {
		return nil, ErrEmptyPatch
	}

	var result Score

	err := s.tx.InTx(ctx, func(q Querier) error {
		card, err := q.GetScorecardForUpdate(ctx, scorecardID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrScorecardNotFound
			}
			return fmt.Errorf("get scorecard: %w", err)
		}
		if card.Status == store.ScorecardStatusPUBLISHED {
			return ErrScorecardClosed
		}

		row, err := q.UpdateScore(ctx, store.UpdateScoreParams{
			ID:          scoreID,
			ScorecardID: card.ID,

			SetEnterZoneResult:   patch.EnterZoneResult.Set,
			EnterZoneResult:      patch.EnterZoneResult.Value,
			SetDownInThreeResult: patch.DownInThreeResult.Set,
			DownInThreeResult:    patch.DownInThreeResult.Value,
			SetShortPuttResult:   patch.ShortPuttResult.Set,
			ShortPuttResult:      patch.ShortPuttResult.Value,
			SetTotalPutts:        patch.TotalPutts.Set,
			TotalPutts:           patch.TotalPutts.Value,
			SetTotalStrokes:      patch.TotalStrokes.Set,
			TotalStrokes:         patch.TotalStrokes.Value,
		})
		if err != nil {
			// The query matches on scorecard_id as well as id, so no rows means
			// either the score does not exist or it belongs to another card.
			// Both are "not on this scorecard" as far as the caller is concerned.
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrScoreNotFound
			}
			return fmt.Errorf("update score: %w", err)
		}

		result = scoreFromUpdate(row)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// DeleteRound removes a scorecard and, by cascade, its score rows. Deleting an
// IN_PROGRESS card is how a user abandons a round they did not finish.
func (s *Service) DeleteRound(ctx context.Context, scorecardID uuid.UUID) error {
	return s.tx.InTx(ctx, func(q Querier) error {
		affected, err := q.DeleteScorecard(ctx, scorecardID)
		if err != nil {
			return fmt.Errorf("delete scorecard: %w", err)
		}
		// Reporting 404 rather than a silent 204 keeps DELETE honest about
		// whether it actually removed anything.
		if affected == 0 {
			return ErrScorecardNotFound
		}
		return nil
	})
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

package round

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/robertbonagura/scoring-method-scorecard/internal/store"
)

// fakeQuerier is an in-memory stand-in for the generated store. It records what
// the service asked for so the tests can assert on the writes.
type fakeQuerier struct {
	course       *store.Course
	user         *store.User
	holes        []store.Hole
	activeCard   *store.Scorecard
	createErr    error
	createdCard  *store.Scorecard
	createdScore []store.CreateScoresParams
}

func (f *fakeQuerier) GetCourse(_ context.Context, id uuid.UUID) (store.Course, error) {
	if f.course == nil {
		return store.Course{}, pgx.ErrNoRows
	}
	return *f.course, nil
}

func (f *fakeQuerier) GetUser(_ context.Context, id uuid.UUID) (store.User, error) {
	if f.user == nil {
		return store.User{}, pgx.ErrNoRows
	}
	return *f.user, nil
}

func (f *fakeQuerier) ListHolesByCourse(_ context.Context, _ uuid.UUID) ([]store.Hole, error) {
	return f.holes, nil
}

func (f *fakeQuerier) GetActiveScorecardForUser(_ context.Context, _ uuid.UUID) (store.Scorecard, error) {
	if f.activeCard == nil {
		return store.Scorecard{}, pgx.ErrNoRows
	}
	return *f.activeCard, nil
}

func (f *fakeQuerier) CreateScorecard(_ context.Context, arg store.CreateScorecardParams) (store.Scorecard, error) {
	if f.createErr != nil {
		return store.Scorecard{}, f.createErr
	}
	card := store.Scorecard{
		ID:       uuid.New(),
		CourseID: arg.CourseID,
		UserID:   arg.UserID,
		Status:   store.ScorecardStatusINPROGRESS,
	}
	f.createdCard = &card
	return card, nil
}

func (f *fakeQuerier) CreateScores(_ context.Context, arg []store.CreateScoresParams) (int64, error) {
	f.createdScore = append(f.createdScore, arg...)
	return int64(len(arg)), nil
}

func (f *fakeQuerier) ListScoresByScorecard(_ context.Context, cardID uuid.UUID) ([]store.ListScoresByScorecardRow, error) {
	rows := make([]store.ListScoresByScorecardRow, 0, len(f.createdScore))
	for i, p := range f.createdScore {
		rows = append(rows, store.ListScoresByScorecardRow{
			ID:          uuid.New(),
			ScorecardID: cardID,
			HoleID:      p.HoleID,
			HoleNumber:  int32(i + 1),
			HolePar:     f.holes[i].Par,
			HoleYards:   f.holes[i].Yards,
		})
	}
	return rows, nil
}

// fakeTx runs fn directly, and reports whether the transaction was committed
// (fn returned nil) so tests can assert nothing was written on the error paths.
type fakeTx struct {
	q         *fakeQuerier
	committed bool
}

func (f *fakeTx) InTx(ctx context.Context, fn func(Querier) error) error {
	if err := fn(f.q); err != nil {
		return err
	}
	f.committed = true
	return nil
}

func eighteenHoles() []store.Hole {
	holes := make([]store.Hole, 0, 18)
	for i := 1; i <= 18; i++ {
		holes = append(holes, store.Hole{
			ID:     uuid.New(),
			Number: int32(i),
			Par:    4,
			Yards:  400,
		})
	}
	return holes
}

func newFixture() *fakeQuerier {
	course := store.Course{ID: uuid.New(), Name: "Test Course"}
	user := store.User{ID: uuid.New(), Name: "Test Player"}
	return &fakeQuerier{course: &course, user: &user, holes: eighteenHoles()}
}

func TestStartRoundCreatesOneScorePerHole(t *testing.T) {
	q := newFixture()
	tx := &fakeTx{q: q}

	rd, err := NewService(tx).StartRound(context.Background(), q.course.ID, q.user.ID)
	if err != nil {
		t.Fatalf("StartRound returned error: %v", err)
	}

	if !tx.committed {
		t.Error("expected the transaction to commit")
	}
	if got := len(q.createdScore); got != 18 {
		t.Errorf("inserted %d score rows, want 18", got)
	}
	if got := len(rd.Scores); got != 18 {
		t.Errorf("response carries %d scores, want 18", got)
	}
	if rd.Scorecard.Status != store.ScorecardStatusINPROGRESS {
		t.Errorf("status = %q, want IN_PROGRESS", rd.Scorecard.Status)
	}

	// Every score row must point at a distinct hole of the course.
	seen := make(map[uuid.UUID]bool, 18)
	for _, s := range q.createdScore {
		if s.ScorecardID != q.createdCard.ID {
			t.Errorf("score row attached to scorecard %s, want %s", s.ScorecardID, q.createdCard.ID)
		}
		if seen[s.HoleID] {
			t.Errorf("hole %s got more than one score row", s.HoleID)
		}
		seen[s.HoleID] = true
	}
	if len(seen) != 18 {
		t.Errorf("covered %d distinct holes, want 18", len(seen))
	}
}

func TestStartRoundRejectsSecondActiveRound(t *testing.T) {
	q := newFixture()
	existing := store.Scorecard{ID: uuid.New(), Status: store.ScorecardStatusINPROGRESS}
	q.activeCard = &existing
	tx := &fakeTx{q: q}

	_, err := NewService(tx).StartRound(context.Background(), q.course.ID, q.user.ID)

	var active ErrActiveRound
	if !errors.As(err, &active) {
		t.Fatalf("error = %v, want ErrActiveRound", err)
	}
	if active.ScorecardID != existing.ID {
		t.Errorf("ErrActiveRound.ScorecardID = %s, want %s", active.ScorecardID, existing.ID)
	}
	if tx.committed {
		t.Error("transaction committed despite an active round")
	}
	if len(q.createdScore) != 0 {
		t.Errorf("wrote %d score rows on the rejected path, want 0", len(q.createdScore))
	}
}

func TestStartRoundUnknownCourseAndUser(t *testing.T) {
	t.Run("unknown course", func(t *testing.T) {
		q := newFixture()
		q.course = nil
		tx := &fakeTx{q: q}

		_, err := NewService(tx).StartRound(context.Background(), uuid.New(), q.user.ID)
		if !errors.Is(err, ErrCourseNotFound) {
			t.Fatalf("error = %v, want ErrCourseNotFound", err)
		}
		if tx.committed {
			t.Error("transaction committed for an unknown course")
		}
	})

	t.Run("unknown user", func(t *testing.T) {
		q := newFixture()
		q.user = nil
		tx := &fakeTx{q: q}

		_, err := NewService(tx).StartRound(context.Background(), q.course.ID, uuid.New())
		if !errors.Is(err, ErrUserNotFound) {
			t.Fatalf("error = %v, want ErrUserNotFound", err)
		}
		if tx.committed {
			t.Error("transaction committed for an unknown user")
		}
	})
}

func TestStartRoundCourseWithNoHoles(t *testing.T) {
	q := newFixture()
	q.holes = nil
	tx := &fakeTx{q: q}

	_, err := NewService(tx).StartRound(context.Background(), q.course.ID, q.user.ID)
	if !errors.Is(err, ErrCourseHasNoHoles) {
		t.Fatalf("error = %v, want ErrCourseHasNoHoles", err)
	}
	if q.createdCard != nil {
		t.Error("created a scorecard for a course with no holes")
	}
}

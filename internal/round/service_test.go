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

	// cards is the stored scorecard table, keyed by id, backing the read,
	// publish and delete paths. scoresByCard is the scores table, holding the
	// grades so the patch path has something real to update. lockedForUpdate
	// records the ids read with FOR UPDATE, so tests can assert on the row lock.
	cards           map[uuid.UUID]store.Scorecard
	scoresByCard    map[uuid.UUID][]store.ListScoresByScorecardRow
	lockedForUpdate []uuid.UUID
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
	f.putCard(card)
	return card, nil
}

func (f *fakeQuerier) putCard(card store.Scorecard) {
	if f.cards == nil {
		f.cards = make(map[uuid.UUID]store.Scorecard)
	}
	f.cards[card.ID] = card
}

func (f *fakeQuerier) GetScorecard(_ context.Context, id uuid.UUID) (store.Scorecard, error) {
	card, ok := f.cards[id]
	if !ok {
		return store.Scorecard{}, pgx.ErrNoRows
	}
	return card, nil
}

func (f *fakeQuerier) GetScorecardForUpdate(ctx context.Context, id uuid.UUID) (store.Scorecard, error) {
	f.lockedForUpdate = append(f.lockedForUpdate, id)
	return f.GetScorecard(ctx, id)
}

func (f *fakeQuerier) PublishScorecard(_ context.Context, id uuid.UUID) (store.Scorecard, error) {
	card, ok := f.cards[id]
	if !ok {
		return store.Scorecard{}, pgx.ErrNoRows
	}
	card.Status = store.ScorecardStatusPUBLISHED
	f.putCard(card)
	return card, nil
}

func (f *fakeQuerier) DeleteScorecard(_ context.Context, id uuid.UUID) (int64, error) {
	if _, ok := f.cards[id]; !ok {
		return 0, nil
	}
	delete(f.cards, id)
	return 1, nil
}

func (f *fakeQuerier) ListScorecards(_ context.Context, arg store.ListScorecardsParams) ([]store.ListScorecardsRow, error) {
	rows := []store.ListScorecardsRow{}
	for _, card := range f.cards {
		if arg.UserID != nil && card.UserID != *arg.UserID {
			continue
		}
		if arg.Status != nil && card.Status != *arg.Status {
			continue
		}
		if int32(len(rows)) >= arg.RowLimit {
			break
		}
		rows = append(rows, store.ListScorecardsRow{
			ID:            card.ID,
			CourseID:      card.CourseID,
			UserID:        card.UserID,
			Status:        card.Status,
			HoleCount:     int64(len(f.holes)),
			HolesRecorded: 0,
		})
	}
	return rows, nil
}

// CreateScores stores a blank row per hole, filling in the hole context from the
// hole the row points at. Keying on the card matters once a test starts more
// than one round against the same fake.
func (f *fakeQuerier) CreateScores(_ context.Context, arg []store.CreateScoresParams) (int64, error) {
	f.createdScore = append(f.createdScore, arg...)
	if f.scoresByCard == nil {
		f.scoresByCard = make(map[uuid.UUID][]store.ListScoresByScorecardRow)
	}
	for _, p := range arg {
		row := store.ListScoresByScorecardRow{
			ID:          uuid.New(),
			ScorecardID: p.ScorecardID,
			HoleID:      p.HoleID,
		}
		for _, h := range f.holes {
			if h.ID == p.HoleID {
				row.HoleNumber, row.HolePar, row.HoleYards = h.Number, h.Par, h.Yards
				break
			}
		}
		f.scoresByCard[p.ScorecardID] = append(f.scoresByCard[p.ScorecardID], row)
	}
	return int64(len(arg)), nil
}

func (f *fakeQuerier) ListScoresByScorecard(_ context.Context, cardID uuid.UUID) ([]store.ListScoresByScorecardRow, error) {
	return f.scoresByCard[cardID], nil
}

// UpdateScore mirrors the CASE-per-column SQL: a set flag writes the value
// through (including a nil, which clears the column), an unset one leaves the
// column as it was. Matching on both ids reproduces the query's scoping check.
func (f *fakeQuerier) UpdateScore(_ context.Context, arg store.UpdateScoreParams) (store.UpdateScoreRow, error) {
	rows := f.scoresByCard[arg.ScorecardID]
	for i, row := range rows {
		if row.ID != arg.ID {
			continue
		}
		if arg.SetEnterZoneResult {
			row.EnterZoneResult = arg.EnterZoneResult
		}
		if arg.SetDownInThreeResult {
			row.DownInThreeResult = arg.DownInThreeResult
		}
		if arg.SetShortPuttResult {
			row.ShortPuttResult = arg.ShortPuttResult
		}
		if arg.SetTotalPutts {
			row.TotalPutts = arg.TotalPutts
		}
		if arg.SetTotalStrokes {
			row.TotalStrokes = arg.TotalStrokes
		}
		rows[i] = row

		return store.UpdateScoreRow{
			ID:                row.ID,
			ScorecardID:       row.ScorecardID,
			HoleID:            row.HoleID,
			EnterZoneResult:   row.EnterZoneResult,
			DownInThreeResult: row.DownInThreeResult,
			ShortPuttResult:   row.ShortPuttResult,
			TotalPutts:        row.TotalPutts,
			TotalStrokes:      row.TotalStrokes,
			HoleNumber:        row.HoleNumber,
			HolePar:           row.HolePar,
			HoleYards:         row.HoleYards,
		}, nil
	}
	return store.UpdateScoreRow{}, pgx.ErrNoRows
}

func (f *fakeQuerier) ListUngradedHoles(_ context.Context, cardID uuid.UUID) ([]int32, error) {
	numbers := []int32{}
	for _, row := range f.scoresByCard[cardID] {
		if row.EnterZoneResult == nil || row.DownInThreeResult == nil ||
			row.ShortPuttResult == nil || row.TotalPutts == nil {
			numbers = append(numbers, row.HoleNumber)
		}
	}
	return numbers, nil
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

// startFixture starts a round and returns the fake plus the created card, so the
// read/publish/delete tests operate on a card that actually exists.
func startFixture(t *testing.T) (*fakeQuerier, store.Scorecard) {
	t.Helper()
	q := newFixture()
	rd, err := NewService(&fakeTx{q: q}).StartRound(context.Background(), q.course.ID, q.user.ID)
	if err != nil {
		t.Fatalf("StartRound returned error: %v", err)
	}
	return q, rd.Scorecard
}

// gradeAllHoles fills in the four required grades on every hole, so a card
// reaches the state publish now insists on.
func gradeAllHoles(t *testing.T, q *fakeQuerier, cardID uuid.UUID) {
	t.Helper()
	svc := NewService(&fakeTx{q: q})
	for _, row := range q.scoresByCard[cardID] {
		if _, err := svc.PatchScore(context.Background(), cardID, row.ID, fullPatch()); err != nil {
			t.Fatalf("grading hole %d: %v", row.HoleNumber, err)
		}
	}
	// Setting up the card is not what the lock assertions are about.
	q.lockedForUpdate = nil
}

// fullPatch records a clean hole: reached the zone, got down in three, made the
// short putt, two putts total.
func fullPatch() ScorePatch {
	zone := store.ZoneResultCHECK
	down := store.DownInThreeCHECK
	putt := store.ShortPuttCHECK
	putts := int32(2)

	return ScorePatch{
		EnterZoneResult:   Optional[store.ZoneResult]{Set: true, Value: &zone},
		DownInThreeResult: Optional[store.DownInThree]{Set: true, Value: &down},
		ShortPuttResult:   Optional[store.ShortPutt]{Set: true, Value: &putt},
		TotalPutts:        Optional[int32]{Set: true, Value: &putts},
	}
}

func TestGetRound(t *testing.T) {
	t.Run("returns the card and its scores", func(t *testing.T) {
		q, card := startFixture(t)

		rd, err := NewService(&fakeTx{q: q}).GetRound(context.Background(), card.ID)
		if err != nil {
			t.Fatalf("GetRound returned error: %v", err)
		}
		if rd.Scorecard.ID != card.ID {
			t.Errorf("scorecard id = %s, want %s", rd.Scorecard.ID, card.ID)
		}
		if got := len(rd.Scores); got != 18 {
			t.Errorf("got %d scores, want 18", got)
		}
	})

	t.Run("unknown card", func(t *testing.T) {
		q, _ := startFixture(t)

		_, err := NewService(&fakeTx{q: q}).GetRound(context.Background(), uuid.New())
		if !errors.Is(err, ErrScorecardNotFound) {
			t.Fatalf("error = %v, want ErrScorecardNotFound", err)
		}
	})
}

func TestListRoundsAppliesFilters(t *testing.T) {
	q, card := startFixture(t)

	inProgress := store.ScorecardStatusINPROGRESS
	published := store.ScorecardStatusPUBLISHED
	otherUser := uuid.New()

	tests := []struct {
		name   string
		filter ListFilter
		want   int
	}{
		{"no filter", ListFilter{Limit: 50}, 1},
		{"matching user", ListFilter{UserID: &card.UserID, Limit: 50}, 1},
		{"other user", ListFilter{UserID: &otherUser, Limit: 50}, 0},
		{"matching status", ListFilter{Status: &inProgress, Limit: 50}, 1},
		{"other status", ListFilter{Status: &published, Limit: 50}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := NewService(&fakeTx{q: q}).ListRounds(context.Background(), tt.filter)
			if err != nil {
				t.Fatalf("ListRounds returned error: %v", err)
			}
			if len(rows) != tt.want {
				t.Errorf("got %d rows, want %d", len(rows), tt.want)
			}
		})
	}
}

func TestPublishRound(t *testing.T) {
	t.Run("flips status and returns the full card", func(t *testing.T) {
		q, card := startFixture(t)
		gradeAllHoles(t, q, card.ID)
		tx := &fakeTx{q: q}

		rd, err := NewService(tx).PublishRound(context.Background(), card.ID)
		if err != nil {
			t.Fatalf("PublishRound returned error: %v", err)
		}
		if rd.Scorecard.Status != store.ScorecardStatusPUBLISHED {
			t.Errorf("status = %q, want PUBLISHED", rd.Scorecard.Status)
		}
		if got := len(rd.Scores); got != 18 {
			t.Errorf("got %d scores, want 18", got)
		}
		if !tx.committed {
			t.Error("expected the transaction to commit")
		}
		// The status change must be read back under a row lock, so a concurrent
		// publish cannot slip between the read and the write.
		if len(q.lockedForUpdate) != 1 || q.lockedForUpdate[0] != card.ID {
			t.Errorf("locked = %v, want a single FOR UPDATE read of %s", q.lockedForUpdate, card.ID)
		}
	})

	// The FR2 assessment reads the round as a whole, so a card with holes still
	// blank must not be closeable — and the client needs to be told which ones.
	t.Run("rejects an incomplete card", func(t *testing.T) {
		q, card := startFixture(t)
		gradeAllHoles(t, q, card.ID)

		// Un-record hole 7 by clearing one of its four required grades.
		var seventh uuid.UUID
		for _, row := range q.scoresByCard[card.ID] {
			if row.HoleNumber == 7 {
				seventh = row.ID
			}
		}
		clear := ScorePatch{ShortPuttResult: Optional[store.ShortPutt]{Set: true}}
		if _, err := NewService(&fakeTx{q: q}).PatchScore(context.Background(), card.ID, seventh, clear); err != nil {
			t.Fatalf("clearing hole 7: %v", err)
		}

		tx := &fakeTx{q: q}
		_, err := NewService(tx).PublishRound(context.Background(), card.ID)

		var incomplete ErrIncompleteScorecard
		if !errors.As(err, &incomplete) {
			t.Fatalf("error = %v, want ErrIncompleteScorecard", err)
		}
		if len(incomplete.MissingHoles) != 1 || incomplete.MissingHoles[0] != 7 {
			t.Errorf("MissingHoles = %v, want [7]", incomplete.MissingHoles)
		}
		if tx.committed {
			t.Error("transaction committed for an incomplete card")
		}
		if q.cards[card.ID].Status != store.ScorecardStatusINPROGRESS {
			t.Error("card was published despite the missing hole")
		}
	})

	t.Run("rejects a second publish", func(t *testing.T) {
		q, card := startFixture(t)
		gradeAllHoles(t, q, card.ID)
		if _, err := NewService(&fakeTx{q: q}).PublishRound(context.Background(), card.ID); err != nil {
			t.Fatalf("first publish failed: %v", err)
		}

		tx := &fakeTx{q: q}
		_, err := NewService(tx).PublishRound(context.Background(), card.ID)
		if !errors.Is(err, ErrAlreadyPublished) {
			t.Fatalf("error = %v, want ErrAlreadyPublished", err)
		}
		if tx.committed {
			t.Error("transaction committed on a re-publish")
		}
	})

	t.Run("unknown card", func(t *testing.T) {
		q, _ := startFixture(t)

		_, err := NewService(&fakeTx{q: q}).PublishRound(context.Background(), uuid.New())
		if !errors.Is(err, ErrScorecardNotFound) {
			t.Fatalf("error = %v, want ErrScorecardNotFound", err)
		}
	})
}

// Publishing is what releases the one-active-round-per-user constraint, so the
// user must be able to start a new round straight afterwards.
func TestPublishFreesTheUserToStartAnotherRound(t *testing.T) {
	q, card := startFixture(t)
	gradeAllHoles(t, q, card.ID)
	svc := NewService(&fakeTx{q: q})

	// Mirror the partial unique index: the fake reports an active card until the
	// current one is published.
	q.activeCard = &card
	if _, err := svc.StartRound(context.Background(), q.course.ID, q.user.ID); err == nil {
		t.Fatal("expected the second start to be rejected while a card is open")
	}

	if _, err := svc.PublishRound(context.Background(), card.ID); err != nil {
		t.Fatalf("PublishRound returned error: %v", err)
	}
	q.activeCard = nil

	if _, err := svc.StartRound(context.Background(), q.course.ID, q.user.ID); err != nil {
		t.Fatalf("StartRound after publish returned error: %v", err)
	}
}

func TestDeleteRound(t *testing.T) {
	t.Run("removes the card", func(t *testing.T) {
		q, card := startFixture(t)
		tx := &fakeTx{q: q}

		if err := NewService(tx).DeleteRound(context.Background(), card.ID); err != nil {
			t.Fatalf("DeleteRound returned error: %v", err)
		}
		if !tx.committed {
			t.Error("expected the transaction to commit")
		}
		if _, ok := q.cards[card.ID]; ok {
			t.Error("scorecard still present after delete")
		}
	})

	t.Run("unknown card reports not found", func(t *testing.T) {
		q, _ := startFixture(t)
		tx := &fakeTx{q: q}

		err := NewService(tx).DeleteRound(context.Background(), uuid.New())
		if !errors.Is(err, ErrScorecardNotFound) {
			t.Fatalf("error = %v, want ErrScorecardNotFound", err)
		}
		if tx.committed {
			t.Error("transaction committed for a delete that removed nothing")
		}
	})

	t.Run("published cards can be deleted", func(t *testing.T) {
		q, card := startFixture(t)
		gradeAllHoles(t, q, card.ID)
		svc := NewService(&fakeTx{q: q})
		if _, err := svc.PublishRound(context.Background(), card.ID); err != nil {
			t.Fatalf("PublishRound returned error: %v", err)
		}

		if err := svc.DeleteRound(context.Background(), card.ID); err != nil {
			t.Fatalf("DeleteRound on a published card returned error: %v", err)
		}
	})
}

// firstScore returns the score row for hole 1 of the given card.
func firstScore(t *testing.T, q *fakeQuerier, cardID uuid.UUID) store.ListScoresByScorecardRow {
	t.Helper()
	for _, row := range q.scoresByCard[cardID] {
		if row.HoleNumber == 1 {
			return row
		}
	}
	t.Fatalf("card %s has no hole 1", cardID)
	return store.ListScoresByScorecardRow{}
}

func TestPatchScoreWritesOnlyTheFieldsMentioned(t *testing.T) {
	q, card := startFixture(t)
	score := firstScore(t, q, card.ID)
	svc := NewService(&fakeTx{q: q})

	if _, err := svc.PatchScore(context.Background(), card.ID, score.ID, fullPatch()); err != nil {
		t.Fatalf("PatchScore returned error: %v", err)
	}

	// A second patch touching only total_putts must leave the grades alone.
	putts := int32(3)
	updated, err := svc.PatchScore(context.Background(), card.ID, score.ID,
		ScorePatch{TotalPutts: Optional[int32]{Set: true, Value: &putts}})
	if err != nil {
		t.Fatalf("second PatchScore returned error: %v", err)
	}

	if updated.TotalPutts == nil || *updated.TotalPutts != 3 {
		t.Errorf("TotalPutts = %v, want 3", updated.TotalPutts)
	}
	if updated.EnterZoneResult == nil || *updated.EnterZoneResult != store.ZoneResultCHECK {
		t.Errorf("EnterZoneResult = %v, want CHECK — an unmentioned field was overwritten", updated.EnterZoneResult)
	}
	if updated.DownInThreeResult == nil || updated.ShortPuttResult == nil {
		t.Error("an unmentioned grade was cleared")
	}
	// Hole context must come back with the row so the client can render it.
	if updated.HoleNumber != 1 || updated.Par != 4 {
		t.Errorf("hole context = number %d par %d, want number 1 par 4", updated.HoleNumber, updated.Par)
	}
	// Each patch reads the card under a row lock, so a publish cannot land
	// between the status check and the write.
	if len(q.lockedForUpdate) != 2 {
		t.Errorf("locked %d times, want one FOR UPDATE read per patch", len(q.lockedForUpdate))
	}
}

// An explicit null is how a player undoes a mis-tapped grade, and it has to be
// distinguishable from simply not mentioning the field.
func TestPatchScoreExplicitNullClearsAGrade(t *testing.T) {
	q, card := startFixture(t)
	score := firstScore(t, q, card.ID)
	svc := NewService(&fakeTx{q: q})

	if _, err := svc.PatchScore(context.Background(), card.ID, score.ID, fullPatch()); err != nil {
		t.Fatalf("PatchScore returned error: %v", err)
	}

	cleared, err := svc.PatchScore(context.Background(), card.ID, score.ID,
		ScorePatch{EnterZoneResult: Optional[store.ZoneResult]{Set: true, Value: nil}})
	if err != nil {
		t.Fatalf("clearing PatchScore returned error: %v", err)
	}

	if cleared.EnterZoneResult != nil {
		t.Errorf("EnterZoneResult = %v, want nil after an explicit null", *cleared.EnterZoneResult)
	}
	if cleared.TotalPutts == nil || *cleared.TotalPutts != 2 {
		t.Errorf("TotalPutts = %v, want 2 — clearing one field cleared another", cleared.TotalPutts)
	}
}

func TestPatchScoreRejections(t *testing.T) {
	t.Run("empty patch", func(t *testing.T) {
		q, card := startFixture(t)
		score := firstScore(t, q, card.ID)
		tx := &fakeTx{q: q}

		_, err := NewService(tx).PatchScore(context.Background(), card.ID, score.ID, ScorePatch{})
		if !errors.Is(err, ErrEmptyPatch) {
			t.Fatalf("error = %v, want ErrEmptyPatch", err)
		}
		if tx.committed {
			t.Error("opened a transaction for a patch that changes nothing")
		}
	})

	t.Run("unknown scorecard", func(t *testing.T) {
		q, card := startFixture(t)
		score := firstScore(t, q, card.ID)

		_, err := NewService(&fakeTx{q: q}).PatchScore(context.Background(), uuid.New(), score.ID, fullPatch())
		if !errors.Is(err, ErrScorecardNotFound) {
			t.Fatalf("error = %v, want ErrScorecardNotFound", err)
		}
	})

	t.Run("unknown score", func(t *testing.T) {
		q, card := startFixture(t)
		tx := &fakeTx{q: q}

		_, err := NewService(tx).PatchScore(context.Background(), card.ID, uuid.New(), fullPatch())
		if !errors.Is(err, ErrScoreNotFound) {
			t.Fatalf("error = %v, want ErrScoreNotFound", err)
		}
		if tx.committed {
			t.Error("transaction committed for a score that does not exist")
		}
	})

	// A score id from someone else's card must not be reachable through this
	// card's URL, even though both ids are individually valid.
	t.Run("score belonging to another card", func(t *testing.T) {
		q, first := startFixture(t)
		gradeAllHoles(t, q, first.ID)
		svc := NewService(&fakeTx{q: q})
		if _, err := svc.PublishRound(context.Background(), first.ID); err != nil {
			t.Fatalf("PublishRound returned error: %v", err)
		}

		second, err := svc.StartRound(context.Background(), q.course.ID, q.user.ID)
		if err != nil {
			t.Fatalf("second StartRound returned error: %v", err)
		}

		foreign := firstScore(t, q, first.ID)
		_, err = svc.PatchScore(context.Background(), second.Scorecard.ID, foreign.ID, fullPatch())
		if !errors.Is(err, ErrScoreNotFound) {
			t.Fatalf("error = %v, want ErrScoreNotFound", err)
		}
	})

	// Once a round is closed its grades are the history FR2 assesses, not a draft.
	t.Run("published card", func(t *testing.T) {
		q, card := startFixture(t)
		gradeAllHoles(t, q, card.ID)
		score := firstScore(t, q, card.ID)
		svc := NewService(&fakeTx{q: q})
		if _, err := svc.PublishRound(context.Background(), card.ID); err != nil {
			t.Fatalf("PublishRound returned error: %v", err)
		}

		tx := &fakeTx{q: q}
		_, err := NewService(tx).PatchScore(context.Background(), card.ID, score.ID, fullPatch())
		if !errors.Is(err, ErrScorecardClosed) {
			t.Fatalf("error = %v, want ErrScorecardClosed", err)
		}
		if tx.committed {
			t.Error("transaction committed for an edit to a published card")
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

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/robertbonagura/scoring-method-scorecard/internal/round"
	"github.com/robertbonagura/scoring-method-scorecard/internal/store"
)

type stubRounds struct {
	result *round.Round
	score  *round.Score
	rows   []store.ListScorecardsRow
	err    error
	called bool

	// gotFilter and gotPatch record what the handler passed down, so the
	// query-parameter and body parsing can be asserted without a database.
	gotFilter  round.ListFilter
	gotPatch   round.ScorePatch
	gotID      uuid.UUID
	gotScoreID uuid.UUID
}

func (s *stubRounds) StartRound(_ context.Context, _, _ uuid.UUID) (*round.Round, error) {
	s.called = true
	return s.result, s.err
}

func (s *stubRounds) GetRound(_ context.Context, id uuid.UUID) (*round.Round, error) {
	s.called = true
	s.gotID = id
	return s.result, s.err
}

func (s *stubRounds) ListRounds(_ context.Context, filter round.ListFilter) ([]store.ListScorecardsRow, error) {
	s.called = true
	s.gotFilter = filter
	return s.rows, s.err
}

func (s *stubRounds) PublishRound(_ context.Context, id uuid.UUID) (*round.Round, error) {
	s.called = true
	s.gotID = id
	return s.result, s.err
}

func (s *stubRounds) PatchScore(_ context.Context, scorecardID, scoreID uuid.UUID, patch round.ScorePatch) (*round.Score, error) {
	s.called = true
	s.gotID, s.gotScoreID, s.gotPatch = scorecardID, scoreID, patch
	return s.score, s.err
}

func (s *stubRounds) DeleteRound(_ context.Context, id uuid.UUID) error {
	s.called = true
	s.gotID = id
	return s.err
}

func newTestServer(rounds RoundService) http.Handler {
	return newTestServerWithCORS(rounds, nil)
}

func newTestServerWithCORS(rounds RoundService, corsOrigins []string) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(rounds, nil, logger, corsOrigins).Handler()
}

func post(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestStartRoundValidation(t *testing.T) {
	validUser := uuid.NewString()
	validCourse := uuid.NewString()

	tests := []struct {
		name     string
		path     string
		body     string
		wantCode string
	}{
		{"malformed course id", "/courses/not-a-uuid/start_round", `{"user_id":"` + validUser + `"}`, "invalid_course_id"},
		{"malformed user id", "/courses/" + validCourse + "/start_round", `{"user_id":"nope"}`, "invalid_user_id"},
		{"missing user id", "/courses/" + validCourse + "/start_round", `{}`, "invalid_user_id"},
		{"not json", "/courses/" + validCourse + "/start_round", `not json`, "invalid_body"},
		{"unknown field", "/courses/" + validCourse + "/start_round", `{"user_id":"` + validUser + `","x":1}`, "invalid_body"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubRounds{}
			rec := post(t, newTestServer(stub), tt.path, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			if got := decodeError(t, rec).Error.Code; got != tt.wantCode {
				t.Errorf("error code = %q, want %q", got, tt.wantCode)
			}
			if stub.called {
				t.Error("service was called despite invalid input")
			}
		})
	}
}

func TestStartRoundErrorMapping(t *testing.T) {
	existing := uuid.New()

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"unknown course", round.ErrCourseNotFound, http.StatusNotFound, "course_not_found"},
		{"unknown user", round.ErrUserNotFound, http.StatusNotFound, "user_not_found"},
		{"active round", round.ErrActiveRound{ScorecardID: existing}, http.StatusConflict, "round_in_progress"},
		{"course without holes", round.ErrCourseHasNoHoles, http.StatusUnprocessableEntity, "course_has_no_holes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestServer(&stubRounds{err: tt.err})
			rec := post(t, h, "/courses/"+uuid.NewString()+"/start_round",
				`{"user_id":"`+uuid.NewString()+`"}`)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			body := decodeError(t, rec)
			if body.Error.Code != tt.wantCode {
				t.Errorf("error code = %q, want %q", body.Error.Code, tt.wantCode)
			}
			// A 409 must tell the client which card to resume.
			if tt.wantStatus == http.StatusConflict {
				if got := body.Error.Details["scorecard_id"]; got != existing.String() {
					t.Errorf("details.scorecard_id = %v, want %s", got, existing)
				}
			}
		})
	}
}

func TestStartRoundSuccessResponse(t *testing.T) {
	cardID := uuid.New()
	holeID := uuid.New()
	scoreID := uuid.New()

	stub := &stubRounds{result: &round.Round{
		Scorecard: store.Scorecard{
			ID:       cardID,
			CourseID: uuid.New(),
			UserID:   uuid.New(),
			Status:   store.ScorecardStatusINPROGRESS,
		},
		Scores: []round.Score{{
			ID:         scoreID,
			HoleID:     holeID,
			HoleNumber: 1,
			Par:        4,
			Yards:      412,
		}},
	}}

	rec := post(t, newTestServer(stub), "/courses/"+uuid.NewString()+"/start_round",
		`{"user_id":"`+uuid.NewString()+`"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	var got scorecardResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.ID != cardID {
		t.Errorf("id = %s, want %s", got.ID, cardID)
	}
	if got.Status != "IN_PROGRESS" {
		t.Errorf("status = %q, want IN_PROGRESS", got.Status)
	}
	if len(got.Scores) != 1 {
		t.Fatalf("got %d scores, want 1", len(got.Scores))
	}

	// The client needs the score id to PATCH, and the hole context to render.
	s := got.Scores[0]
	if s.ID != scoreID || s.HoleNumber != 1 || s.Par != 4 || s.Yards != 412 {
		t.Errorf("score = %+v, missing id or hole context", s)
	}
	// Un-played holes must come back as explicit nulls, not zero values.
	if s.EnterZoneResult != nil || s.TotalPutts != nil {
		t.Errorf("expected null grades on a fresh card, got %+v", s)
	}
}

// do issues a request with no body, for the GET and DELETE routes.
func do(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func fullCard(status store.ScorecardStatus) *round.Round {
	return &round.Round{
		Scorecard: store.Scorecard{
			ID:       uuid.New(),
			CourseID: uuid.New(),
			UserID:   uuid.New(),
			Status:   status,
		},
		Scores: []round.Score{{
			ID: uuid.New(), HoleID: uuid.New(), HoleNumber: 1, Par: 4, Yards: 412,
		}},
	}
}

// A malformed scorecard_id must be rejected before the service is reached, on
// every route that takes one.
func TestScorecardIDValidation(t *testing.T) {
	routes := []struct{ method, path string }{
		{http.MethodGet, "/scorecards/not-a-uuid"},
		{http.MethodDelete, "/scorecards/not-a-uuid"},
		{http.MethodPost, "/scorecards/not-a-uuid/publish"},
	}

	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			stub := &stubRounds{}
			rec := do(t, newTestServer(stub), rt.method, rt.path)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			if got := decodeError(t, rec).Error.Code; got != "invalid_scorecard_id" {
				t.Errorf("error code = %q, want invalid_scorecard_id", got)
			}
			if stub.called {
				t.Error("service was called despite an invalid scorecard_id")
			}
		})
	}
}

func TestGetRound(t *testing.T) {
	t.Run("returns the card", func(t *testing.T) {
		card := fullCard(store.ScorecardStatusINPROGRESS)
		stub := &stubRounds{result: card}

		rec := do(t, newTestServer(stub), http.MethodGet, "/scorecards/"+card.Scorecard.ID.String())
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if stub.gotID != card.Scorecard.ID {
			t.Errorf("service got id %s, want %s", stub.gotID, card.Scorecard.ID)
		}

		var got scorecardResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if got.ID != card.Scorecard.ID || len(got.Scores) != 1 {
			t.Errorf("response = %+v, want the card and its scores", got)
		}
	})

	t.Run("unknown card is a 404", func(t *testing.T) {
		h := newTestServer(&stubRounds{err: round.ErrScorecardNotFound})

		rec := do(t, h, http.MethodGet, "/scorecards/"+uuid.NewString())
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
		if got := decodeError(t, rec).Error.Code; got != "scorecard_not_found" {
			t.Errorf("error code = %q, want scorecard_not_found", got)
		}
	})
}

func TestListRoundsParsesFilters(t *testing.T) {
	userID := uuid.New()

	t.Run("defaults", func(t *testing.T) {
		stub := &stubRounds{}
		rec := do(t, newTestServer(stub), http.MethodGet, "/scorecards")

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if stub.gotFilter.UserID != nil || stub.gotFilter.Status != nil {
			t.Errorf("filter = %+v, want no filters", stub.gotFilter)
		}
		if stub.gotFilter.Limit != defaultRoundLimit {
			t.Errorf("limit = %d, want %d", stub.gotFilter.Limit, defaultRoundLimit)
		}
	})

	t.Run("all filters", func(t *testing.T) {
		stub := &stubRounds{}
		do(t, newTestServer(stub), http.MethodGet,
			"/scorecards?user_id="+userID.String()+"&status=PUBLISHED&limit=5")

		if stub.gotFilter.UserID == nil || *stub.gotFilter.UserID != userID {
			t.Errorf("user_id = %v, want %s", stub.gotFilter.UserID, userID)
		}
		if stub.gotFilter.Status == nil || *stub.gotFilter.Status != store.ScorecardStatusPUBLISHED {
			t.Errorf("status = %v, want PUBLISHED", stub.gotFilter.Status)
		}
		if stub.gotFilter.Limit != 5 {
			t.Errorf("limit = %d, want 5", stub.gotFilter.Limit)
		}
	})

	t.Run("bad filters", func(t *testing.T) {
		tests := []struct{ query, wantCode string }{
			{"user_id=nope", "invalid_user_id"},
			{"status=FINISHED", "invalid_status"},
			{"limit=0", "invalid_limit"},
			{"limit=abc", "invalid_limit"},
			{"limit=201", "invalid_limit"},
		}

		for _, tt := range tests {
			t.Run(tt.query, func(t *testing.T) {
				stub := &stubRounds{}
				rec := do(t, newTestServer(stub), http.MethodGet, "/scorecards?"+tt.query)

				if rec.Code != http.StatusBadRequest {
					t.Errorf("status = %d, want 400", rec.Code)
				}
				if got := decodeError(t, rec).Error.Code; got != tt.wantCode {
					t.Errorf("error code = %q, want %q", got, tt.wantCode)
				}
				if stub.called {
					t.Error("service was called despite an invalid filter")
				}
			})
		}
	})
}

func TestListRoundsResponseShape(t *testing.T) {
	stub := &stubRounds{rows: []store.ListScorecardsRow{{
		ID:            uuid.New(),
		CourseID:      uuid.New(),
		UserID:        uuid.New(),
		CourseName:    "Pebble Beach",
		Status:        store.ScorecardStatusINPROGRESS,
		HoleCount:     18,
		HolesRecorded: 7,
	}}}

	rec := do(t, newTestServer(stub), http.MethodGet, "/scorecards")

	var got scorecardListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got.Scorecards) != 1 {
		t.Fatalf("got %d summaries, want 1", len(got.Scorecards))
	}
	s := got.Scorecards[0]
	if s.CourseName != "Pebble Beach" || s.HoleCount != 18 || s.HolesRecorded != 7 {
		t.Errorf("summary = %+v, want course name and recorded counts", s)
	}
}

// An empty list must serialise as [] rather than null, so clients can map over
// it without a nil check.
func TestListRoundsEmptyIsAnArray(t *testing.T) {
	rec := do(t, newTestServer(&stubRounds{}), http.MethodGet, "/scorecards")

	if got := strings.TrimSpace(rec.Body.String()); got != `{"scorecards":[]}` {
		t.Errorf("body = %s, want an empty array", got)
	}
}

func TestPublishRound(t *testing.T) {
	t.Run("returns the published card", func(t *testing.T) {
		card := fullCard(store.ScorecardStatusPUBLISHED)
		stub := &stubRounds{result: card}

		rec := post(t, newTestServer(stub), "/scorecards/"+card.Scorecard.ID.String()+"/publish", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}

		var got scorecardResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if got.Status != "PUBLISHED" {
			t.Errorf("status = %q, want PUBLISHED", got.Status)
		}
		if len(got.Scores) != 1 {
			t.Errorf("got %d scores, want the full card back", len(got.Scores))
		}
	})

	t.Run("error mapping", func(t *testing.T) {
		tests := []struct {
			err        error
			wantStatus int
			wantCode   string
		}{
			{round.ErrScorecardNotFound, http.StatusNotFound, "scorecard_not_found"},
			{round.ErrAlreadyPublished, http.StatusConflict, "already_published"},
		}

		for _, tt := range tests {
			t.Run(tt.wantCode, func(t *testing.T) {
				h := newTestServer(&stubRounds{err: tt.err})
				rec := post(t, h, "/scorecards/"+uuid.NewString()+"/publish", "")

				if rec.Code != tt.wantStatus {
					t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
				}
				if got := decodeError(t, rec).Error.Code; got != tt.wantCode {
					t.Errorf("error code = %q, want %q", got, tt.wantCode)
				}
			})
		}
	})

	// The whole point of the 409 is telling the player which holes to go back
	// and fill in, so the hole numbers have to survive into the response body.
	t.Run("incomplete card names the missing holes", func(t *testing.T) {
		h := newTestServer(&stubRounds{err: round.ErrIncompleteScorecard{MissingHoles: []int32{7, 12}}})

		rec := post(t, h, "/scorecards/"+uuid.NewString()+"/publish", "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}

		body := decodeError(t, rec)
		if body.Error.Code != "incomplete_scorecard" {
			t.Errorf("error code = %q, want incomplete_scorecard", body.Error.Code)
		}
		missing, ok := body.Error.Details["missing_holes"].([]any)
		if !ok || len(missing) != 2 || missing[0] != float64(7) || missing[1] != float64(12) {
			t.Errorf("details.missing_holes = %v, want [7 12]", body.Error.Details["missing_holes"])
		}
	})
}

// patch issues a PATCH with a JSON body.
func patch(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func scorePath(cardID, scoreID uuid.UUID) string {
	return "/scorecards/" + cardID.String() + "/scores/" + scoreID.String()
}

// A field the caller left out and a field they sent as null must reach the
// service as different things — that distinction is the whole contract of PATCH.
func TestPatchScoreDistinguishesAbsentFromNull(t *testing.T) {
	cardID, scoreID := uuid.New(), uuid.New()
	stub := &stubRounds{score: &round.Score{ID: scoreID, HoleNumber: 1, Par: 4, Yards: 412}}

	rec := patch(t, newTestServer(stub), scorePath(cardID, scoreID),
		`{"enter_zone_result":null,"total_putts":2}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if stub.gotID != cardID || stub.gotScoreID != scoreID {
		t.Errorf("service got ids (%s, %s), want (%s, %s)", stub.gotID, stub.gotScoreID, cardID, scoreID)
	}

	got := stub.gotPatch
	// Sent as null: mentioned, with no value — clear the grade.
	if !got.EnterZoneResult.Set || got.EnterZoneResult.Value != nil {
		t.Errorf("enter_zone_result = %+v, want Set with a nil Value", got.EnterZoneResult)
	}
	// Sent with a value.
	if !got.TotalPutts.Set || got.TotalPutts.Value == nil || *got.TotalPutts.Value != 2 {
		t.Errorf("total_putts = %+v, want Set with value 2", got.TotalPutts)
	}
	// Left out entirely: leave the column alone.
	if got.ShortPuttResult.Set || got.DownInThreeResult.Set || got.TotalStrokes.Set {
		t.Error("a field the caller never mentioned came through as Set")
	}
}

func TestPatchScoreResponseIsTheSingleScore(t *testing.T) {
	scoreID := uuid.New()
	zone := store.ZoneResultO
	putts := int32(3)
	stub := &stubRounds{score: &round.Score{
		ID: scoreID, HoleID: uuid.New(), HoleNumber: 7, Par: 3, Yards: 168,
		EnterZoneResult: &zone, TotalPutts: &putts,
	}}

	rec := patch(t, newTestServer(stub), scorePath(uuid.New(), scoreID), `{"enter_zone_result":"O"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var got scoreResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.ID != scoreID || got.HoleNumber != 7 || got.Par != 3 || got.Yards != 168 {
		t.Errorf("score = %+v, missing id or hole context", got)
	}
	if got.EnterZoneResult == nil || *got.EnterZoneResult != "O" {
		t.Errorf("enter_zone_result = %v, want O", got.EnterZoneResult)
	}
	// Grades the player has not recorded stay explicit nulls.
	if got.DownInThreeResult != nil || got.ShortPuttResult != nil {
		t.Errorf("expected nulls for unrecorded grades, got %+v", got)
	}
}

// Bad grades and out-of-range counts are rejected here rather than reaching
// Postgres, where a bad enum cast or a CHECK violation would surface as a 500.
func TestPatchScoreValidation(t *testing.T) {
	cardID, scoreID := uuid.New(), uuid.New()

	tests := []struct {
		name     string
		path     string
		body     string
		wantCode string
	}{
		{"malformed scorecard id", "/scorecards/nope/scores/" + scoreID.String(), `{"total_putts":2}`, "invalid_scorecard_id"},
		{"malformed score id", "/scorecards/" + cardID.String() + "/scores/nope", `{"total_putts":2}`, "invalid_score_id"},
		{"not json", scorePath(cardID, scoreID), `not json`, "invalid_body"},
		{"unknown field", scorePath(cardID, scoreID), `{"mulligans":1}`, "invalid_body"},
		{"bad zone grade", scorePath(cardID, scoreID), `{"enter_zone_result":"MAYBE"}`, "invalid_enter_zone_result"},
		{"grade from another enum", scorePath(cardID, scoreID), `{"down_in_three_result":"PLUS"}`, "invalid_down_in_three_result"},
		{"bad short putt grade", scorePath(cardID, scoreID), `{"short_putt_result":"O"}`, "invalid_short_putt_result"},
		{"negative putts", scorePath(cardID, scoreID), `{"total_putts":-1}`, "invalid_total_putts"},
		{"zero strokes", scorePath(cardID, scoreID), `{"total_strokes":0}`, "invalid_total_strokes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubRounds{}
			rec := patch(t, newTestServer(stub), tt.path, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if got := decodeError(t, rec).Error.Code; got != tt.wantCode {
				t.Errorf("error code = %q, want %q", got, tt.wantCode)
			}
			if stub.called {
				t.Error("service was called despite invalid input")
			}
		})
	}
}

func TestPatchScoreErrorMapping(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{round.ErrScorecardNotFound, http.StatusNotFound, "scorecard_not_found"},
		{round.ErrScoreNotFound, http.StatusNotFound, "score_not_found"},
		{round.ErrScorecardClosed, http.StatusConflict, "scorecard_published"},
		{round.ErrEmptyPatch, http.StatusBadRequest, "empty_patch"},
	}

	for _, tt := range tests {
		t.Run(tt.wantCode, func(t *testing.T) {
			h := newTestServer(&stubRounds{err: tt.err})
			rec := patch(t, h, scorePath(uuid.New(), uuid.New()), `{"total_putts":2}`)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := decodeError(t, rec).Error.Code; got != tt.wantCode {
				t.Errorf("error code = %q, want %q", got, tt.wantCode)
			}
		})
	}
}

func TestDeleteRound(t *testing.T) {
	t.Run("204 with no body", func(t *testing.T) {
		id := uuid.New()
		stub := &stubRounds{}

		rec := do(t, newTestServer(stub), http.MethodDelete, "/scorecards/"+id.String())
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
		}
		if rec.Body.Len() != 0 {
			t.Errorf("body = %q, want empty", rec.Body.String())
		}
		if stub.gotID != id {
			t.Errorf("service got id %s, want %s", stub.gotID, id)
		}
	})

	t.Run("unknown card is a 404", func(t *testing.T) {
		h := newTestServer(&stubRounds{err: round.ErrScorecardNotFound})

		rec := do(t, h, http.MethodDelete, "/scorecards/"+uuid.NewString())
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
		if got := decodeError(t, rec).Error.Code; got != "scorecard_not_found" {
			t.Errorf("error code = %q, want scorecard_not_found", got)
		}
	})
}

// An unexpected domain error must not leak its message to the client.
func TestUnexpectedErrorIsA500(t *testing.T) {
	h := newTestServer(&stubRounds{err: errors.New("connection reset by peer")})

	rec := do(t, h, http.MethodGet, "/scorecards/"+uuid.NewString())
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := decodeError(t, rec)
	if body.Error.Code != "internal_error" {
		t.Errorf("error code = %q, want internal_error", body.Error.Code)
	}
	if strings.Contains(body.Error.Message, "connection reset") {
		t.Errorf("message %q leaks the underlying error", body.Error.Message)
	}
}

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	newTestServer(&stubRounds{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestRequestIDIsEchoed(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-Id", "trace-me")
	newTestServer(&stubRounds{}).ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-Id"); got != "trace-me" {
		t.Errorf("X-Request-Id = %q, want the inbound value to be preserved", got)
	}
}

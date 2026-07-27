package api

import (
	"context"
	"encoding/json"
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
	err    error
	called bool
}

func (s *stubRounds) StartRound(_ context.Context, _, _ uuid.UUID) (*round.Round, error) {
	s.called = true
	return s.result, s.err
}

func newTestServer(rounds RoundService) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(rounds, nil, logger).Handler()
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
		Scores: []store.ListScoresByScorecardRow{{
			ID:         scoreID,
			HoleID:     holeID,
			HoleNumber: 1,
			HolePar:    4,
			HoleYards:  412,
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

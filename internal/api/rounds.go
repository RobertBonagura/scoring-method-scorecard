package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/robertbonagura/scoring-method-scorecard/internal/round"
)

type startRoundRequest struct {
	UserID string `json:"user_id"`
}

// scorecardResponse is hand-written rather than reusing the generated store
// structs, so the wire format does not shift every time the schema changes.
type scorecardResponse struct {
	ID       uuid.UUID       `json:"id"`
	CourseID uuid.UUID       `json:"course_id"`
	UserID   uuid.UUID       `json:"user_id"`
	Date     string          `json:"date"`
	Status   string          `json:"status"`
	Scores   []scoreResponse `json:"scores"`
}

// scoreResponse carries the hole context alongside the grades so the client can
// render a full card from one response. The grade fields are null until the
// player records that hole.
type scoreResponse struct {
	ID                uuid.UUID `json:"id"`
	HoleID            uuid.UUID `json:"hole_id"`
	HoleNumber        int32     `json:"hole_number"`
	Par               int32     `json:"par"`
	Yards             int32     `json:"yards"`
	EnterZoneResult   *string   `json:"enter_zone_result"`
	DownInThreeResult *string   `json:"down_in_three_result"`
	ShortPuttResult   *string   `json:"short_putt_result"`
	TotalPutts        *int32    `json:"total_putts"`
	TotalStrokes      *int32    `json:"total_strokes"`
}

// startRound handles POST /courses/{course_id}/start_round.
func (s *Server) startRound(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(r.PathValue("course_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_course_id", "course_id must be a valid UUID")
		return
	}

	var req startRoundRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be a JSON object with a user_id field")
		return
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_user_id", "user_id must be a valid UUID")
		return
	}

	result, err := s.rounds.StartRound(r.Context(), courseID, userID)
	if err != nil {
		s.writeStartRoundError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, toScorecardResponse(result))
}

func (s *Server) writeStartRoundError(w http.ResponseWriter, r *http.Request, err error) {
	var active round.ErrActiveRound

	switch {
	case errors.Is(err, round.ErrCourseNotFound):
		writeError(w, http.StatusNotFound, "course_not_found", "course not found")
	case errors.Is(err, round.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user_not_found", "user not found")
	case errors.Is(err, round.ErrCourseHasNoHoles):
		writeError(w, http.StatusUnprocessableEntity, "course_has_no_holes", "course has no holes configured")
	case errors.As(err, &active):
		details := map[string]any{}
		if active.ScorecardID != uuid.Nil {
			details["scorecard_id"] = active.ScorecardID
		}
		writeErrorDetails(w, http.StatusConflict, "round_in_progress",
			"user already has a round in progress", details)
	default:
		s.logger.ErrorContext(r.Context(), "start round failed",
			"error", err, "request_id", RequestIDFrom(r.Context()))
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func toScorecardResponse(rd *round.Round) scorecardResponse {
	scores := make([]scoreResponse, 0, len(rd.Scores))
	for _, sc := range rd.Scores {
		scores = append(scores, scoreResponse{
			ID:                sc.ID,
			HoleID:            sc.HoleID,
			HoleNumber:        sc.HoleNumber,
			Par:               sc.HolePar,
			Yards:             sc.HoleYards,
			EnterZoneResult:   enumPtr(sc.EnterZoneResult),
			DownInThreeResult: enumPtr(sc.DownInThreeResult),
			ShortPuttResult:   enumPtr(sc.ShortPuttResult),
			TotalPutts:        sc.TotalPutts,
			TotalStrokes:      sc.TotalStrokes,
		})
	}

	var date string
	if rd.Scorecard.Date.Valid {
		date = rd.Scorecard.Date.Time.Format("2006-01-02")
	}

	return scorecardResponse{
		ID:       rd.Scorecard.ID,
		CourseID: rd.Scorecard.CourseID,
		UserID:   rd.Scorecard.UserID,
		Date:     date,
		Status:   string(rd.Scorecard.Status),
		Scores:   scores,
	}
}

// enumPtr converts a nullable generated enum pointer to a nullable string,
// keeping the JSON contract independent of the generated Go types.
func enumPtr[T ~string](v *T) *string {
	if v == nil {
		return nil
	}
	s := string(*v)
	return &s
}

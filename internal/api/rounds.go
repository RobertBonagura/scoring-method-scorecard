package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/robertbonagura/scoring-method-scorecard/internal/round"
	"github.com/robertbonagura/scoring-method-scorecard/internal/store"
)

// Bounds on GET /scorecards. A cap exists so one caller cannot ask for every
// round ever played and blow the p95 latency budget.
const (
	defaultRoundLimit = 50
	maxRoundLimit     = 200
)

type startRoundRequest struct {
	UserID string `json:"user_id"`
}

// optional is a JSON field that can tell "absent" from "explicitly null".
//
// A plain *T collapses the two: encoding/json leaves the pointer nil in both
// cases, so a handler cannot tell "don't touch this grade" from "clear this
// grade". UnmarshalJSON is only called for keys that are actually present, so
// recording that fact here is enough to recover the distinction.
type optional[T any] struct {
	set   bool
	value *T
}

func (o *optional[T]) UnmarshalJSON(data []byte) error {
	o.set = true
	if string(data) == "null" {
		o.value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.value = &v
	return nil
}

// patchScoreRequest decodes grades as plain strings rather than straight into
// the generated enum types, so an unknown value is rejected here as a 400 with a
// useful message instead of reaching Postgres as a bad enum cast and surfacing
// as a 500. Same reasoning as parseStatus.
type patchScoreRequest struct {
	EnterZoneResult   optional[string] `json:"enter_zone_result"`
	DownInThreeResult optional[string] `json:"down_in_three_result"`
	ShortPuttResult   optional[string] `json:"short_putt_result"`
	TotalPutts        optional[int32]  `json:"total_putts"`
	TotalStrokes      optional[int32]  `json:"total_strokes"`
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

// scorecardListResponse wraps the list in an object rather than returning a bare
// JSON array, so pagination fields can be added later without a breaking change.
type scorecardListResponse struct {
	Scorecards []scorecardSummaryResponse `json:"scorecards"`
}

// scorecardSummaryResponse is the list-view shape: no score rows, but enough
// counts to show how far through a round the player got.
type scorecardSummaryResponse struct {
	ID            uuid.UUID `json:"id"`
	CourseID      uuid.UUID `json:"course_id"`
	CourseName    string    `json:"course_name"`
	UserID        uuid.UUID `json:"user_id"`
	Date          string    `json:"date"`
	Status        string    `json:"status"`
	HoleCount     int64     `json:"hole_count"`
	HolesRecorded int64     `json:"holes_recorded"`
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
		s.writeRoundError(w, r, "start round", err)
		return
	}

	writeJSON(w, http.StatusCreated, toScorecardResponse(result))
}

// getRound handles GET /scorecards/{scorecard_id}.
func (s *Server) getRound(w http.ResponseWriter, r *http.Request) {
	scorecardID, ok := parseScorecardID(w, r)
	if !ok {
		return
	}

	result, err := s.rounds.GetRound(r.Context(), scorecardID)
	if err != nil {
		s.writeRoundError(w, r, "get round", err)
		return
	}

	writeJSON(w, http.StatusOK, toScorecardResponse(result))
}

// listRounds handles GET /scorecards, optionally filtered by user_id and status.
func (s *Server) listRounds(w http.ResponseWriter, r *http.Request) {
	filter := round.ListFilter{Limit: defaultRoundLimit}
	query := r.URL.Query()

	if raw := query.Get("user_id"); raw != "" {
		userID, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_user_id", "user_id must be a valid UUID")
			return
		}
		filter.UserID = &userID
	}

	if raw := query.Get("status"); raw != "" {
		status, err := parseStatus(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_status",
				"status must be IN_PROGRESS or PUBLISHED")
			return
		}
		filter.Status = &status
	}

	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxRoundLimit {
			writeError(w, http.StatusBadRequest, "invalid_limit",
				fmt.Sprintf("limit must be an integer between 1 and %d", maxRoundLimit))
			return
		}
		filter.Limit = int32(limit)
	}

	rows, err := s.rounds.ListRounds(r.Context(), filter)
	if err != nil {
		s.writeRoundError(w, r, "list rounds", err)
		return
	}

	writeJSON(w, http.StatusOK, toScorecardListResponse(rows))
}

// publishRound handles POST /scorecards/{scorecard_id}/publish.
func (s *Server) publishRound(w http.ResponseWriter, r *http.Request) {
	scorecardID, ok := parseScorecardID(w, r)
	if !ok {
		return
	}

	result, err := s.rounds.PublishRound(r.Context(), scorecardID)
	if err != nil {
		s.writeRoundError(w, r, "publish round", err)
		return
	}

	// Publish returns the whole card, not just the new status: it is the last
	// call of a round, and the client wants the final card to display.
	writeJSON(w, http.StatusOK, toScorecardResponse(result))
}

// patchScore handles PATCH /scorecards/{scorecard_id}/scores/{score_id}.
func (s *Server) patchScore(w http.ResponseWriter, r *http.Request) {
	scorecardID, ok := parseScorecardID(w, r)
	if !ok {
		return
	}

	scoreID, err := uuid.Parse(r.PathValue("score_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_score_id", "score_id must be a valid UUID")
		return
	}

	var req patchScoreRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body",
			"request body must be a JSON object of score fields to update")
		return
	}

	patch, apiErr := req.toPatch()
	if apiErr != nil {
		writeError(w, http.StatusBadRequest, apiErr.code, apiErr.message)
		return
	}

	// Only the patched hole comes back, not the whole card: this fires once per
	// hole as the player walks the course, and re-sending 18 rows every time is
	// the wrong default under a p95 < 300ms budget.
	score, err := s.rounds.PatchScore(r.Context(), scorecardID, scoreID, patch)
	if err != nil {
		s.writeRoundError(w, r, "patch score", err)
		return
	}

	writeJSON(w, http.StatusOK, toScoreResponse(*score))
}

// fieldError names the specific field a 400 came from, so the client can point
// at the offending input rather than re-validating the whole body.
type fieldError struct {
	code    string
	message string
}

// toPatch validates the decoded body and maps it onto the domain patch type.
func (r patchScoreRequest) toPatch() (round.ScorePatch, *fieldError) {
	var patch round.ScorePatch
	var err *fieldError

	if patch.EnterZoneResult, err = mapOptional(r.EnterZoneResult, "enter_zone_result", parseZoneResult); err != nil {
		return patch, err
	}
	if patch.DownInThreeResult, err = mapOptional(r.DownInThreeResult, "down_in_three_result", parseDownInThree); err != nil {
		return patch, err
	}
	if patch.ShortPuttResult, err = mapOptional(r.ShortPuttResult, "short_putt_result", parseShortPutt); err != nil {
		return patch, err
	}
	if patch.TotalPutts, err = mapOptional(r.TotalPutts, "total_putts", parseTotalPutts); err != nil {
		return patch, err
	}
	if patch.TotalStrokes, err = mapOptional(r.TotalStrokes, "total_strokes", parseTotalStrokes); err != nil {
		return patch, err
	}

	return patch, nil
}

// mapOptional carries the set/null distinction across from the wire type to the
// domain type, running parse over a value that is actually present. An absent or
// null field is never parsed, so "clear this grade" never has to satisfy the
// value rules.
func mapOptional[W, D any](o optional[W], field string, parse func(W) (D, error)) (round.Optional[D], *fieldError) {
	out := round.Optional[D]{Set: o.set}
	if o.value == nil {
		return out, nil
	}

	v, err := parse(*o.value)
	if err != nil {
		return out, &fieldError{code: "invalid_" + field, message: err.Error()}
	}
	out.Value = &v
	return out, nil
}

func parseZoneResult(raw string) (store.ZoneResult, error) {
	switch v := store.ZoneResult(raw); v {
	case store.ZoneResultCHECK, store.ZoneResultX, store.ZoneResultO:
		return v, nil
	default:
		return "", errors.New("enter_zone_result must be CHECK, X or O")
	}
}

func parseDownInThree(raw string) (store.DownInThree, error) {
	switch v := store.DownInThree(raw); v {
	case store.DownInThreeCHECK, store.DownInThreeX:
		return v, nil
	default:
		return "", errors.New("down_in_three_result must be CHECK or X")
	}
}

func parseShortPutt(raw string) (store.ShortPutt, error) {
	switch v := store.ShortPutt(raw); v {
	case store.ShortPuttCHECK, store.ShortPuttX, store.ShortPuttPLUS:
		return v, nil
	default:
		return "", errors.New("short_putt_result must be CHECK, X or PLUS")
	}
}

// The bounds mirror the CHECK constraints on the scores table. Catching them
// here turns what would be a 500 from a constraint violation into a 400.
func parseTotalPutts(v int32) (int32, error) {
	if v < 0 {
		return 0, errors.New("total_putts must be zero or greater")
	}
	return v, nil
}

func parseTotalStrokes(v int32) (int32, error) {
	if v < 1 {
		return 0, errors.New("total_strokes must be greater than zero")
	}
	return v, nil
}

// deleteRound handles DELETE /scorecards/{scorecard_id}.
func (s *Server) deleteRound(w http.ResponseWriter, r *http.Request) {
	scorecardID, ok := parseScorecardID(w, r)
	if !ok {
		return
	}

	if err := s.rounds.DeleteRound(r.Context(), scorecardID); err != nil {
		s.writeRoundError(w, r, "delete round", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// parseScorecardID pulls the path parameter shared by every /scorecards route,
// writing the 400 itself so handlers only branch on the ok flag.
func parseScorecardID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	scorecardID, err := uuid.Parse(r.PathValue("scorecard_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_scorecard_id", "scorecard_id must be a valid UUID")
		return uuid.Nil, false
	}
	return scorecardID, true
}

// parseStatus validates a status filter here rather than letting an unknown value
// reach Postgres as a bad enum cast, which would surface as a 500.
func parseStatus(raw string) (store.ScorecardStatus, error) {
	switch status := store.ScorecardStatus(raw); status {
	case store.ScorecardStatusINPROGRESS, store.ScorecardStatusPUBLISHED:
		return status, nil
	default:
		return "", fmt.Errorf("unknown scorecard status %q", raw)
	}
}

// writeRoundError maps domain errors to status codes. All the round handlers
// share it so the same domain error can never mean two different things to a
// client depending on which endpoint it came from. op names the operation for
// the 500 log line.
func (s *Server) writeRoundError(w http.ResponseWriter, r *http.Request, op string, err error) {
	var active round.ErrActiveRound
	var incomplete round.ErrIncompleteScorecard

	switch {
	case errors.Is(err, round.ErrCourseNotFound):
		writeError(w, http.StatusNotFound, "course_not_found", "course not found")
	case errors.Is(err, round.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user_not_found", "user not found")
	case errors.Is(err, round.ErrScorecardNotFound):
		writeError(w, http.StatusNotFound, "scorecard_not_found", "scorecard not found")
	case errors.Is(err, round.ErrScoreNotFound):
		writeError(w, http.StatusNotFound, "score_not_found", "score not found on this scorecard")
	case errors.Is(err, round.ErrCourseHasNoHoles):
		writeError(w, http.StatusUnprocessableEntity, "course_has_no_holes", "course has no holes configured")
	case errors.Is(err, round.ErrEmptyPatch):
		writeError(w, http.StatusBadRequest, "empty_patch", "request body must set at least one field")
	case errors.Is(err, round.ErrAlreadyPublished):
		writeError(w, http.StatusConflict, "already_published", "scorecard is already published")
	case errors.Is(err, round.ErrScorecardClosed):
		writeError(w, http.StatusConflict, "scorecard_published", "a published scorecard can no longer be edited")
	case errors.As(err, &incomplete):
		writeErrorDetails(w, http.StatusConflict, "incomplete_scorecard",
			"every hole must be recorded before publishing",
			map[string]any{"missing_holes": incomplete.MissingHoles})
	case errors.As(err, &active):
		details := map[string]any{}
		if active.ScorecardID != uuid.Nil {
			details["scorecard_id"] = active.ScorecardID
		}
		writeErrorDetails(w, http.StatusConflict, "round_in_progress",
			"user already has a round in progress", details)
	default:
		s.logger.ErrorContext(r.Context(), op+" failed",
			"error", err, "request_id", RequestIDFrom(r.Context()))
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func toScoreResponse(sc round.Score) scoreResponse {
	return scoreResponse{
		ID:                sc.ID,
		HoleID:            sc.HoleID,
		HoleNumber:        sc.HoleNumber,
		Par:               sc.Par,
		Yards:             sc.Yards,
		EnterZoneResult:   enumPtr(sc.EnterZoneResult),
		DownInThreeResult: enumPtr(sc.DownInThreeResult),
		ShortPuttResult:   enumPtr(sc.ShortPuttResult),
		TotalPutts:        sc.TotalPutts,
		TotalStrokes:      sc.TotalStrokes,
	}
}

func toScorecardResponse(rd *round.Round) scorecardResponse {
	scores := make([]scoreResponse, 0, len(rd.Scores))
	for _, sc := range rd.Scores {
		scores = append(scores, toScoreResponse(sc))
	}

	return scorecardResponse{
		ID:       rd.Scorecard.ID,
		CourseID: rd.Scorecard.CourseID,
		UserID:   rd.Scorecard.UserID,
		Date:     formatDate(rd.Scorecard.Date),
		Status:   string(rd.Scorecard.Status),
		Scores:   scores,
	}
}

func toScorecardListResponse(rows []store.ListScorecardsRow) scorecardListResponse {
	summaries := make([]scorecardSummaryResponse, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, scorecardSummaryResponse{
			ID:            row.ID,
			CourseID:      row.CourseID,
			CourseName:    row.CourseName,
			UserID:        row.UserID,
			Date:          formatDate(row.Date),
			Status:        string(row.Status),
			HoleCount:     row.HoleCount,
			HolesRecorded: row.HolesRecorded,
		})
	}
	return scorecardListResponse{Scorecards: summaries}
}

// formatDate renders a date column as a plain YYYY-MM-DD string. The column is
// NOT NULL with a default, so an invalid value should not happen; an empty
// string is a safer wire value than a zero timestamp if it ever does.
func formatDate(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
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

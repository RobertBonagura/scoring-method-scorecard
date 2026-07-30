package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/robertbonagura/scoring-method-scorecard/internal/round"
	"github.com/robertbonagura/scoring-method-scorecard/internal/store"
)

// RoundService is the domain behaviour the HTTP layer depends on.
type RoundService interface {
	StartRound(ctx context.Context, courseID, userID uuid.UUID) (*round.Round, error)
	GetRound(ctx context.Context, scorecardID uuid.UUID) (*round.Round, error)
	ListRounds(ctx context.Context, filter round.ListFilter) ([]store.ListScorecardsRow, error)
	PatchScore(ctx context.Context, scorecardID, scoreID uuid.UUID, patch round.ScorePatch) (*round.Score, error)
	PublishRound(ctx context.Context, scorecardID uuid.UUID) (*round.Round, error)
	DeleteRound(ctx context.Context, scorecardID uuid.UUID) error
}

type Server struct {
	rounds RoundService
	pinger Pinger
	logger *slog.Logger
}

func NewServer(rounds RoundService, pinger Pinger, logger *slog.Logger) *Server {
	return &Server{rounds: rounds, pinger: pinger, logger: logger}
}

// Handler builds the routing table. Go 1.22+ ServeMux matches on method and
// path pattern, so no third-party router is needed.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("POST /courses/{course_id}/start_round", s.startRound)
	mux.HandleFunc("GET /scorecards", s.listRounds)
	mux.HandleFunc("GET /scorecards/{scorecard_id}", s.getRound)
	mux.HandleFunc("DELETE /scorecards/{scorecard_id}", s.deleteRound)
	mux.HandleFunc("PATCH /scorecards/{scorecard_id}/scores/{score_id}", s.patchScore)
	mux.HandleFunc("POST /scorecards/{scorecard_id}/publish", s.publishRound)

	return chain(mux,
		requestID,
		logging(s.logger),
		recoverer(s.logger),
	)
}

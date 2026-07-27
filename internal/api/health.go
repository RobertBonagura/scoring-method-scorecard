package api

import (
	"context"
	"net/http"
	"time"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// healthz is the liveness probe: it answers as long as the process is running
// and deliberately does not touch the database. A database blip should drain
// traffic, not trigger a pod restart loop.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz is the readiness probe: it reports whether this instance can actually
// serve requests, which means the database must be reachable.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if s.pinger == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	if err := s.pinger.Ping(ctx); err != nil {
		writeErrorDetails(w, http.StatusServiceUnavailable, "not_ready", "database unreachable",
			map[string]any{"reason": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

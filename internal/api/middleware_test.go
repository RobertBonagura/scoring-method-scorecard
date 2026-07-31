package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

const testOrigin = "http://localhost:5173"

// The Flutter client's grade taps are PATCHes carrying a JSON content type,
// which browsers preflight. If OPTIONS is not answered the PATCH is never sent,
// so this is the case that actually breaks the app when it regresses.
func TestCORSPreflightIsAnswered(t *testing.T) {
	h := newTestServerWithCORS(&stubRounds{}, []string{testOrigin})

	req := httptest.NewRequest(http.MethodOptions, "/scorecards/"+uuid.NewString()+"/scores/"+uuid.NewString(), nil)
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Access-Control-Request-Method", http.MethodPatch)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, testOrigin)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Error("Access-Control-Allow-Methods is empty")
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got == "" {
		t.Error("Access-Control-Allow-Headers is empty")
	}
	if got := rec.Header().Get("Vary"); got != "Origin" {
		t.Errorf("Vary = %q, want %q", got, "Origin")
	}
}

// The preflight must not reach the router: ServeMux has no OPTIONS route, so a
// request that fell through would 405 and the browser would block the PATCH.
func TestCORSPreflightDoesNotReachHandler(t *testing.T) {
	rounds := &stubRounds{}
	h := newTestServerWithCORS(rounds, []string{testOrigin})

	req := httptest.NewRequest(http.MethodOptions, "/scorecards", nil)
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rounds.called {
		t.Error("preflight reached the round service")
	}
}

func TestCORSAllowsConfiguredOriginOnRealRequest(t *testing.T) {
	h := newTestServerWithCORS(&stubRounds{}, []string{testOrigin})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, testOrigin)
	}
}

func TestCORSIgnoresUnknownOrigin(t *testing.T) {
	h := newTestServerWithCORS(&stubRounds{}, []string{testOrigin})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}

// Unconfigured is the default and the production posture: the middleware is
// never installed, so no response carries CORS headers at all.
func TestCORSDisabledByDefault(t *testing.T) {
	h := newTestServer(&stubRounds{})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}

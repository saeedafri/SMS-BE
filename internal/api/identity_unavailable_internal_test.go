package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/store"
)

// A credential that cannot be checked because Postgres does not answer is
// refused with 503 and Retry-After, not 401: during a Postgres restart on
// 22 Dec 2026 the API told 912 valid sends that their key was wrong.
func TestAnUncheckableCredentialIsUnavailableNotUnauthenticated(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Nothing listens on port 1: every query fails with a connection error.
	pool, err := pgxpool.New(ctx, "postgres://relay:x@127.0.0.1:1/sms?connect_timeout=1")
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()
	s := &Server{DB: pool, Hot: store.NewHotCache(time.Second)}
	reached := false
	handler := s.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusTeapot)
	}))

	cases := []struct {
		name, path, token string
	}{
		{"api key on the send route", "/v1/messages", "sk_live_" + "0123456789abcdef0123456789abcdef"},
		{"dashboard session", "/v1/campaigns", "session-token-0123456789abcdef"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reached = false
			req := httptest.NewRequest(http.MethodPost, c.path, nil)
			if c.path == "/v1/campaigns" {
				req = httptest.NewRequest(http.MethodGet, c.path, nil)
			}
			req.Header.Set("Authorization", "Bearer "+c.token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503; body %s", rec.Code, rec.Body)
			}
			if rec.Header().Get("Retry-After") == "" {
				t.Error("no Retry-After header")
			}
			if reached {
				t.Error("the handler ran without a checked credential")
			}
		})
	}

	// No token at all is still the handler's decision (401 there), not 503.
	reached = false
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/messages", nil))
	if !reached || rec.Code != http.StatusTeapot {
		t.Errorf("a request without a token = %d (reached %v), want it passed to the handler", rec.Code, reached)
	}
}

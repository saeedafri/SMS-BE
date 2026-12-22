package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// A Postgres restart cut live connections with 57P01 and the send handler
// answered 500; it must answer 503 with Retry-After, while a query that fails
// on its merits stays a 500.
func TestWriteOperationErrorDatabaseUnavailableIs503(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"admin shutdown", fmt.Errorf("store: get template: %w", &pgconn.PgError{Code: "57P01"}), http.StatusServiceUnavailable},
		{"starting up", &pgconn.PgError{Code: "57P03"}, http.StatusServiceUnavailable},
		{"connection failure", &pgconn.PgError{Code: "08006"}, http.StatusServiceUnavailable},
		{"unique violation", &pgconn.PgError{Code: "23505"}, http.StatusInternalServerError},
		{"plain error", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeOperationError(w, httptest.NewRequest(http.MethodPost, "/v1/messages", nil), c.err)
			if w.Code != c.want {
				t.Fatalf("status = %d, want %d", w.Code, c.want)
			}
			if c.want == http.StatusServiceUnavailable && w.Header().Get("Retry-After") == "" {
				t.Fatal("503 without Retry-After")
			}
		})
	}
}

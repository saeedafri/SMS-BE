package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestLoggedQueriesHidePhoneNumbersAndEmails(t *testing.T) {
	cases := map[string]string{
		"recipient=%2B919876543210&limit=50": "recipient=%2B******3210&limit=50",
		"to=9876543210":                      "to=******3210",
		"q=asha.k%40example.com&page=2":      "q=***%40example.com&page=2",
		"campaignId=7&from=2026-12-01":       "campaignId=7&from=2026-12-01",
	}
	for query, want := range cases {
		if got := maskPersonal(query); got != want {
			t.Errorf("maskPersonal(%q) = %q, want %q", query, got, want)
		}
	}
}

// The request log kept an unsubscribe or carrier-webhook token in "path" on
// stdout; only the ClickHouse copy swapped it for the route.
func TestARequestLineNeverCarriesATokenFromThePath(t *testing.T) {
	var out bytes.Buffer
	router := chi.NewRouter()
	router.Use(requestLogger(slog.New(slog.NewJSONHandler(&out, nil)), NewMetrics()))
	router.Get("/v1/public/unsubscribe/{token}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/v1/public/unsubscribe/abc123secret", nil))
	if strings.Contains(out.String(), "abc123secret") ||
		!strings.Contains(out.String(), `"path":"/v1/public/unsubscribe/{token}"`) {
		t.Fatalf("request line = %s", out.String())
	}
}

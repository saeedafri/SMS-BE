package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

// sampledRouter has the two hot routes and an ordinary one, behind a request
// logger that keeps 1 in sample successful hot lines. status and slow pick
// each response.
func sampledRouter(out *bytes.Buffer, sample int) http.Handler {
	router := chi.NewRouter()
	router.Use(requestLoggerSampled(slog.New(slog.NewJSONHandler(out, nil)), NewMetrics(), sample))
	answer := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("slow") != "" {
			time.Sleep(slowRequestThreshold + 10*time.Millisecond)
		}
		switch r.URL.Query().Get("status") {
		case "422":
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", "to is required")
		case "500":
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	}
	router.Post("/v1/messages", answer)
	router.Post("/v1/carrier-webhooks/rcs/{vendor}/{token}", answer)
	router.Get("/v1/campaigns", answer)
	return router
}

func countLines(out *bytes.Buffer, match string) int {
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line != "" && strings.Contains(line, match) {
			n++
		}
	}
	return n
}

// The default keeps a line for every request, as before: what is kept is a
// legal question (CERT-In, DPDP) before it is a performance one.
func TestByDefaultEverySuccessfulSendIsLogged(t *testing.T) {
	var out bytes.Buffer
	router := sampledRouter(&out, 1)
	for range 10 {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/messages", nil))
	}
	if got := countLines(&out, `"route":"/v1/messages"`); got != 10 {
		t.Fatalf("%d lines for 10 sends, want 10", got)
	}
}

// Sampled, successful sends and webhooks keep 1 line in N, and each kept line
// says how many it stands for.
func TestSampledHotRoutesKeepOneSuccessInN(t *testing.T) {
	var out bytes.Buffer
	router := sampledRouter(&out, 5)
	for range 20 {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/messages", nil))
		router.ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequest(http.MethodPost, "/v1/carrier-webhooks/rcs/airtel/secret", nil))
	}
	if got := countLines(&out, `"route":"/v1/messages"`); got != 4 {
		t.Fatalf("%d send lines for 20 sends at 1 in 5, want 4", got)
	}
	if got := countLines(&out, `"route":"/v1/carrier-webhooks/rcs/{vendor}/{token}"`); got != 4 {
		t.Fatalf("%d webhook lines for 20 webhooks at 1 in 5, want 4", got)
	}
	if got := countLines(&out, `"sampled_1_in":5`); got != 8 {
		t.Fatalf("%d lines carry sampled_1_in, want all 8", got)
	}
}

// Sampling never drops a refusal, a failure or a slow request, and never
// touches routes other than the two hot ones.
func TestSamplingNeverDropsErrorsSlowRequestsOrOtherRoutes(t *testing.T) {
	var out bytes.Buffer
	router := sampledRouter(&out, 1000)
	for range 7 {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/messages?status=422", nil))
		router.ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequest(http.MethodPost, "/v1/carrier-webhooks/rcs/airtel/secret?status=500", nil))
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/campaigns", nil))
	}
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/messages?slow=1", nil))
	if got := countLines(&out, `"error_code":"validation_failed"`); got != 7 {
		t.Fatalf("%d of 7 refused sends logged", got)
	}
	if got := countLines(&out, `"level":"ERROR"`); got != 7 {
		t.Fatalf("%d of 7 failed webhooks logged", got)
	}
	if got := countLines(&out, `"route":"/v1/campaigns"`); got != 7 {
		t.Fatalf("%d of 7 requests to an ordinary route logged", got)
	}
	if got := countLines(&out, `"slow":true`); got != 1 {
		t.Fatalf("the slow send was not logged:\n%s", out.String())
	}
	if strings.Contains(out.String(), `"sampled_1_in"`) {
		t.Fatalf("a line that is always kept claims to be sampled:\n%s", out.String())
	}
}

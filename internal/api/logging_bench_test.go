package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// benchSendRouter is POST /v1/messages answering 202 the way the send handler
// does, behind the request logger writing JSON to nowhere: what each API send
// costs the logger, without the send itself.
func benchSendRouter(logger func(http.Handler) http.Handler) http.Handler {
	router := chi.NewRouter()
	router.Use(logger)
	router.Post("/v1/messages", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"id":"0f8fad5b-d9cb-469f-a165-70867728950e","status":"queued","channel":"rcs"}`))
	})
	return router
}

func runBenchSend(b *testing.B, handler http.Handler) {
	b.ReportAllocs()
	request := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	request.Header.Set("User-Agent", "relay-loadtest/1.0")
	for b.Loop() {
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}
}

// BenchmarkRequestLoggerSend is the request logger as configured by default:
// every successful send logged.
func BenchmarkRequestLoggerSend(b *testing.B) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	runBenchSend(b, benchSendRouter(requestLogger(logger, NewMetrics())))
}

// BenchmarkRequestLoggerSendMetricsOnly is the floor: metrics, no log line.
func BenchmarkRequestLoggerSendMetricsOnly(b *testing.B) {
	runBenchSend(b, benchSendRouter(requestLogger(nil, NewMetrics())))
}

// BenchmarkRequestLoggerSendSampled100 is REQUEST_LOG_SUCCESS_SAMPLE=100.
func BenchmarkRequestLoggerSendSampled100(b *testing.B) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	runBenchSend(b, benchSendRouter(requestLoggerSampled(logger, NewMetrics(), 100)))
}

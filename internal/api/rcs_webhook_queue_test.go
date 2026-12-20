package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/sending"
)

// A delivery webhook used to run two ClickHouse reads of its own, one a full
// scan for carrier_ref: ~15 s a webhook on the RCS load test (20 Dec 2026).
// It now goes to the receipt log, answered once on disk, and the Settler
// resolves it from message_refs in batches. This proves the per-webhook
// carrier_ref lookup is never made on that path.
func TestAnRCSDeliveryWebhookIsLoggedNotLookedUp(t *testing.T) {
	findMessageByCarrierRef = func(context.Context, driver.Conn, string, string) (uuid.UUID, uuid.UUID, error) {
		t.Fatal("the webhook looked its message up by carrier_ref")
		return uuid.Nil, uuid.Nil, nil
	}
	t.Cleanup(func() { findMessageByCarrierRef = defaultFindMessageByCarrierRef })

	dir := t.TempDir()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	settler := sending.NewSettler(func(context.Context) (*sending.Service, error) { return nil, nil }, logger)
	receipts, _, err := sending.OpenReceiptLog(dir, settler, logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { receipts.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	s := &Server{Logger: logger, CarrierWebhookToken: "tok", Receipts: receipts, Settler: settler}
	router := chi.NewRouter()
	s.mountCarrierWebhookRoutes(router)

	post := func(body string) int {
		request := httptest.NewRequest(http.MethodPost, "/v1/carrier-webhooks/rcs/trustsignal/tok",
			strings.NewReader(body))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response.Code
	}
	if code := post(`{"webhook_type":"rcs_message","transaction_id":"TS-42","status":"delivered",
		"dlrt":"2026-12-20T10:15:03Z"}`); code != http.StatusOK {
		t.Fatalf("delivered webhook answered %d, want 200 once logged", code)
	}
	if code := post(`{"webhook_type":"rcs_message","transaction_id":"TS-42","status":"read"}`); code != http.StatusOK {
		t.Fatalf("read webhook answered %d, want 200", code)
	}

	// On disk before the answer, keyed as message_refs was written at submit.
	var logged []struct {
		Carrier string                   `json:"c"`
		Report  connector.DeliveryReport `json:"r"`
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "receipts-*.log"))
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			var entry struct {
				Carrier string                   `json:"c"`
				Report  connector.DeliveryReport `json:"r"`
			}
			if json.Unmarshal(scanner.Bytes(), &entry) == nil {
				logged = append(logged, entry)
			}
		}
		_ = file.Close()
	}
	if len(logged) != 2 {
		t.Fatalf("logged %d receipts, want both webhooks", len(logged))
	}
	first, second := logged[0], logged[1]
	if first.Carrier != "TRUSTSIGNAL" || first.Report.CarrierRef != "TS-42" || !first.Report.Delivered ||
		first.Report.Stat != "DELIVERED" || first.Report.OccurredAt.IsZero() || first.Report.MessageID != "" {
		t.Errorf("first = %+v, want TRUSTSIGNAL:TS-42 delivered, resolved later by reference", first)
	}
	if !second.Report.Read || second.Report.Stat != "READ" {
		t.Errorf("second = %+v, want the read receipt", second)
	}
}

// A disk that has stopped is answered 503, so the carrier sends the report
// again rather than it being lost.
func TestAnRCSDeliveryWebhookNotOnDiskAsksTheCarrierToRetry(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	settler := sending.NewSettler(func(context.Context) (*sending.Service, error) { return nil, nil }, logger)
	receipts, _, err := sending.OpenReceiptLog(t.TempDir(), settler, logger)
	if err != nil {
		t.Fatal(err)
	}
	// The log is never run: nothing reaches the disk.
	s := &Server{Logger: logger, CarrierWebhookToken: "tok", Receipts: receipts}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	status, queued := s.queueRCSDelivery(ctx, "jio", connector.RCSEvent{Kind: connector.RCSEventDelivery,
		CarrierRef: "m-1", Delivered: true})
	if !queued || status != http.StatusServiceUnavailable {
		t.Errorf("status %d queued %t, want 503 so the carrier retries", status, queued)
	}
	if _, queued := (&Server{Logger: logger}).queueRCSDelivery(ctx, "jio",
		connector.RCSEvent{CarrierRef: "m-1"}); queued {
		t.Error("with no settlement queue the report was not left to the synchronous path")
	}
}

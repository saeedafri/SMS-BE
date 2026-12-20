package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// The fake must speak the real adapter's language in both directions: the
// Trustsignal connector's send is accepted with a transaction id, and the
// webhooks it posts back parse as that transaction's delivery and read.
func TestTheFakeTrustsignalAnswersTheAdapterAndPostsParseableWebhooks(t *testing.T) {
	var mu sync.Mutex
	var events []connector.RCSEvent
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		event, err := connector.ParseTrustsignalWebhook(raw)
		if err != nil {
			t.Errorf("webhook %s: %v", raw, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		events = append(events, event)
		mu.Unlock()
	}))
	defer api.Close()

	fake := &trustsignal{apiKey: "k", dlrDelay: 10 * time.Millisecond, readDelay: 10 * time.Millisecond,
		readPct: 100, hook: newWebhookPoster(api.URL, 4, 0)}
	server := httptest.NewServer(fake)
	defer server.Close()
	fake.nextID.Store(1)

	adapter := &connector.TrustsignalRCS{BaseURL: server.URL, APIKey: "k"}
	receipts, err := adapter.Submit(context.Background(), []connector.Submission{
		{MessageID: "m1", Msisdn: "919800000001", CarrierTemplateID: "tpl"},
		{MessageID: "m2", Msisdn: "919800000002", CarrierTemplateID: "tpl"},
	})
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]bool{}
	for _, receipt := range receipts {
		if !receipt.Accepted || receipt.CarrierRef == "" {
			t.Fatalf("receipt = %+v, want accepted with a transaction id", receipt)
		}
		refs[receipt.CarrierRef] = true
	}
	for deadline := time.Now().Add(5 * time.Second); !fake.drained() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if !fake.drained() || fake.accepted.Load() != 2 || fake.hook.reads.Load() != 2 {
		t.Fatalf("counters = %v", fake.counters())
	}
	mu.Lock()
	defer mu.Unlock()
	delivered, read := 0, 0
	for _, e := range events {
		if !refs[e.CarrierRef] || e.Kind != connector.RCSEventDelivery || !e.Delivered {
			t.Errorf("event %+v is not a delivery of a sent message", e)
		}
		if e.Read {
			read++
		} else {
			delivered++
		}
	}
	if delivered != 2 || read != 2 {
		t.Errorf("delivered %d read %d, want 2 and 2", delivered, read)
	}
}

// A wrong key is a broken adapter, not load: refused and counted apart.
func TestTheFakeTrustsignalRefusesAWrongKey(t *testing.T) {
	fake := &trustsignal{apiKey: "right", hook: newWebhookPoster("http://127.0.0.1:1", 1, 0)}
	server := httptest.NewServer(fake)
	defer server.Close()
	adapter := &connector.TrustsignalRCS{BaseURL: server.URL, APIKey: "wrong"}
	receipts, err := adapter.Submit(context.Background(), []connector.Submission{
		{MessageID: "m1", Msisdn: "919800000001", CarrierTemplateID: "tpl"}})
	if err != nil {
		t.Fatal(err)
	}
	if receipts[0].Accepted || receipts[0].ErrorCode != "carrier_unauthorized" || fake.badRequests.Load() != 1 {
		t.Errorf("receipt %+v, bad %d", receipts[0], fake.badRequests.Load())
	}
}

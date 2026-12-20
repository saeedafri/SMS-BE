package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
)

// hookedConnector is the sandbox with a hook run inside every Submit, so a test
// can act at the one moment that matters: after the wallet hold, while the
// carrier has the message.
type hookedConnector struct {
	connector.Connector
	onSubmit func()
}

func (c hookedConnector) Submit(ctx context.Context, submissions []connector.Submission) (
	[]connector.Receipt, error) {
	c.onSubmit()
	return c.Connector.Submit(ctx, submissions)
}

// sendResult is the part of SendMessageResult these tests read.
type sendResult struct {
	ID        *string `json:"id"`
	Status    string  `json:"status"`
	CostMinor int64   `json:"costMinor"`
	ErrorCode *string `json:"errorCode"`
}

// sendWithContext is doWithHeaders with the caller's own context, so a test can
// hang up mid-request the way a client whose timeout fired does.
func (h *harness) sendWithContext(ctx context.Context, token, key string,
	body map[string]any) response {
	h.t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		h.t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(encoded)).
		WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key)
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return response{Code: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

// A client whose request times out retries with the same key, and the retry has
// to be the first send, not a second one.
//
// The coalescer runs a batch on its own context so one caller hanging up cannot
// abandon a hold taken for everyone else. Its caller was not so careful: it
// returned the moment its own context ended, before the idempotency response
// was saved. The message still went out and was charged, and the retry found
// no key and sent and charged again — on the endpoint whose contract promises
// that "a network timeout is safe to retry with the same key".
func TestARetryAfterTheCallerHungUpReplaysTheFirstSend(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	h.server.StartSendCoalescer()
	t.Cleanup(h.server.Sends.Stop)

	tenant := h.newAccount("owner")
	sender := h.approvedSender(tenant)
	template := h.wildcardTemplate(tenant, sender)
	h.fundWallet(tenant)
	before := h.walletBalance(tenant)

	// The first request's client gives up while the carrier has the message.
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	var once sync.Once
	h.server.Connector = hookedConnector{Connector: connector.NewSandbox(0),
		onSubmit: func() { once.Do(hangUp) }}

	key := "timeout-retry-" + uuid.NewString()
	payload := map[string]any{"senderId": sender, "templateId": template,
		"to": "9876500031", "body": "Your code is 1234"}
	first := h.sendWithContext(ctx, tenant.Token, key, payload)

	retry := h.sendWithContext(context.Background(), tenant.Token, key, payload)
	if retry.Code != http.StatusAccepted {
		t.Fatalf("retry = %d\n%s", retry.Code, retry.Body)
	}
	var replayed sendResult
	retry.decode(t, &replayed)
	if replayed.ID == nil || replayed.CostMinor <= 0 {
		t.Fatalf("retry was not a charged send: %s", retry.Body)
	}

	if spent := before - h.walletBalance(tenant); spent != replayed.CostMinor {
		t.Fatalf("wallet debited %d for one message costing %d: the retry sent it again",
			spent, replayed.CostMinor)
	}
	// The first caller is gone, but the outcome it would have seen is the one
	// the retry replays.
	if first.Code != http.StatusAccepted {
		t.Fatalf("first request = %d, want 202 with the outcome it stored\n%s",
			first.Code, first.Body)
	}
	var original sendResult
	first.decode(t, &original)
	if original.ID == nil || *original.ID != *replayed.ID {
		t.Fatalf("retry answered message %v, the first send was %v", replayed.ID, original.ID)
	}
}

// Two requests with one key in flight at once are one send.
//
// The lookup and the save were two statements with the send between them, so
// a second request arriving while the first was at the carrier found nothing
// and sent again.
func TestTwoConcurrentSendsWithOneKeySendOnce(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	sender := h.approvedSender(tenant)
	template := h.wildcardTemplate(tenant, sender)
	h.fundWallet(tenant)
	before := h.walletBalance(tenant)

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	h.server.Connector = hookedConnector{Connector: connector.NewSandbox(0),
		onSubmit: func() {
			once.Do(func() { close(entered) })
			<-release
		}}

	key := "concurrent-" + uuid.NewString()
	payload := map[string]any{"senderId": sender, "templateId": template,
		"to": "9876500032", "body": "Your code is 5678"}

	results := make([]response, 2)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		results[0] = h.sendWithContext(context.Background(), tenant.Token, key, payload)
	}()
	select {
	case <-entered:
	case <-time.After(20 * time.Second):
		close(release)
		t.Fatal("the first send never reached the carrier")
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		results[1] = h.sendWithContext(context.Background(), tenant.Token, key, payload)
	}()
	// Long enough for the second request to get as far as it is going to.
	time.Sleep(500 * time.Millisecond)
	close(release)
	wg.Wait()

	var ids [2]string
	var cost int64
	for i, res := range results {
		if res.Code != http.StatusAccepted {
			t.Fatalf("request %d = %d\n%s", i+1, res.Code, res.Body)
		}
		var out sendResult
		res.decode(t, &out)
		if out.ID == nil {
			t.Fatalf("request %d has no message id: %s", i+1, res.Body)
		}
		ids[i], cost = *out.ID, out.CostMinor
	}
	if ids[0] != ids[1] {
		t.Fatalf("one key sent two messages: %s and %s", ids[0], ids[1])
	}
	if spent := before - h.walletBalance(tenant); spent != cost {
		t.Fatalf("wallet debited %d for one message costing %d", spent, cost)
	}
}

// A key reused with a different body is a client bug, and replaying the first
// result would tell it a message it never sent went out.
func TestOneKeyWithADifferentBodyIsRefused(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	sender := h.approvedSender(tenant)
	template := h.wildcardTemplate(tenant, sender)
	h.fundWallet(tenant)

	key := "reused-" + uuid.NewString()
	first := h.sendWithContext(context.Background(), tenant.Token, key, map[string]any{
		"senderId": sender, "templateId": template,
		"to": "9876500033", "body": "Your code is 1111"})
	if first.Code != http.StatusAccepted {
		t.Fatalf("first = %d\n%s", first.Code, first.Body)
	}
	before := h.walletBalance(tenant)

	second := h.sendWithContext(context.Background(), tenant.Token, key, map[string]any{
		"senderId": sender, "templateId": template,
		"to": "9876500034", "body": "Your code is 2222"})
	if second.Code != http.StatusUnprocessableEntity {
		t.Fatalf("same key, different body = %d, want 422\n%s", second.Code, second.Body)
	}
	if h.walletBalance(tenant) != before {
		t.Fatal("the refused request moved money")
	}
}

// A corridor with no price is the customer's configuration gap, not our crash.
// It was answered 500 with "an unexpected error occurred" on both send paths,
// because the error was a plain string the refusal check did not know.
func TestASendWithNoRateIsAnAnswerNotAFiveHundred(t *testing.T) {
	t.Parallel()
	for _, batched := range []bool{false, true} {
		name := "unbatched"
		if batched {
			name = "coalesced"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newSendHarness(t)
			if batched {
				h.server.StartSendCoalescer()
				t.Cleanup(h.server.Sends.Stop)
			}
			tenant := h.newAccount("owner")
			h.fundWallet(tenant)
			// A country nobody publishes a price for.
			var sender string
			if err := h.admin.QueryRow(context.Background(), `
				INSERT INTO sender_ids (tenant_id, header, channel, country, status)
				VALUES ($1, 'NORATE', 'SMS', 'ZZ', 'approved') RETURNING id`,
				tenant.TenantID).Scan(&sender); err != nil {
				t.Fatalf("seed sender: %v", err)
			}

			res := h.do(http.MethodPost, "/v1/messages", tenant.Token, map[string]any{
				"senderId": sender, "to": "+15555550100", "body": "Hello"})
			if res.Code != http.StatusAccepted {
				t.Fatalf("send = %d, want 202\n%s", res.Code, res.Body)
			}
			var out sendResult
			res.decode(t, &out)
			if out.ErrorCode == nil || *out.ErrorCode != "no_rate" {
				t.Fatalf("errorCode = %v, want no_rate\n%s", out.ErrorCode, res.Body)
			}
		})
	}
}

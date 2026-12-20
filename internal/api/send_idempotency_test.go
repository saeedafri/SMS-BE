package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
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

// A keyed send still queued when its caller's wait ran out used to be sent and
// charged anyway, after the client had been told it failed; the retry then
// took the stale claim over and sent it again (review 2026-12-20, finding 1).
// Now a send withdrawn while queued is never sent, its key is given back, and
// the retry is the one real send.
func TestAKeyedSendQueuedPastTheWaitIsNotSentTwice(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	h.server.KeyedSendWait = 300 * time.Millisecond
	h.server.StartSendCoalescer()
	t.Cleanup(h.server.Sends.Stop)

	tenant := h.newAccount("owner")
	sender := h.approvedSender(tenant)
	template := h.wildcardTemplate(tenant, sender)
	h.fundWallet(tenant)

	// The first send holds the tenant's one worker at the carrier, so the
	// keyed send behind it stays queued past its wait.
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var submitted sync.Map
	h.server.Connector = recordingConnector{hookedConnector: hookedConnector{
		Connector: connector.NewSandbox(0),
		onSubmit: func() {
			once.Do(func() { close(entered); <-release })
		}}, seen: &submitted}

	blocker := make(chan response, 1)
	go func() {
		blocker <- h.sendWithContext(context.Background(), tenant.Token, "blocker-"+uuid.NewString(),
			map[string]any{"senderId": sender, "templateId": template,
				"to": "9876500041", "body": "Your code is 1000"})
	}()
	select {
	case <-entered:
	case <-time.After(20 * time.Second):
		close(release)
		t.Fatal("the blocking send never reached the carrier")
	}
	before := h.walletBalance(tenant)

	key := "queued-past-wait-" + uuid.NewString()
	payload := map[string]any{"senderId": sender, "templateId": template,
		"to": "9876500042", "body": "Your code is 4242"}
	first := h.sendWithContext(context.Background(), tenant.Token, key, payload)
	if first.Code != http.StatusTooManyRequests {
		close(release)
		t.Fatalf("first = %d, want 429 (withdrawn, nothing sent)\n%s", first.Code, first.Body)
	}
	close(release)
	<-blocker
	// Long enough for the worker to reach the withdrawn send and skip it.
	time.Sleep(300 * time.Millisecond)
	if spent := before - h.walletBalance(tenant); spent != 0 {
		t.Fatalf("a withdrawn send moved %d of the wallet", spent)
	}

	retry := h.sendWithContext(context.Background(), tenant.Token, key, payload)
	if retry.Code != http.StatusAccepted {
		t.Fatalf("retry = %d, want 202: the key should have been given back\n%s", retry.Code, retry.Body)
	}
	var out sendResult
	retry.decode(t, &out)
	if spent := before - h.walletBalance(tenant); spent != out.CostMinor {
		t.Fatalf("wallet debited %d for one message costing %d", spent, out.CostMinor)
	}
	count := 0
	submitted.Range(func(k, v any) bool {
		if strings.HasSuffix(k.(string), "9876500042") {
			count += v.(int)
		}
		return true
	})
	if count != 1 {
		t.Fatalf("the recipient was submitted %d times, want 1", count)
	}
}

// recordingConnector notes every recipient handed to the carrier.
type recordingConnector struct {
	hookedConnector
	seen *sync.Map
}

func (c recordingConnector) Submit(ctx context.Context, submissions []connector.Submission) (
	[]connector.Receipt, error) {
	for _, s := range submissions {
		n, _ := c.seen.LoadOrStore(s.Msisdn, 0)
		c.seen.Store(s.Msisdn, n.(int)+1)
	}
	return c.hookedConnector.Submit(ctx, submissions)
}

// The batch stores a keyed send's answer on the key itself, so the retry of a
// send whose handler never got to store it replays instead of sending again.
func TestTheBatchStoresAKeyedSendsAnswerOnItsKey(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	identity := store.Identity{TenantID: tenant.TenantID}
	ctx := context.Background()
	key, gone := "batch-stored-"+uuid.NewString(), "never-sent-"+uuid.NewString()
	for _, k := range []string{key, gone} {
		claim, _, err := store.ClaimIdempotencyKey(ctx, h.server.DB, identity,
			"messages.send", k, "hash", time.Minute)
		if err != nil || claim != store.IdempotencyClaimed {
			t.Fatalf("claim %s = %v, %v", k, claim, err)
		}
	}
	id := uuid.New()
	if err := h.server.CompleteKeyedSends(ctx, tenant.TenantID, []sending.KeyedOutcome{{
		IdempotencyRef: sending.IdempotencyRef{Scope: "messages.send", Key: key},
		Result: sending.SendResult{MessageID: id, Status: "queued", CostMinor: 12,
			Currency: "INR", Segments: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := h.server.ReleaseKeyedSends(ctx, tenant.TenantID,
		[]sending.IdempotencyRef{{Scope: "messages.send", Key: gone}}); err != nil {
		t.Fatal(err)
	}

	claim, stored, err := store.ClaimIdempotencyKey(ctx, h.server.DB, identity,
		"messages.send", key, "hash", time.Minute)
	if err != nil || claim != store.IdempotencyReplay {
		t.Fatalf("retry = %v, %v; want a replay", claim, err)
	}
	var replay sendResult
	if err := json.Unmarshal(stored, &replay); err != nil || replay.ID == nil ||
		*replay.ID != id.String() || replay.CostMinor != 12 || replay.Status != "queued" {
		t.Fatalf("replayed %s, %v", stored, err)
	}
	claim, _, err = store.ClaimIdempotencyKey(ctx, h.server.DB, identity,
		"messages.send", gone, "hash", time.Minute)
	if err != nil || claim != store.IdempotencyClaimed {
		t.Fatalf("a released key = %v, %v; want it claimable again", claim, err)
	}
}

// A test key's simulated answer is never replayed to a live send with the
// same key and body (review 2026-12-20, finding 3): the live send is real.
func TestALiveKeyNeverReplaysATestKeysAnswer(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	sender := h.approvedSender(tenant)
	template := h.wildcardTemplate(tenant, sender)
	h.fundWallet(tenant)
	testKey := h.apiKey(tenant, []string{"send:sms"})
	liveKey := h.liveAPIKey(tenant, []string{"send:sms"})

	key := "order-" + uuid.NewString()
	payload := map[string]any{"senderId": sender, "templateId": template,
		"to": "9876500051", "body": "Your order has shipped"}
	simulated := h.sendWithContext(context.Background(), testKey, key, payload)
	if simulated.Code != http.StatusAccepted {
		t.Fatalf("test send = %d\n%s", simulated.Code, simulated.Body)
	}
	var first sendResult
	simulated.decode(t, &first)

	before := h.walletBalance(tenant)
	live := h.sendWithContext(context.Background(), liveKey, key, payload)
	if live.Code != http.StatusAccepted {
		t.Fatalf("live send = %d\n%s", live.Code, live.Body)
	}
	var second sendResult
	live.decode(t, &second)
	if second.ID == nil || (first.ID != nil && *first.ID == *second.ID) {
		t.Fatalf("the live send replayed the test key's answer: %s", live.Body)
	}
	if second.CostMinor <= 0 || before-h.walletBalance(tenant) != second.CostMinor {
		t.Fatalf("the live send was not a real, charged send: %s", live.Body)
	}
}

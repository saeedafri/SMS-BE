package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
	"github.com/saeedafri/sms-be/internal/webhook"
)

// emitWebhookEvent delivers one event to every active endpoint subscribed to it
// and records each attempt in the event log.
//
// Delivery is best-effort and never fails the action that produced it: an
// inbound message that arrived is a fact, and a customer's endpoint being down
// must not turn it into a 500 for the carrier that delivered it. Every attempt
// is recorded either way, so a customer debugging a missed event can see that
// we tried and what came back.
//
// Endpoints that did not subscribe to this event are skipped rather than sent
// everything — a subscription list nothing honours is a setting that lies.
func (s *Server) emitWebhookEvent(ctx context.Context, identity store.Identity,
	eventType string, data any) {

	subscribed, ok := s.subscribedWebhooks(ctx, identity, eventType)
	if !ok || len(subscribed) == 0 {
		return
	}
	s.emitToWebhooks(ctx, identity, eventType, data, subscribed)
}

// subscribedWebhooks are the tenant's enabled endpoints for eventType. ok is
// false when they could not be read, which has been logged.
func (s *Server) subscribedWebhooks(ctx context.Context, identity store.Identity,
	eventType string) (subscribed []store.WebhookEndpoint, ok bool) {

	hooks, err := s.webhookEndpoints(ctx, identity)
	if err != nil {
		s.Logger.Warn("webhook fan-out skipped — endpoints unreadable",
			"event", eventType, "error", err)
		return nil, false
	}
	// "enabled"/"disabled" are the stored values — there is no "active".
	// Comparing against the wrong word skipped every endpoint and the
	// fan-out silently delivered nothing.
	for _, hook := range hooks {
		if hook.Status == "enabled" && oneOf(eventType, hook.SubscribedEvents) {
			subscribed = append(subscribed, hook)
		}
	}
	return subscribed, true
}

// emitToWebhooks encodes the event once and delivers it to each subscribed
// endpoint. Most settled messages go to a tenant with no endpoint for them, so
// callers check subscribedWebhooks first: encoding their payload anyway was 5%
// of everything the API allocated under load.
func (s *Server) emitToWebhooks(ctx context.Context, identity store.Identity,
	eventType string, data any, subscribed []store.WebhookEndpoint) {

	// { id, type, createdAt, data } is the documented shape; "event" stays
	// beside "type" for endpoints written against the older body.
	payload, err := json.Marshal(map[string]any{"id": uuid.New(), "type": eventType,
		"createdAt": s.now().UTC(), "event": eventType, "data": data})
	if err != nil {
		s.Logger.Error("webhook payload could not be encoded",
			"event", eventType, "error", err)
		return
	}

	for _, hook := range subscribed {
		recorded, err := s.deliverWebhook(ctx, identity, hook, eventType, payload, 1)
		if err != nil {
			s.Logger.Warn("webhook delivery not recorded",
				"event", eventType, "endpoint", hook.ID, "error", err)
			continue
		}
		if recorded.Outcome == "failed" && hook.SealedSecret != nil {
			at := s.now().Add(s.webhookRetryDelays()[0])
			if err := store.ScheduleWebhookRetry(ctx, s.DB, identity, hook.ID,
				eventType, payload, 2, at); err != nil {
				s.Logger.Error("webhook retry not scheduled — this event will not be retried",
					"event", eventType, "endpoint", hook.ID, "error", err)
			}
		}
	}
}

// defaultWebhookRetryDelays space the retries after a failed first attempt.
var defaultWebhookRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

func (s *Server) webhookRetryDelays() []time.Duration {
	if s.WebhookRetryDelays != nil {
		return s.WebhookRetryDelays
	}
	return defaultWebhookRetryDelays
}

// webhookRetryLease is how long a claimed retry is held before another sweep
// may take it again: comfortably longer than one delivery's 30s timeout.
const webhookRetryLease = 2 * time.Minute

// RetryDueWebhooks makes every retry whose time has come, recording each
// attempt in the delivery log. Retries live in webhook_retries rather than in
// memory, so one owed when the process restarts is made by the next process.
//
// Attempt n (n >= 2) is due delays[n-2] after the attempt before it; a retry
// that fails its last scheduled attempt is marked abandoned, not left pending.
func (s *Server) RetryDueWebhooks(ctx context.Context) error {
	if s.OperatorDB == nil {
		return nil
	}
	now := s.now()
	due, err := store.DueWebhookRetries(ctx, s.OperatorDB, now, 100)
	if err != nil {
		return err
	}
	delays := s.webhookRetryDelays()
	var failures []error
	for _, retry := range due {
		identity := store.Identity{TenantID: retry.TenantID}
		claimed, err := store.ClaimWebhookRetry(ctx, s.DB, identity, retry, now,
			now.Add(webhookRetryLease))
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !claimed {
			continue
		}
		if err := s.attemptWebhookRetry(ctx, identity, retry, delays); err != nil {
			failures = append(failures, fmt.Errorf("webhook retry %s: %w", retry.ID, err))
		}
	}
	return errors.Join(failures...)
}

func (s *Server) attemptWebhookRetry(ctx context.Context, identity store.Identity,
	retry store.WebhookRetry, delays []time.Duration) error {

	hooks, err := store.ListWebhooks(ctx, s.DB, identity, nil)
	if err != nil {
		return err
	}
	var hook *store.WebhookEndpoint
	for i := range hooks {
		if hooks[i].ID == retry.EndpointID {
			hook = &hooks[i]
		}
	}
	// Disabled since the event fired: the customer turned it off, so stop.
	if hook == nil || hook.Status != "enabled" {
		return store.SettleWebhookRetry(ctx, s.DB, identity, retry.ID, "abandoned")
	}

	attemptCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	recorded, err := s.deliverWebhook(attemptCtx, identity, *hook, retry.EventType,
		retry.Payload, retry.Attempt)
	cancel()
	if err == nil && recorded.Outcome == "succeeded" {
		return store.SettleWebhookRetry(ctx, s.DB, identity, retry.ID, "succeeded")
	}
	next := retry.Attempt - 1
	if next >= len(delays) {
		return store.SettleWebhookRetry(ctx, s.DB, identity, retry.ID, "abandoned")
	}
	return store.RescheduleWebhookRetry(ctx, s.DB, identity, retry.ID,
		retry.Attempt+1, s.now().Add(delays[next]))
}

// missingSecretNote is what the delivery log says for an endpoint whose secret
// was never stored.
const missingSecretNote = "Not sent: this endpoint was created before signing secrets were stored, " +
	"so its events cannot be signed with the secret you were shown. Recreate the endpoint."

// deliverWebhook signs payload with the endpoint's own secret, posts it, and
// records the attempt. An endpoint with no stored secret is recorded as failed
// and not contacted: signing with anything else produces a signature the
// customer cannot verify.
func (s *Server) deliverWebhook(ctx context.Context, identity store.Identity,
	hook store.WebhookEndpoint, eventType string, payload []byte, attempt int) (store.WebhookDelivery, error) {

	var delivery webhook.Result
	secret := ""
	if hook.SealedSecret != nil {
		var err error
		if secret, err = s.Secrets.Decrypt(*hook.SealedSecret); err != nil {
			s.Logger.Error("webhook secret unreadable", "endpoint", hook.ID, "error", err)
			secret = ""
		}
	}
	if secret == "" {
		note := missingSecretNote
		delivery = webhook.Result{Outcome: "failed", ResponseSnippet: &note, Payload: payload}
	} else if body, headers, note := s.vendorRequest(ctx, identity, hook, payload); note != "" {
		delivery = webhook.Result{Outcome: "failed", ResponseSnippet: &note, Payload: payload}
	} else {
		// The stored and logged payload stays Relay's own, so a resend or a
		// retry transforms it afresh; only what goes over the wire is the
		// vendor's shape.
		delivery = webhook.DeliverWith(ctx, hook.URL, eventType, body, secret, headers)
		delivery.Payload = payload
	}
	return store.RecordWebhookEvent(ctx, s.DB, identity, store.WebhookDelivery{
		EndpointID: hook.ID, EventType: eventType, Attempt: attempt,
		Outcome: delivery.Outcome, HTTPStatus: delivery.HTTPStatus,
		ResponseSnippet: delivery.ResponseSnippet, Payload: payload,
	})
}

// MessageSettled tells the tenant's webhooks a message reached a final state.
// Runs off the settle path: a slow customer endpoint must not hold receipts up.
func (s *Server) MessageSettled(_ context.Context, identity store.Identity, record store.MessageRecord) {
	// SHADOW PUBLISH (multi-node cutover, off by default). Before the webhook
	// work so it sees every settled message, including those whose tenant has
	// no endpoints; it never blocks.
	if s.ShadowSettled != nil {
		s.ShadowSettled(identity, record)
	}
	event := "message.failed"
	if record.Status == "delivered" {
		event = "message.delivered"
	}
	deliver := func(ctx context.Context) {
		// Endpoints first: the payload map and failures.Resolve ran for every
		// settled message, webhook or not, 2.0% of API CPU at 21k msg/s with
		// no webhook configured (code-fixes.md #9). Same endpoints, same
		// payload when there is one.
		subscribed, ok := s.subscribedWebhooks(ctx, identity, event)
		if !ok || len(subscribed) == 0 {
			return
		}
		data := settledWebhookData(record)
		// The same object the message log returns for this message, so a
		// handler can branch on layer and retryable without a second call.
		if event == "message.failed" {
			data["failure"] = messageFailure(s.failureRules(ctx), record)
		}
		s.emitToWebhooks(ctx, identity, event, data, subscribed)
	}
	pool := s.webhooks
	if pool == nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			deliver(ctx)
		}()
		return
	}
	select {
	case pool.jobs <- deliver:
	default:
		// Every worker busy and the queue full: a customer's endpoint is slow
		// and the receipts behind it must not wait for it. Parked as a retry,
		// which the retry worker delivers in a minute.
		go s.parkWebhook(identity, event, settledWebhookData(record))
	}
}

// settledWebhookData is a message.delivered / message.failed event's data.
func settledWebhookData(record store.MessageRecord) map[string]any {
	return map[string]any{
		"messageId": record.ID, "status": record.Status, "channel": record.Channel,
		"msisdn": record.Msisdn, "segments": record.Segments,
		"costMinor": record.CostMinor, "currency": record.Currency,
		"errorCode": record.ErrorCode, "errorClass": record.ErrorClass,
		"deliveredAt": record.DeliveredAt, "updatedAt": record.UpdatedAt,
	}
}

// webhookPool delivers message webhooks on a fixed number of workers, and
// keeps each tenant's endpoints in memory.
//
// One goroutine and one endpoint query per settled message was fine at a few a
// second. At thousands a second it is thousands of Postgres queries and, the
// moment one customer's endpoint slows down, an unbounded pile of goroutines
// each holding a thirty-second request open.
type webhookPool struct {
	jobs chan func(context.Context)

	mu        sync.Mutex
	endpoints map[uuid.UUID]cachedEndpoints
}

type cachedEndpoints struct {
	hooks []store.WebhookEndpoint
	read  time.Time
}

// webhookEndpointsFor is how long a tenant's endpoint list is reused. Every
// change made through this API forgets it at once; the expiry only bounds an
// edit made some other way.
const webhookEndpointsFor = time.Minute

// StartWebhookWorkers delivers message webhooks on workers goroutines.
func (s *Server) StartWebhookWorkers(workers int) {
	pool := &webhookPool{jobs: make(chan func(context.Context), 20_000),
		endpoints: map[uuid.UUID]cachedEndpoints{}}
	for range workers {
		go func() {
			for job := range pool.jobs {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				job(ctx)
				cancel()
			}
		}()
	}
	s.webhooks = pool
}

func (s *Server) webhookEndpoints(ctx context.Context, identity store.Identity) ([]store.WebhookEndpoint, error) {
	pool := s.webhooks
	if pool == nil {
		return store.ListWebhooks(ctx, s.DB, identity, nil)
	}
	pool.mu.Lock()
	cached, ok := pool.endpoints[identity.TenantID]
	pool.mu.Unlock()
	if ok && time.Since(cached.read) < webhookEndpointsFor {
		return cached.hooks, nil
	}
	hooks, err := store.ListWebhooks(ctx, s.DB, identity, nil)
	if err != nil {
		return nil, err
	}
	pool.mu.Lock()
	pool.endpoints[identity.TenantID] = cachedEndpoints{hooks: hooks, read: time.Now()}
	pool.mu.Unlock()
	return hooks, nil
}

// forgetWebhooks drops a tenant's cached endpoints after they changed.
func (s *Server) forgetWebhooks(tenantID uuid.UUID) {
	if pool := s.webhooks; pool != nil {
		pool.mu.Lock()
		delete(pool.endpoints, tenantID)
		pool.mu.Unlock()
	}
}

// parkWebhook records an event the workers had no room for as a retry on each
// endpoint that wants it, so it is delivered late rather than not at all.
func (s *Server) parkWebhook(identity store.Identity, event string, data map[string]any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	hooks, err := s.webhookEndpoints(ctx, identity)
	if err != nil {
		s.Logger.Error("webhook event lost — endpoints unreadable", "event", event, "error", err)
		return
	}
	payload, err := json.Marshal(map[string]any{"id": uuid.New(), "type": event,
		"createdAt": s.now().UTC(), "event": event, "data": data})
	if err != nil {
		return
	}
	for _, hook := range hooks {
		if hook.Status != "enabled" || !oneOf(event, hook.SubscribedEvents) || hook.SealedSecret == nil {
			continue
		}
		if err := store.ScheduleWebhookRetry(ctx, s.DB, identity, hook.ID, event, payload, 1,
			s.now().Add(time.Minute)); err != nil {
			s.Logger.Error("webhook event lost — could not be parked", "event", event,
				"endpoint", hook.ID, "error", err)
		}
	}
}

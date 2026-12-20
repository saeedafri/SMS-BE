package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5/middleware"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"

	gen "github.com/saeedafri/sms-be/internal/gen/api"
)

// ListMessages is the logs explorer. It reads ClickHouse, not Postgres: at the
// target volume these rows are ~30 bytes each there and ~900 in Postgres.
func (s *Server) ListMessages(ctx context.Context, request gen.ListMessagesRequestObject) (gen.ListMessagesResponseObject, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return nil, errUnauthenticated
	}

	// Enum query parameters are validated explicitly. The generated binder
	// checks TYPES but not enum membership on query params, so an unknown
	// value like ?status=nonsense used to fall through and return the
	// UNFILTERED list with a 200 — a typo in a filter silently answering a
	// different question than the one asked.
	filter := store.MessageFilter{Limit: 50}
	if request.Params.Status != nil {
		if !request.Params.Status.Valid() {
			return nil, fmt.Errorf("%w: %q is not a valid message status",
				errInvalidFilter, string(*request.Params.Status))
		}
		filter.Statuses = contractStatusToStates(string(*request.Params.Status))
	}
	if request.Params.Channel != nil {
		if !request.Params.Channel.Valid() {
			return nil, fmt.Errorf("%w: %q is not a valid channel",
				errInvalidFilter, string(*request.Params.Channel))
		}
		filter.Channel = string(*request.Params.Channel)
	}
	if request.Params.ErrorClass != nil {
		if !request.Params.ErrorClass.Valid() {
			return nil, fmt.Errorf("%w: %q is not a valid error class",
				errInvalidFilter, string(*request.Params.ErrorClass))
		}
		filter.ErrorClass = string(*request.Params.ErrorClass)
	}
	if request.Params.CampaignId != nil {
		filter.CampaignID = request.Params.CampaignId
	}
	if request.Params.JourneyId != nil {
		filter.JourneyID = request.Params.JourneyId
	}
	if request.Params.Layer != nil && !request.Params.Layer.Valid() {
		return nil, fmt.Errorf("%w: %q is not a valid failure layer",
			errInvalidFilter, string(*request.Params.Layer))
	}
	page, ok := pageNumber(request.Params.Page)
	if !ok {
		return gen.ListMessages422JSONResponse(
			errorBody(codeValidation, pageTooLow)), nil
	}
	filter.Page = page
	limit, limitOK := pageSize(request.Params.Limit)
	if !limitOK {
		return gen.ListMessages422JSONResponse(
			errorBody(codeValidation, limitOutOfRange)), nil
	}
	filter.Limit = limit

	// Message logs need ClickHouse. Saying so plainly beats returning an empty
	// page that reads as "you have never sent anything".
	//
	// Checked AFTER the request is validated: a caller that asked for
	// limit=201 made a mistake it can fix, and telling it the log store is
	// unreachable instead sends it to look at our infrastructure for its own
	// typo. Validate the request, then do the work.
	if _, err := s.clickhouse(ctx); err != nil {
		return nil, err
	}
	// The layer filter is answered by the dictionary, which lives outside the
	// warehouse: it becomes the list of this tenant's failures whose answer
	// lies in that layer.
	if request.Params.Layer != nil {
		questions, err := s.failureQuestions(ctx, identity, *request.Params.Layer)
		if err != nil {
			return nil, s.clickhouseFailed(err)
		}
		filter.Failures = &questions
	}

	result, err := s.messagePage(ctx, identity, filter)
	if err != nil {
		return nil, err
	}
	return gen.ListMessages200JSONResponse(result), nil
}

// messagePage renders a filtered page of message logs. Shared with the campaign
// detail view so one message can never be described two different ways.
func (s *Server) messagePage(ctx context.Context, identity store.Identity,
	filter store.MessageFilter) (gen.MessageLogPage, error) {

	clickhouse, err := s.clickhouse(ctx)
	if err != nil {
		return gen.MessageLogPage{}, err
	}
	records, total, err := store.QueryMessages(ctx, clickhouse, identity.TenantID, filter)
	if err != nil {
		return gen.MessageLogPage{}, s.clickhouseFailed(err)
	}

	rules := s.failureRules(ctx)
	events, err := s.emailEventsFor(ctx, identity.TenantID, records)
	if err != nil {
		return gen.MessageLogPage{}, s.clickhouseFailed(err)
	}
	entries := make([]gen.MessageLogEntry, 0, len(records))
	for _, record := range records {
		entry := withFailure(messageLogEntry(record), rules, record)
		if carriedChannel(record) == "EMAIL" {
			entry.EmailEvents = emailEventsOut(events[record.ID])
		}
		entries = append(entries, entry)
	}

	result := gen.MessageLogPage{Messages: entries, Total: int(total)}
	return result, nil
}

// contractStatusToStates maps a contract filter value back to every internal
// state it covers.
//
// The mapping is one-to-MANY, because ContractStatus collapses many-to-one on
// the way out. Returning a single state made four filters under-inclusive and
// three of them useless: an unmapped value returned "", the store read that as
// no filter at all, and ?status=rejected answered with the entire log under a
// pager that confidently reported its size. It hid well, because the log is
// newest-first and the newest rows happened to be refusals, so page one looked
// filtered.
//
// The rule this now keeps: a filter either narrows or matches nothing. It never
// widens to everything. A nil result means "no filter"; an empty non-nil result
// means "this value covers no internal state", which is an empty page rather
// than the collection.
func contractStatusToStates(status string) []string {
	switch status {
	case "queued":
		return []string{string(messaging.StateQueued), string(messaging.StateSubmitting)}
	case "sent":
		return []string{string(messaging.StateSubmitted), string(messaging.StateAccepted)}
	case "delivered":
		return []string{string(messaging.StateDelivered)}
	case "failed":
		return []string{
			string(messaging.StateUndelivered),
			string(messaging.StateCarrierRejected),
			string(messaging.StateExpired),
		}
	case "rejected":
		return []string{string(messaging.StateRejected)}
	// read is declared and carried by no row: read receipts are not built, so a
	// DeliveryReport has nowhere to put one. It matches nothing, which is an
	// empty page rather than a filter that silently does not apply. (cancelled
	// was the other one, and is no longer a MessageStatus member at all.)
	case "read":
		return []string{}
	default:
		return []string{}
	}
}

// sendScopeFor maps a sender's channel to the scope an API key must carry.
//
// The vocabulary is the frontend's registry verbatim (send:sms, send:rcs and
// so on), for the same reason ListApiScopes uses it: a scope string is part of
// the public API surface that customers paste into their own code, and two
// vocabularies is how a key created in the dashboard fails against the API.
func sendScopeFor(channel string) string {
	return "send:" + strings.ToLower(channel)
}

// SendMessage sends one message, now.
//
// The gap this closes: /v1/messages was read-only, so the only way to send
// anything through this platform was to build a campaign in the dashboard. A
// CPaaS whose customers cannot send one message from their own code is missing
// the product. The API keys were the other half of it — mintable since the
// dashboard shipped and wired to nothing, so every sk_live_ key a customer
// pasted into their code authenticated exactly nothing.
//
// Every rule a campaign send passes, this passes: same Service.Send, same gate,
// same hold on the wallet, same message row in the log. That is deliberate and
// it is the whole reason the data plane was never an HTTP handler — a send API
// that relaxed one check is how a suppressed contact eventually gets messaged.
func (s *Server) SendMessage(ctx context.Context, request gen.SendMessageRequestObject) (
	gen.SendMessageResponseObject, error) {

	identity, ok := identityFrom(ctx)
	if !ok {
		return gen.SendMessage401JSONResponse(errorBody(codeUnauthenticated,
			"Send an API key as a bearer token, or sign in.")), nil
	}
	if request.Body == nil {
		return gen.SendMessage422JSONResponse(errorBody(codeValidation,
			"A JSON body with senderId, to and body is required.")), nil
	}
	// Idempotency is a money control on this endpoint, not a convenience.
	//
	// A client whose OTP submit times out will retry, and without this the
	// retry is a second message and a second charge with nothing tying the two
	// together. Claimed before anything else observable happens, so a replay
	// costs one round trip and touches neither the wallet nor the carrier.
	//
	// CLAIMED, not looked up. This used to read the key here and save the
	// response at the end, with the send in between, and both ends leaked: two
	// requests with one key in flight together both missed the read, and a
	// request whose caller hung up returned before the save while the coalescer
	// finished its send. Either way the retry sent and charged again.
	idempotencyKey := ""
	if request.Params.IdempotencyKey != nil {
		idempotencyKey = strings.TrimSpace(*request.Params.IdempotencyKey)
	}
	keepClaim := func() {}
	if idempotencyKey != "" {
		answer, err := s.claimSendKey(ctx, identity, idempotencyKey, sendRequestHash(request.Body))
		if err != nil || answer != nil {
			return answer, err
		}
		// From here the request owns the key, and it must leave an outcome on
		// it or give it back — whether or not its caller is still listening.
		// Detached from the caller's context so a client timeout cannot stop
		// it between the send and the save: a send whose outcome is never
		// stored is exactly the one its retry sends again.
		ctx = context.WithoutCancel(ctx)
		// Counted, so a graceful shutdown waits for it to store its outcome
		// before the coalescer, the journal and the pool go away. A deploy
		// used to return from main with keyed handlers between "answered" and
		// "stored", leaving claims without outcomes that the client's retry
		// took over five minutes later and sent again (review 2026-12-20,
		// finding 4).
		s.keyedSends.Add(1)
		defer s.keyedSends.Add(-1)
		outcomeStored := false
		defer func() {
			if outcomeStored {
				return
			}
			if err := store.ReleaseIdempotencyKey(ctx, s.DB, identity,
				sendKeyScope(ctx), idempotencyKey); err != nil {
				s.Logger.Warn("idempotency key not released", "request_id",
					middleware.GetReqID(ctx), "tenant_id", identity.TenantID.String(), "error", err)
			}
		}()
		// Set on the way out once the outcome is stored, or once the send's
		// outcome is unknown and the claim must stand until it goes stale.
		keepClaim = func() { outcomeStored = true }
	}

	to := strings.TrimSpace(request.Body.To)
	body := strings.TrimSpace(request.Body.Body)
	if to == "" || body == "" {
		return gen.SendMessage422JSONResponse(errorBody(codeValidation,
			"Both to and body must be present and non-empty.")), nil
	}

	// The sender is read before the scope check because the scope depends on
	// the channel, and a key must not learn which sender ids exist by watching
	// 403 turn into 404.
	//
	// Read through the same cache the send path uses, because it is the same
	// question about the same row a few microseconds apart. Reading it twice
	// uncached made this the last per-message Postgres round trip left on the
	// hot path once the rest of the pipeline was batched. Approve, reject, edit
	// and delete all drop the entry, so the answer here is never staler than
	// the send that follows it.
	sender, err := store.CachedSenderID(ctx, s.DB, s.Hot, identity, request.Body.SenderId)
	if errors.Is(err, store.ErrNotFound) {
		return gen.SendMessage422JSONResponse(errorBody(codeValidation,
			"No such sender id on this account.")), nil
	}
	if err != nil {
		return nil, err
	}

	// Scopes apply to API keys only. A dashboard session is authorised by role,
	// and treating a session as "a key with every scope" would silently grant
	// send rights the key model exists to limit.
	if scopes, isKey := scopesFrom(ctx); isKey {
		if !oneOf(sendScopeFor(sender.Channel), scopes) {
			return gen.SendMessage403JSONResponse(errorBody(codeForbidden,
				fmt.Sprintf("This API key does not carry the %s scope.",
					sendScopeFor(sender.Channel)))), nil
		}
	}

	if !s.allowSend(ctx, identity.TenantID, keyEnvironment(ctx)) {
		return gen.SendMessage429JSONResponse(errorBody("rate_limited",
			"Too many sends. See GET /v1/developer/rate-limit for this "+
				"environment's budget, and retry in a moment.")), nil
	}

	// The daily volume ceiling. Answered with the SAME 429 the send-rate budget
	// above uses, and deliberately without naming a number or pointing at a
	// budget page: this ceiling is ours to set and not the customer's to read,
	// and a message sending them to GET /v1/developer/rate-limit would show
	// them a budget they have not exceeded.
	allowance, admitted := s.admitUnderSendCap(ctx, identity)
	if !admitted {
		return gen.SendMessage429JSONResponse(errorBody("rate_limited",
			"Too many sends right now. Retry in a moment.")), nil
	}

	service := s.sendingService(ctx)
	if service == nil {
		return gen.SendMessage422JSONResponse(errorBody(codeValidation,
			"Sending is not available on this deployment.")), nil
	}

	// Variables matter on RCS and are inert elsewhere: the carrier holds the
	// approved template and renders it from these, so a body without them
	// reaches the handset with empty slots.
	variables := map[string]string{}
	if request.Body.Variables != nil {
		variables = *request.Body.Variables
	}

	sendCtx := ctx
	var keyRef *sending.IdempotencyRef
	if idempotencyKey != "" {
		// Bounded, because nobody is waiting on it any more if the caller
		// left. Past this a send still queued is withdrawn and never goes out;
		// one a batch has taken is waited for, because it may already be on
		// the wire (sending.ErrSendAbandoned, review 2026-12-20 finding 1).
		var cancel context.CancelFunc
		sendCtx, cancel = context.WithTimeout(ctx, s.keyedSendWait())
		defer cancel()
		// The batch stores the answer on the key too, so a send that went out
		// is answered on retry even if this request never gets to.
		keyRef = &sending.IdempotencyRef{Scope: sendKeyScope(ctx), Key: idempotencyKey}
	}
	result, err := service.Send(sendCtx, identity, sending.SendRequest{
		SenderID: request.Body.SenderId, TemplateID: request.Body.TemplateId,
		Msisdn: to, Body: body, Variables: variables,
		TestMode:    keyEnvironment(ctx) == "test",
		Idempotency: keyRef,
	})
	// Send returns a populated result AND the gate's error when it declines,
	// because a refused send is still a recorded message with a reason. Only a
	// failure of the send path itself is a 500 — a refusal is an answer.
	if err != nil && !messaging.IsRefusal(err) {
		// Withdrawn while queued: nothing was held or sent, so the key is
		// given back (on the way out) and the retry is a real attempt.
		if errors.Is(err, sending.ErrSendAbandoned) {
			return gen.SendMessage429JSONResponse(errorBody("rate_limited",
				"Sending is backed up and this message was not sent. "+
					"Retry in a moment; the same Idempotency-Key is safe to reuse.")), nil
		}
		// Taken by a batch with no outcome back: it may have gone out, so the
		// key stays claimed. A retry waits, and the batch stores the outcome
		// on the key once it has one. Any other failure gives the key back.
		if idempotencyKey != "" && (errors.Is(err, sending.ErrOutcomeUnknown) || sendCtx.Err() != nil) {
			keepClaim()
		}
		return nil, err
	}

	// The HTTP status is 202 either way, so a refused or carrier-rejected send
	// would look like success in the request log. Said explicitly instead.
	if result.Status == "rejected" || result.Status == "failed" {
		s.Logger.Warn("message not sent", "request_id", middleware.GetReqID(ctx),
			"tenant_id", identity.TenantID.String(), "message_id", result.MessageID.String(),
			"status", result.Status, "failure_code", result.FailureCode,
			"sender_id", request.Body.SenderId.String())
	}

	s.recordSendUnderCap(ctx, identity, allowance, result.Status)

	// 202 whatever the verdict, including a rejection. The request was
	// well-formed and the outcome is in the body — a caller integrating against
	// this needs the message id and the reason far more than it needs a status
	// code that collapses "we refused it" and "you sent us nonsense" into one.
	out := sendResultBody(result)
	// The outcome goes on the claim, for every later request with the key.
	// Not stored, the claim is released on the way out and a retry sends.
	if idempotencyKey != "" {
		encoded, err := json.Marshal(out)
		if err != nil {
			return nil, err
		}
		if err := store.CompleteIdempotencyKey(ctx, s.DB, identity,
			sendKeyScope(ctx), idempotencyKey, encoded); err != nil {
			return nil, err
		}
		keepClaim()
	}
	return gen.SendMessage202JSONResponse(out), nil
}

// WaitKeyedSends waits up to timeout for the keyed sends in flight to store
// their outcomes, and returns how many were still running when it gave up.
// Called at shutdown after the coalescer has answered everything it held.
func (s *Server) WaitKeyedSends(timeout time.Duration) int64 {
	deadline := time.Now().Add(timeout)
	for {
		running := s.keyedSends.Load()
		if running <= 0 || !time.Now().Before(deadline) {
			return max(running, 0)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// keyedSendWait is KeyedSendWait or its default.
func (s *Server) keyedSendWait() time.Duration {
	if s.KeyedSendWait > 0 {
		return s.KeyedSendWait
	}
	return idempotentSendWait
}

// sendKeyScope is the idempotency scope of POST /v1/messages in the caller's
// environment: a test key's keys live apart from live ones.
//
// They shared one scope, and since test-key sends are simulated, a customer
// who integrated with sk_test_ and kept deriving keys from order ids after
// switching to sk_live_ had its first live sends answered with the simulated
// replay: "accepted", cost 0, and no SMS sent (review 2026-12-20, finding 3).
// Live keeps the old scope so claims made before this deploy still guard the
// retries in flight across it. A dashboard session counts as live.
func sendKeyScope(ctx context.Context) string {
	if keyEnvironment(ctx) == "test" {
		return sendKeyScopeLive + ":test"
	}
	return sendKeyScopeLive
}

const sendKeyScopeLive = "messages.send"

// sendResultBody is the 202 body for a send's result: what the handler
// returns and what is stored on the idempotency key, by the handler or by
// the batch (CompleteKeyedSends), so a replay is byte-for-byte the answer.
func sendResultBody(result sending.SendResult) gen.SendMessageResult {
	out := gen.SendMessageResult{
		Status:    gen.SendMessageResultStatus(result.Status),
		Segments:  result.Segments,
		CostMinor: result.CostMinor,
		Currency:  result.Currency,
	}
	if result.MessageID != uuid.Nil {
		id := result.MessageID
		out.Id = &id
	}
	if result.FailureCode != "" {
		code := result.FailureCode
		out.ErrorCode = &code
	}
	return out
}

// CompleteKeyedSends stores keyed sends' answers on their keys, for the send
// batch and RecoverSends (sending.IdempotencyRecorder).
func (s *Server) CompleteKeyedSends(ctx context.Context, tenant uuid.UUID,
	outcomes []sending.KeyedOutcome) error {

	stored := make([]store.IdempotencyOutcome, 0, len(outcomes))
	for _, outcome := range outcomes {
		encoded, err := json.Marshal(sendResultBody(outcome.Result))
		if err != nil {
			return err
		}
		stored = append(stored, store.IdempotencyOutcome{Scope: outcome.Scope,
			Key: outcome.Key, Response: encoded})
	}
	return store.CompleteIdempotencyKeys(ctx, s.DB, store.Identity{TenantID: tenant}, stored)
}

// ReleaseKeyedSends gives back the claims of keyed sends that never happened
// (sending.IdempotencyRecorder).
func (s *Server) ReleaseKeyedSends(ctx context.Context, tenant uuid.UUID,
	refs []sending.IdempotencyRef) error {

	scopes, keys := make([]string, len(refs)), make([]string, len(refs))
	for i, ref := range refs {
		scopes[i], keys[i] = ref.Scope, ref.Key
	}
	return store.ReleaseIdempotencyKeys(ctx, s.DB, store.Identity{TenantID: tenant}, scopes, keys)
}

const (
	// idempotentSendWait bounds a send that holds an idempotency key. Past a
	// coalescer batch's own timeout, so a batch that has started finishes
	// inside it.
	idempotentSendWait = 2 * sending.CoalesceTimeout
	// idempotencyStaleAfter is when a claim with no outcome is taken over: a
	// process that died mid-send. Well past idempotentSendWait, so a live
	// claim is never taken from the request still doing its send.
	idempotencyStaleAfter = 5 * time.Minute
	// idempotencyPoll is how often a duplicate checks the first request's
	// claim for an outcome.
	idempotencyPoll = 50 * time.Millisecond
)

// sendRequestHash binds an idempotency key to the body it was first sent with.
// The generated body is a struct, and a map inside it marshals with sorted
// keys, so the same request always hashes the same.
func sendRequestHash(body *gen.SendMessageJSONRequestBody) string {
	encoded, _ := json.Marshal(body)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// claimSendKey claims an idempotency key for one send. A nil answer and nil
// error means this request owns the key and sends; anything else is the
// answer to give the caller now.
//
// A key another request is still sending under is waited on, not refused: a
// client that retried because its first attempt timed out is owed the first
// attempt's outcome, and it usually arrives within the batch. If the owner
// fails and gives the key back, the next claim here takes it and this request
// is the real attempt.
func (s *Server) claimSendKey(ctx context.Context, identity store.Identity,
	key, hash string) (gen.SendMessageResponseObject, error) {

	deadline := time.Now().Add(idempotentSendWait)
	for {
		claim, stored, err := store.ClaimIdempotencyKey(ctx, s.DB, identity,
			sendKeyScope(ctx), key, hash, idempotencyStaleAfter)
		if err != nil {
			return nil, err
		}
		switch claim {
		case store.IdempotencyClaimed:
			return nil, nil
		case store.IdempotencyReplay:
			var replay gen.SendMessageResult
			if err := json.Unmarshal(stored, &replay); err != nil {
				return nil, fmt.Errorf("api: stored send response: %w", err)
			}
			return gen.SendMessage202JSONResponse(replay), nil
		case store.IdempotencyConflict:
			return gen.SendMessage422JSONResponse(errorBody(codeValidation,
				"This Idempotency-Key was already used for a different message. "+
					"Use a new key for each new message.")), nil
		}
		if time.Now().After(deadline) {
			return gen.SendMessage429JSONResponse(errorBody("idempotency_key_in_use",
				"A request with this Idempotency-Key is still being sent. "+
					"Retry in a moment with the same key.")), nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(idempotencyPoll):
		}
	}
}

// optionalEnum copies an optional generated enum parameter into a *string the
// store can bind. Nil stays nil, which every filter reads as "no filter".
func optionalEnum[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	copied := string(*value)
	return &copied
}

// searchTerm normalises the free-text q every searchable list takes.
//
// Absent and empty mean the same thing — no filter — because a search box that
// has been typed into and cleared sends `q=`, and treating that as "match the
// empty string" would be a filter that silently matches everything while
// looking active. Whitespace only is the same case.
func searchTerm(q *string) *string {
	if q == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*q)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// pageNumber reads the 1-based page parameter every list takes.
//
// Absent is page 1. Zero or negative is a client error rather than a silent
// clamp: ?page=0 is almost always an off-by-one in the caller, and quietly
// serving page 1 hides the bug on the one request that would have revealed it.
//
// A page past the end is NOT an error — it returns an empty array with the
// same total, because "you asked for page 40 of 12" is a reasonable thing for
// a UI to do while someone is typing in a page box.
func pageNumber(page *int) (int, bool) {
	if page == nil {
		return 1, true
	}
	if *page < 1 {
		return 0, false
	}
	return *page, true
}

// pageTooLow is the one message every list gives for a bad page number, so the
// console can render it without knowing which list it came from.
const pageTooLow = "Page must be 1 or greater."

// messageLogEntry maps a stored message to the contract's log entry.
//
// Shared by the list and the single-message read, because two mappings of the
// same row is how a field ends up rendered on one screen and missing from the
// other.
func messageLogEntry(record store.MessageRecord) gen.MessageLogEntry {
	entry := gen.MessageLogEntry{
		Id:          record.ID,
		Msisdn:      record.Msisdn,
		Email:       record.Email,
		Segments:    int(record.Segments),
		UpdatedAt:   record.UpdatedAt,
		SentAt:      record.SentAt,
		DeliveredAt: record.DeliveredAt,
		ErrorCode:   record.ErrorCode,
	}
	// What this message actually cost the tenant, on every row rather than only
	// on the send result. A log that shows what was sent but not what it cost
	// leaves reconciling a bill against traffic to a spreadsheet.
	//
	// The number follows the money rather than the price list: it is the amount
	// HELD while a message is in flight, the amount CHARGED once a handset
	// confirms it, and 0 for anything we refused or that never arrived — which
	// is what every write path already stores, because a released hold is not a
	// charge.
	entry.CostMinor = record.CostMinor
	entry.Currency = gen.CurrencyCode(record.Currency)
	// Which leg actually carried it. Not always the campaign's channel: a
	// recipient the primary could not reach or personalise goes by the
	// fallback, and this is what the cost and the receipts belong to.
	if record.DeliveredChannel != nil && *record.DeliveredChannel != "" {
		var delivered gen.MessageLogEntry_DeliveredChannel
		if err := delivered.FromChannelId(gen.ChannelId(*record.DeliveredChannel)); err == nil {
			entry.DeliveredChannel = &delivered
		}
	}
	// The whole honesty claim in one line: an internal "accepted" surfaces as
	// "sent", never "delivered".
	entry.Status = gen.MessageStatus(messaging.ContractStatus(messaging.State(record.Status)))
	entry.CampaignId = record.CampaignID
	entry.CampaignName = record.CampaignName
	entry.JourneyId = record.JourneyID
	entry.JourneyName = record.JourneyName
	entry.Channel = gen.ChannelId(record.Channel)
	if record.ErrorClass != nil && *record.ErrorClass != "" {
		// Nullable oneOf in the contract, so a generated union type.
		var class gen.MessageLogEntry_ErrorClass
		_ = class.FromMessageErrorClass(gen.MessageErrorClass(*record.ErrorClass))
		entry.ErrorClass = &class
	}
	if record.FraudFlag != "" {
		flag := gen.MessageFraudFlag(record.FraudFlag)
		entry.FraudFlag = &flag
	}
	// Stated on every row, false included: a simulated message never left the
	// platform and was never billed, and a client must not have to guess.
	simulated := record.Simulated
	entry.Simulated = &simulated
	// WhatsApp's own id for the message, kept so a support request can quote
	// it, and Meta's pricing copied as it came — never Relay's price.
	if record.Channel == "WHATSAPP" && record.CarrierRef != nil {
		entry.ProviderMessageId = record.CarrierRef
	}
	if record.ProviderBilling != nil {
		var billing struct {
			Billable bool   `json:"billable"`
			Category string `json:"category"`
			Model    string `json:"model"`
			Type     string `json:"type"`
		}
		if json.Unmarshal([]byte(*record.ProviderBilling), &billing) == nil {
			entry.ProviderBilling = &struct {
				Billable bool   `json:"billable"`
				Category string `json:"category"`
				Model    string `json:"model"`
				Type     string `json:"type"`
			}{billing.Billable, billing.Category, billing.Model, billing.Type}
		}
	}
	return entry
}

// GetMessage reads one message.
//
// The endpoint an integration actually needs: after a send returns an id, the
// next thing any client does is ask what happened to it. Narrowing the list to
// find one row was the only way to do that, which is a poor substitute and gets
// worse as the log grows.
func (s *Server) GetMessage(ctx context.Context, request gen.GetMessageRequestObject) (
	gen.GetMessageResponseObject, error) {

	identity, ok := identityFrom(ctx)
	if !ok {
		return gen.GetMessage401JSONResponse(errorBody(codeUnauthenticated,
			"Missing or invalid bearer token")), nil
	}
	clickhouse, err := s.clickhouse(ctx)
	if err != nil {
		return nil, err
	}
	// Scoped to the caller's tenant in the query itself, so another tenant's id
	// is a 404 rather than a leak — the same answer as an id that never existed.
	record, err := store.GetMessage(ctx, clickhouse, identity.TenantID, request.Id)
	if errors.Is(err, store.ErrNotFound) {
		return gen.GetMessage404JSONResponse(errorBody("not_found", "No such message.")), nil
	}
	if err != nil {
		return nil, err
	}
	entry := withFailure(messageLogEntry(record), s.failureRules(ctx), record)
	if carriedChannel(record) == "EMAIL" {
		events, err := s.emailEventsFor(ctx, identity.TenantID, []store.MessageRecord{record})
		if err != nil {
			return nil, err
		}
		entry.EmailEvents = emailEventsOut(events[record.ID])
	}
	return gen.GetMessage200JSONResponse(entry), nil
}

// pageSize reads the optional limit every list takes. Absent means the route's
// own default, which the store applies; anything outside 1..200 is refused.
//
// REFUSED, not clamped and not ignored, and the three behaviours it replaces
// are the argument for it. This API answered limit=201 three different ways:
// most routes discarded the value and fell back to their default, /v1/contacts
// clamped to 200, and /v1/operator/user-activity honoured it outright. A caller
// could write a correct paging walk against one endpoint and have the identical
// code silently truncate against another.
//
// The fallback is the worst of the three because it returns the FEWEST rows —
// twenty when five hundred were asked for — which maximises the gap between
// what a caller believes it holds and what it has. It broke two of the
// frontend's screens: a whole-collection reader asked for 500, got 20 beside a
// total of 75, and threw. Clamping is the same mistake more quietly. It is a
// normalisation, and it leaves a caller paging at 2.5x the stride it thinks it
// has while reporting success — the argument we made to them about consent
// keys, pointed back at us.
//
// Same shape as pageNumber deliberately: one rule for both halves of a page
// request is one rule a caller has to learn.
func pageSize(limit *int) (int, bool) {
	if limit == nil {
		return 0, true
	}
	if *limit < 1 || *limit > maxPageSize {
		return 0, false
	}
	return *limit, true
}

// maxPageSize is the largest page any list will serve, and the number the
// contract declares. The stores keep their own ceilings as a second line of
// defence for callers that are not HTTP requests; this is the one a client sees.
const maxPageSize = 200

// limitOutOfRange is the one message every list gives for a bad page size, so
// the console can render it without knowing which list it came from.
const limitOutOfRange = "Limit must be between 1 and 200."

// emailEventsFor reads the provider's events for the email messages here.
func (s *Server) emailEventsFor(ctx context.Context, tenantID uuid.UUID,
	records []store.MessageRecord) (map[uuid.UUID][]store.EmailEventRecord, error) {

	var ids []uuid.UUID
	for _, record := range records {
		if carriedChannel(record) == "EMAIL" {
			ids = append(ids, record.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	conn, err := s.clickhouse(ctx)
	if err != nil {
		return nil, err
	}
	return store.EmailEventsFor(ctx, conn, tenantID, ids)
}

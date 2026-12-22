package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/audience"
	"github.com/saeedafri/sms-be/internal/store"
)

// Carrier callbacks: delivery outcomes, template decisions and inbound
// messages, posted to us by Airtel or Vi.
//
// Deliberately NOT part of the generated contract. That contract describes what
// the frontend may call; these are inbound from a third party, their shapes
// belong to the vendors, and putting them in openapi.json would publish two
// carrier-shaped endpoints to a UI team that must never call either.
//
// Authentication is the weakest of the usual options because it is the only one
// available. Neither vendor signs its callbacks, and neither lets us attach a
// header to them — a webhook is configured as a URL and nothing else. So the
// shared secret travels in the path, which means it lands in access logs, and
// it is paired with an optional IP allowlist (Airtel documents IP whitelisting
// in both directions) and rotated by changing one environment variable.

// maxCarrierWebhookBody caps what we will read from a caller who is
// unauthenticated until the token in their path has been checked.
const maxCarrierWebhookBody = 1 << 20 // 1 MiB

func (s *Server) mountCarrierWebhookRoutes(r chi.Router) {
	r.Post("/v1/carrier-webhooks/rcs/{vendor}/{token}", s.receiveRCSWebhook)
}

func (s *Server) receiveRCSWebhook(w http.ResponseWriter, r *http.Request) {
	// 404, not 401 or 403. A wrong token should not confirm that the endpoint
	// exists, and neither should an address outside the allowlist.
	if !s.CarrierWebhookAllowlist.permits(clientIP(r)) {
		writeError(w, http.StatusNotFound, codeNotFound, "no such endpoint")
		return
	}
	token := chi.URLParam(r, "token")
	if s.CarrierWebhookToken == "" ||
		subtle.ConstantTimeCompare([]byte(token), []byte(s.CarrierWebhookToken)) != 1 {
		writeError(w, http.StatusNotFound, codeNotFound, "no such endpoint")
		return
	}

	vendor := strings.ToLower(chi.URLParam(r, "vendor"))
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCarrierWebhookBody))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "unreadable body")
		return
	}

	var event connector.RCSEvent
	switch vendor {
	case "airtel":
		event, err = connector.ParseAirtelWebhook(payload)
	case "vi":
		event, err = connector.ParseViWebhook(payload)
	case "jio":
		event, err = connector.ParseJioWebhook(payload)
	case "trustsignal":
		event, err = connector.ParseTrustsignalWebhook(payload)
	case "google":
		if s.GoogleWebhookClientToken == "" {
			writeError(w, http.StatusNotFound, codeNotFound, "no such endpoint")
			return
		}
		// Saving the webhook in Google's console sends this first: answering
		// with the secret proves we hold the client token they issued.
		if handshake, ok := connector.ParseGoogleWebhookVerification(payload); ok {
			if subtle.ConstantTimeCompare([]byte(handshake.ClientToken),
				[]byte(s.GoogleWebhookClientToken)) != 1 {
				writeError(w, http.StatusNotFound, codeNotFound, "no such endpoint")
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, handshake.Secret)
			return
		}
		if !connector.VerifyGoogleWebhookSignature(payload, r.Header.Get("X-Goog-Signature"),
			s.GoogleWebhookClientToken) {
			writeError(w, http.StatusNotFound, codeNotFound, "no such endpoint")
			return
		}
		event, err = connector.ParseGoogleWebhook(payload)
	default:
		writeError(w, http.StatusNotFound, codeNotFound, "no such endpoint")
		return
	}
	if err != nil {
		// A body we cannot parse is the one case worth refusing. Everything
		// else answers 200 so the carrier stops retrying: both vendors retry
		// on any non-200, and a payload we understand but choose not to act on
		// is not a failure they can fix by sending it again.
		s.Logger.Warn("carrier webhook could not be parsed",
			"vendor", vendor, "error", err)
		writeError(w, http.StatusBadRequest, codeValidation, "unparseable payload")
		return
	}

	if event.Kind == connector.RCSEventDelivery {
		if status, queued := s.queueRCSDelivery(r.Context(), vendor, event); queued {
			w.WriteHeader(status)
			return
		}
	}
	s.applyRCSEvent(r, event)
	w.WriteHeader(http.StatusOK)
}

// findMessageByCarrierRef is the synchronous path's lookup, a variable so a
// test can prove the queued path never reaches it.
var (
	findMessageByCarrierRef        = defaultFindMessageByCarrierRef
	defaultFindMessageByCarrierRef = store.FindMessageByCarrierRef
)

// rcsWebhookAckWait is how long a delivery webhook waits for its receipt to
// be on disk before answering 503, so the carrier sends it again rather than
// us dropping it. The receipt log syncs every 2 ms in a group, so this is
// reached only when the disk has stopped.
const rcsWebhookAckWait = 5 * time.Second

// queueRCSDelivery hands an RCS delivery report to settlement the way an SMPP
// receipt goes (connections.go logReceipt): appended to the receipt log,
// answered once it is on disk, settled later in batches by the Settler. It
// returns the status to answer, and false when there is no settlement queue,
// which leaves the synchronous path below.
//
// Synchronously, every webhook ran two ClickHouse reads of its own: a
// carrier_ref match against messages, which is in no key and read the whole
// table (803 M rows for 24,075 webhooks), then a FINAL read by tenant and id
// with no created_at, which read the tenant's whole range (3.43 bn rows) —
// ~15 s a webhook at ~37 a second on the load-test stack, ClickHouse at 157%
// CPU and the API idle (RCS load test, 20 Dec 2026). The Settler resolves a
// batch of references from RecentSends in memory, then message_refs by key
// (written by refsFor for every accepted RCS message, and for a submitted one
// whose reply was lost when Relay chose its id; keyed CARRIER:ref),
// and reads the messages by primary key with their created_at. A reference
// unknown to both is retried for two minutes and then looked up once per
// batch, not once per webhook.
//
// The operator name is the URL's vendor mapped as the send path names the
// carrier on the message (connector.RCSIntegrations), which is what the
// message_refs key was written with.
func (s *Server) queueRCSDelivery(ctx context.Context, vendor string, event connector.RCSEvent) (int, bool) {
	carrier, known := connector.RCSIntegrations[vendor]
	if !known || (s.Receipts == nil && s.Settler == nil) {
		return 0, false
	}
	if event.CarrierRef == "" {
		// Nothing to match it by, on any path: acknowledged so the carrier
		// stops sending it.
		s.Logger.Info("delivery report with no carrier reference", "vendor", vendor)
		return http.StatusOK, true
	}
	report := rcsDeliveryReport(event)
	report.Carrier = carrier
	if s.Receipts == nil {
		// No log on disk (RECEIPT_LOG_DIR unset): the Settler's queue, in
		// memory, as an SMPP receipt goes without a log.
		s.Settler.Receipt(carrier, report)
		return http.StatusOK, true
	}
	logged := make(chan struct{})
	s.Receipts.Append(carrier, report, func() { close(logged) })
	timer := time.NewTimer(rcsWebhookAckWait)
	defer timer.Stop()
	select {
	case <-logged:
		return http.StatusOK, true
	case <-timer.C:
	case <-ctx.Done():
	}
	s.Logger.Warn("delivery report not on disk in time; asking the carrier to send it again",
		"vendor", vendor)
	return http.StatusServiceUnavailable, true
}

// rcsDeliveryReport is a delivery event as a receipt. A webhook has a status
// and a time and no receipt line, so Raw stays empty.
func rcsDeliveryReport(event connector.RCSEvent) connector.DeliveryReport {
	return connector.DeliveryReport{
		CarrierRef: event.CarrierRef,
		Delivered:  event.Delivered,
		Read:       event.Read,
		ErrorCode:  event.ErrorCode,
		OccurredAt: event.OccurredAt,
		Stat:       rcsStat(event), DoneAt: event.OccurredAt,
		// The carrier's billing category (Airtel's billingCategory), kept in
		// messages.provider_billing as Meta's pricing is, to reconcile the
		// carrier's invoice. Empty when the event carries none.
		ProviderBilling: event.ProviderBilling(),
	}
}

// applyRCSEvent does whatever the event means, and never fails the request.
//
// A carrier that gets a 500 retries, and retrying will not fix a message we do
// not hold or a template registered by some other system. Everything that goes
// wrong here is logged and answered 200; the alternative is a retry loop that
// runs until the vendor disables our endpoint.
func (s *Server) applyRCSEvent(r *http.Request, event connector.RCSEvent) {
	ctx := r.Context()
	log := s.Logger.With("vendor", event.Vendor, "carrier_event", event.Raw)

	switch event.Kind {
	case connector.RCSEventTemplate:
		s.applyCarrierTemplateDecision(ctx, event)

	case connector.RCSEventDelivery:
		// Reached only with no settlement queue (queueRCSDelivery): a
		// deployment still starting, or a test. Two ClickHouse reads per
		// webhook, so it does not scale; the queue is the production path.
		service := s.sendingService(ctx)
		if service == nil {
			log.Error("delivery report dropped: no data plane")
			return
		}
		clickhouse, err := s.clickhouse(ctx)
		if err != nil {
			log.Error("delivery report dropped: message log unavailable")
			return
		}
		// Airtel's payload contains nothing we control, so the only way back to
		// a Relay message — and to the tenant whose wallet is holding money
		// against it — is the reference we stored at submit.
		tenantID, messageID, err := findMessageByCarrierRef(ctx, clickhouse, "", event.CarrierRef)
		if err != nil {
			log.Info("delivery report for a message we did not send",
				"carrier_ref", event.CarrierRef)
			return
		}
		report := rcsDeliveryReport(event)
		report.MessageID = messageID.String()
		// Replays are normal — carriers retry — and settle refuses to move a
		// terminal message, so this is idempotent without a dedupe table.
		if err := service.ApplyDeliveryReport(ctx,
			store.Identity{TenantID: tenantID}, report); err != nil {
			log.Error("applying delivery report", "message", messageID, "error", err)
			return
		}
		log.Info("carrier delivery report applied",
			"message", messageID, "delivered", event.Delivered)

	case connector.RCSEventInbound:
		// Attribution first, because on an inbound event the carrier's agent id
		// is the ONLY thing that names a tenant. A delivery report resolves
		// through our own carrier reference above — the message is ours and the
		// tenant comes with it — but an inbound message is a stranger writing
		// to a brand, and the brand is all we get.
		//
		// Unattributed is logged, not dropped. Every inbound event on this
		// deployment is unattributed today, because the shared agent has no
		// launch row at all: that is a true statement about the migration, and
		// silence would make it look like the carrier had stopped calling.
		tenantID, agentID, err := s.attributeToAgent(ctx, event)
		if err != nil {
			log.Info("inbound RCS could not be attributed to a tenant",
				"carrier_agent", event.AgentID, "msisdn", event.Msisdn)
			return
		}
		msisdn, ok := audience.NormaliseE164(event.Msisdn)
		if !ok {
			log.Warn("inbound RCS dropped: unreadable msisdn", "tenant", tenantID, "agent", agentID)
			return
		}
		// ponytail: both RCS carriers here are Indian, so the contact is IN;
		// derive it from the number once a foreign RCS carrier exists.
		text := event.Text
		if text == "" {
			text = event.PostbackData
		}
		s.FileReply(ctx, store.Identity{TenantID: tenantID}, msisdn, "IN", "RCS", text)

	default:
		log.Debug("carrier event with no consequence")
	}
}

// applyCarrierTemplateDecision records a carrier's approval or rejection of a
// template. The webhook and the status poll (PollCarrierTemplates) both end
// here, so a decision lands the same way whichever brought it.
func (s *Server) applyCarrierTemplateDecision(ctx context.Context, event connector.RCSEvent) {
	log := s.Logger.With("vendor", event.Vendor, "carrier_event", event.Raw)
	if s.OperatorDB == nil || event.CarrierTemplateID == "" {
		log.Warn("template decision could not be applied",
			"template", event.CarrierTemplateID)
		return
	}
	// Applied on the operator pool because the payload carries the
	// carrier's template id and no tenant at all. The unique index on
	// (carrier_vendor, carrier_template_id) is what makes that safe.
	templateID, err := store.ApplyCarrierTemplateStatus(ctx, s.OperatorDB,
		event.Vendor, event.CarrierTemplateID, event.TemplateStatus, event.RejectionReason)
	if errors.Is(err, store.ErrNotFound) {
		log.Info("template decision for a template we do not hold",
			"carrier_template", event.CarrierTemplateID)
		return
	}
	if err != nil {
		log.Error("applying template decision", "error", err)
		return
	}
	log.Info("carrier template decision applied",
		"template", templateID, "status", event.TemplateStatus)
}

// rcsStat is an RCS delivery event's status word in the receipt vocabulary.
func rcsStat(event connector.RCSEvent) string {
	switch {
	case event.Read:
		return "READ"
	case event.Delivered:
		return "DELIVERED"
	}
	return "FAILED"
}

// attributeToAgent resolves a carrier event to the tenant that owns the agent
// it names.
//
// The carrier column is upper case because that is the vocabulary the routes
// table and the launch rows use — AIRTEL, VI — while a connector's vendor is
// lower case. The two meet here and nowhere else, which is why the conversion
// is at this seam rather than in the store.
//
// The unique index rcs_launch_carrier_identity on (carrier, carrier_agent_id)
// is what makes the answer single-valued. Without it two tenants could hold the
// same carrier agent id and each would receive the other's inbound messages —
// the worst failure available in this feature, and a silent one.
func (s *Server) attributeToAgent(ctx context.Context, event connector.RCSEvent) (
	uuid.UUID, uuid.UUID, error) {

	if s.OperatorDB == nil || event.AgentID == "" {
		return uuid.Nil, uuid.Nil, store.ErrNotFound
	}
	return store.TenantForCarrierAgent(ctx, s.OperatorDB,
		strings.ToUpper(event.Vendor), event.AgentID)
}

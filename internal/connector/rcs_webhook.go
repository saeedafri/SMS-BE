package connector

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Carrier webhooks.
//
// This is where the two vendors diverge most. Airtel POSTs its own JSON
// directly. Vi wraps Google's Pub/Sub envelope around a base64 payload, because
// its Google-style API forwards what Google would have sent. Neither signs the
// request, so authentication is the transport's problem — see the ingest
// handler — and this file is only about reading what they said.
//
// Correlation differs too, and it is the part most likely to break silently:
//
//	Airtel  Every field is theirs. Delivery events quote the messageRequestId
//	        issued at submit, so the only way back to a Relay message is the
//	        carrier reference stored beside it.
//	Vi      Accepts a caller-supplied messageId, so Relay sends its own uuid and
//	        gets it back verbatim.
//
// Both end at the same settlement code. Parsing is kept as pure functions over
// bytes so every one of these shapes can be tested without a carrier, an HTTP
// server, or a database.

type RCSEventKind string

const (
	// RCSEventDelivery moves a message towards a terminal state.
	RCSEventDelivery RCSEventKind = "delivery"
	// RCSEventTemplate is a carrier approving or rejecting a template.
	RCSEventTemplate RCSEventKind = "template"
	// RCSEventInbound is a user replying or tapping a suggestion.
	RCSEventInbound RCSEventKind = "inbound"
	// RCSEventIgnored is a real event with no consequence for Relay — a typing
	// indicator, a submit acknowledgement we already recorded, a billing
	// re-categorisation of the user's own reply. Named rather than dropped so the ingest handler can
	// answer 200 and say why, instead of looking like it silently failed.
	RCSEventIgnored RCSEventKind = "ignored"
)

// RCSEvent is one thing a carrier said happened, in Relay's terms.
type RCSEvent struct {
	Kind   RCSEventKind
	Vendor string

	// Raw is the carrier's own event name, kept for the audit trail. A carrier
	// adding an event type should be visible in the logs rather than vanishing
	// into "ignored".
	Raw string

	// CarrierRef identifies the message. For Airtel it is their
	// messageRequestId; for Vi it is the uuid Relay supplied at submit.
	CarrierRef string

	// Delivered is true only for an event that proves a handset received it.
	// A read receipt counts: a message cannot be read without being delivered,
	// and carriers do sometimes skip the delivery event.
	Delivered bool

	// Read is true for a read receipt, on top of Delivered.
	Read bool

	// ErrorCode is set on a failure, in Relay's vocabulary rather than the
	// carrier's.
	ErrorCode string

	OccurredAt time.Time

	// Template events.
	CarrierTemplateID string
	TemplateStatus    string
	RejectionReason   string

	// AgentID is the carrier's own id for the agent this event is about — what
	// rcs_agent_carrier_launches.carrier_agent_id holds.
	//
	// On an inbound event it is the ONLY tenant discriminator there is: the
	// payload names no tenant, and unlike a delivery report there is no message
	// of ours to look the sender up from.
	AgentID string

	// Inbound events.
	Msisdn       string
	Text         string
	PostbackData string
	// ContextRef ties a suggestion tap back to the outbound message that
	// offered it. Airtel calls this contextMessageId; without it a postback is
	// an orphan and the conversation cannot be threaded.
	ContextRef string

	// BillingCategory is how the carrier will bill this message, as it said:
	// Airtel's systemMetadata.BillingInfo.billingCategory (BASIC_MESSAGE,
	// SINGLE_MESSAGE, A2P_CONVERSATION, P2A_CONVERSATION, P2A_MESSAGE,
	// NO_CATEGORY; RCS API v2.1 p.8). ConversationID is the conversation a
	// conversation category bills under. Empty when the carrier sent none.
	BillingCategory string
	ConversationID  string
}

// ProviderBilling is the event's billing as the JSON messages.provider_billing
// keeps (WhatsApp fills it with Meta's pricing), or "" when the carrier said
// nothing about billing, so a message's earlier billing is never blanked.
// Information only: it reconciles the carrier's invoice and moves no money.
func (e RCSEvent) ProviderBilling() string {
	if e.BillingCategory == "" {
		return ""
	}
	billing, _ := json.Marshal(struct {
		// NO_CATEGORY is Airtel's word for a message it does not bill: a
		// validation failure.
		Billable       bool   `json:"billable"`
		Category       string `json:"category"`
		ConversationID string `json:"conversationId,omitempty"`
	}{e.BillingCategory != "NO_CATEGORY", e.BillingCategory, e.ConversationID})
	return string(billing)
}

// airtelWebhook is Airtel's payload, which is the same envelope for template
// decisions, delivery events and inbound messages alike — the eventType field
// is what separates them.
type airtelWebhook struct {
	MessageID  string `json:"messageId"`
	AgentID    string `json:"agentId"`
	Msisdn     string `json:"msisdn"`
	MsgStream  string `json:"msgStream"`
	TemplateID string `json:"templateId"`
	EventType  string `json:"eventType"`
	SendTime   string `json:"sendTime"`

	MessageContent *struct {
		TemplateStatus  string `json:"templateStatus"`
		RejectionReason string `json:"rejectionReason"`
		TemplateName    string `json:"templateName"`
		TemplateID      string `json:"templateId"`

		Text             string `json:"text"`
		Type             string `json:"type"`
		PostbackData     string `json:"postbackData"`
		ContextMessageID string `json:"contextMessageId"`
	} `json:"messageContent"`

	Error *struct {
		ErrorMessage string `json:"errorMessage"`
		ErrorType    string `json:"errorType"`
	} `json:"error"`

	// On every event (v2.1 p.53-62). "BillingInfo" is capitalised in every
	// sample; encoding/json matches keys without regard to case anyway.
	SystemMetadata *struct {
		BillingInfo *struct {
			BillingCategory string `json:"billingCategory"`
			ConversationID  string `json:"conversationId"`
		} `json:"BillingInfo"`
	} `json:"systemMetadata"`
}

func ParseAirtelWebhook(payload []byte) (RCSEvent, error) {
	var body airtelWebhook
	if err := json.Unmarshal(payload, &body); err != nil {
		return RCSEvent{}, fmt.Errorf("airtel webhook: %w", err)
	}
	if body.EventType == "" {
		return RCSEvent{}, fmt.Errorf("airtel webhook: no eventType")
	}

	event := RCSEvent{
		Vendor:     "airtel",
		Raw:        body.EventType,
		CarrierRef: body.MessageID,
		Msisdn:     body.Msisdn,
		AgentID:    strings.TrimSpace(body.AgentID),
		OccurredAt: parseCarrierTime(body.SendTime),
	}
	if body.SystemMetadata != nil && body.SystemMetadata.BillingInfo != nil {
		event.BillingCategory = strings.TrimSpace(body.SystemMetadata.BillingInfo.BillingCategory)
		event.ConversationID = strings.TrimSpace(body.SystemMetadata.BillingInfo.ConversationID)
	}

	switch body.EventType {
	case "TEMPLATE_APPROVED", "TEMPLATE_REJECTED":
		event.Kind = RCSEventTemplate
		// The template id appears at the top level AND inside messageContent,
		// and they are the same value in every documented sample. Preferring
		// the nested one and falling back keeps this working if either moves.
		event.CarrierTemplateID = body.TemplateID
		status, reason := "", ""
		if body.MessageContent != nil {
			if body.MessageContent.TemplateID != "" {
				event.CarrierTemplateID = body.MessageContent.TemplateID
			}
			status = body.MessageContent.TemplateStatus
			reason = body.MessageContent.RejectionReason
		}
		if status == "" {
			status = strings.TrimPrefix(body.EventType, "TEMPLATE_")
		}
		event.TemplateStatus = normaliseCarrierTemplateStatus(status)
		event.RejectionReason = reason
		return event, nil

	case "DELIVERED", "READ":
		event.Kind = RCSEventDelivery
		event.Delivered = true
		event.Read = body.EventType == "READ"
		return event, nil

	case "BILLING_CATEGORY_UPDATE":
		// Not only billing. Once an Agent -> User -> Agent cycle completes,
		// the conversation's first two messages get this event IN PLACE OF
		// DELIVERED and READ (Airtel IQ RCS API v2.1, p.61); only from the
		// third do the usual events come. The first is our outbound message,
		// which the user has replied to, so it reached the handset: delivered.
		// Ignored, it waited for the reconciler and was refunded (audit of
		// 21 Dec 2026, bug 2). The second is the user's reply (INBOUND), not a
		// message of ours. A missing msgStream is read as outbound: an inbound
		// id is Airtel's own and matches no message, so that costs nothing.
		// On a message already delivered or read this changes nothing.
		if strings.EqualFold(body.MsgStream, "INBOUND") {
			event.Kind = RCSEventIgnored
			return event, nil
		}
		event.Kind = RCSEventDelivery
		event.Delivered = true
		return event, nil

	case "TTL_EXPIRATION_REVOKED", "TTL_EXPIRATION_REVOKE_FAILED":
		// The message expired before it reached the handset. Airtel refunds
		// these, so Relay must release its hold rather than charge for them —
		// which is what an undelivered outcome already does.
		event.Kind = RCSEventDelivery
		event.ErrorCode = "expired_before_delivery"
		return event, nil

	case "FAILED", "INTERNAL_ERROR":
		event.Kind = RCSEventDelivery
		event.ErrorCode = "carrier_failed"
		if body.Error != nil && body.Error.ErrorType == "VALIDATION_ERROR" {
			// Airtel validates at send time and reports the failure here rather
			// than in the send response, so a malformed template fill looks
			// identical to a network failure unless this is separated out.
			event.ErrorCode = "carrier_validation_failed"
		}
		// The message is one of the same sentences a send can answer with.
		if body.Error != nil {
			if code := airtelErrorCode(body.Error.ErrorMessage); code != "" {
				event.ErrorCode = code
			}
		}
		return event, nil

	case "RECEIVED":
		event.Kind = RCSEventInbound
		if body.MessageContent != nil {
			event.Text = body.MessageContent.Text
			event.PostbackData = body.MessageContent.PostbackData
			event.ContextRef = body.MessageContent.ContextMessageID
		}
		return event, nil

	default:
		// SENT is already recorded from the submit response, and anything
		// new is safer ignored than guessed at.
		event.Kind = RCSEventIgnored
		return event, nil
	}
}

// viPubSubEnvelope is Google's Pub/Sub push shape, which Vi reproduces.
type viPubSubEnvelope struct {
	Message *struct {
		Data       string            `json:"data"`
		Attributes map[string]string `json:"attributes"`
	} `json:"message"`
}

type viEvent struct {
	// AgentID is Google's RBM agent ADDRESS, e.g.
	// "dotgo-gupshup_r0mhjgkx_agent@rbm.goog" (§3.8.2.1). It is NOT the botId
	// we send on every request, and it is not what carrier_agent_id holds — see
	// ParseViWebhook.
	AgentID string `json:"agentId"`

	SenderPhoneNumber string `json:"senderPhoneNumber"`
	PhoneNumber       string `json:"phoneNumber"`
	MessageID         string `json:"messageId"`
	EventType         string `json:"eventType"`
	EventID           string `json:"eventId"`
	SendTime          string `json:"sendTime"`
	Text              string `json:"text"`
	Reason            string `json:"reason"`

	SuggestionResponse *struct {
		PostbackData string `json:"postbackData"`
		Text         string `json:"text"`
		Type         string `json:"type"`
		Metadata     string `json:"metadata"`
	} `json:"suggestionResponse"`
}

func ParseViWebhook(payload []byte) (RCSEvent, error) {
	// Vi sends the Pub/Sub envelope, but the doc also shows the bare event in
	// its examples. Accepting both costs one branch and avoids a whole class of
	// "works in the sample, fails in production".
	var envelope viPubSubEnvelope
	inner := payload
	if err := json.Unmarshal(payload, &envelope); err == nil &&
		envelope.Message != nil && envelope.Message.Data != "" {
		decoded, err := decodeBase64Either(envelope.Message.Data)
		if err != nil {
			return RCSEvent{}, fmt.Errorf("vi webhook: undecodable data field: %w", err)
		}
		inner = decoded
	}

	var body viEvent
	if err := json.Unmarshal(inner, &body); err != nil {
		return RCSEvent{}, fmt.Errorf("vi webhook: %w", err)
	}

	msisdn := body.SenderPhoneNumber
	if msisdn == "" {
		msisdn = body.PhoneNumber
	}
	// TWO agent identifiers arrive on a Vi event and they are different values.
	//
	// The envelope's attributes carry business_id, which Vi's §3.8.2 states
	// plainly: "'business_id' -> botId provided by the platform". That is the
	// botId we put on every request and therefore the one stored in
	// carrier_agent_id. The payload's own agentId is Google's RBM address
	// (…@rbm.goog), which we never send and never store.
	//
	// Matching on agentId would look right in review and find nothing, on every
	// event, forever — so business_id wins and agentId is only the fallback for
	// a deployment where the envelope is stripped.
	agentID := body.AgentID
	if envelope.Message != nil {
		if businessID := envelope.Message.Attributes["business_id"]; businessID != "" {
			agentID = businessID
		}
	}

	event := RCSEvent{
		Vendor:     "vi",
		Raw:        body.EventType,
		CarrierRef: body.MessageID,
		Msisdn:     msisdn,
		AgentID:    strings.TrimSpace(agentID),
		OccurredAt: parseCarrierTime(body.SendTime),
	}

	// A suggestion tap is checked before eventType, because it arrives with no
	// eventType at all and would otherwise fall through to ignored.
	if body.SuggestionResponse != nil {
		event.Kind = RCSEventInbound
		event.Raw = "SUGGESTION_RESPONSE"
		event.Text = body.SuggestionResponse.Text
		event.PostbackData = body.SuggestionResponse.PostbackData
		return event, nil
	}

	switch body.EventType {
	case "DELIVERED", "READ":
		event.Kind = RCSEventDelivery
		event.Delivered = true
		event.Read = body.EventType == "READ"
	case "FAILED":
		event.Kind = RCSEventDelivery
		event.ErrorCode = "carrier_failed"
		if strings.Contains(body.Reason, "requests allowed per second") {
			event.ErrorCode = "carrier_throttled"
		}
	case "TTL_EXPIRATION_REVOKED", "TTL_EXPIRATION_REVOKE_FAILED":
		event.Kind = RCSEventDelivery
		event.ErrorCode = "expired_before_delivery"
	case "":
		// No eventType and no suggestion means a plain inbound message.
		if body.Text != "" {
			event.Kind = RCSEventInbound
			event.Raw = "MESSAGE"
			event.Text = body.Text
			return event, nil
		}
		event.Kind = RCSEventIgnored
	default:
		// IS_TYPING and anything Vi adds later.
		event.Kind = RCSEventIgnored
	}
	return event, nil
}

// decodeBase64Either accepts both alphabets. Google's Pub/Sub uses standard
// base64, but URL-safe encodings turn up in the wild often enough that failing
// on one would drop every delivery report from an affected deployment.
func decodeBase64Either(value string) ([]byte, error) {
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	return base64.URLEncoding.DecodeString(value)
}

// parseCarrierTime reads either carrier's timestamp, falling back to now.
//
// A zero time would sort a delivery report before the message it settles and
// make the event log read as though the handset received it before we sent it.
// Both vendors use RFC3339 with varying fractional precision, which time.Parse
// handles; Airtel's samples also contain spaces inside the time in at least one
// place, which it does not.
func parseCarrierTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Now().UTC()
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC()
	}
	if parsed, err := time.Parse(time.RFC3339Nano, strings.ReplaceAll(value, " ", "")); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

// trustsignalWebhook is every Trustsignal RCS event. One flat object;
// webhook_type says which kind, and status says what happened.
type trustsignalWebhook struct {
	WebhookType   string `json:"webhook_type"`
	TransactionID string `json:"transaction_id"`
	Status        string `json:"status"`
	To            string `json:"to"`
	BotID         string `json:"bot_id"`
	TemplateID    string `json:"template_id"`
	Error         string `json:"error"`
	ErrorCode     string `json:"error_code"`
	St            string `json:"st"`
	Dlrt          string `json:"dlrt"`

	// User responses.
	From     string `json:"from"`
	Phone    string `json:"phone"`
	Response string `json:"response"`
	MType    string `json:"mtype"`
	SendTime string `json:"sendTime"`
	TLMsgID  string `json:"tlmsgid"`
}

// ParseTrustsignalWebhook reads Trustsignal's events. Delivery reports quote
// the transaction_id their send returned, which is our carrier reference.
//
// A click arrives as rcs_message too, told apart by status "click", and is
// ignored like the SMS fallback and bot events: none of them settles a message
// Relay sent.
func ParseTrustsignalWebhook(payload []byte) (RCSEvent, error) {
	var body trustsignalWebhook
	if err := json.Unmarshal(payload, &body); err != nil {
		return RCSEvent{}, fmt.Errorf("trustsignal webhook: %w", err)
	}
	if body.WebhookType == "" {
		return RCSEvent{}, fmt.Errorf("trustsignal webhook: no webhook_type")
	}
	status := strings.ToLower(strings.TrimSpace(body.Status))
	event := RCSEvent{
		Vendor:     "trustsignal",
		Raw:        body.WebhookType + ":" + status,
		CarrierRef: body.TransactionID,
		Msisdn:     body.To,
		AgentID:    strings.TrimSpace(body.BotID),
		OccurredAt: parseCarrierTime(firstNonEmpty(body.Dlrt, body.St, body.SendTime)),
	}

	switch body.WebhookType {
	case "rcs_message", "rcs_agent_message":
		event.Kind = RCSEventDelivery
		switch status {
		case "delivered", "read":
			event.Delivered = true
			event.Read = status == "read"
		case "nonrcs":
			// The handset cannot take RCS. Nothing was delivered, and the
			// hold is released like any other failure.
			event.ErrorCode = "unreachable_handset"
		case "failed":
			event.ErrorCode = "carrier_failed"
		default:
			event.Kind = RCSEventIgnored
		}
		return event, nil

	case "rcs_template":
		event.Kind = RCSEventTemplate
		event.CarrierTemplateID = body.TemplateID
		switch status {
		case "active":
			event.TemplateStatus = RCSTemplateApproved
		case "rejected", "failed":
			event.TemplateStatus = RCSTemplateRejected
			event.RejectionReason = strings.TrimSpace(body.Error)
		default:
			event.TemplateStatus = RCSTemplatePending
		}
		return event, nil

	case "rcs_user_response":
		event.Kind = RCSEventInbound
		event.CarrierRef = ""
		event.Msisdn = firstNonEmpty(body.From, body.Phone)
		event.Text = body.Response
		if body.MType == "suggestion" {
			event.PostbackData = body.Response
		}
		event.ContextRef = body.TLMsgID
		return event, nil

	default:
		event.Kind = RCSEventIgnored
		return event, nil
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

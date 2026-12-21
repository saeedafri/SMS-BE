package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AirtelRCS is Airtel IQ's capability API.
//
// Authentication is a static Basic credential that never expires and is reset
// by emailing their support desk, so there is no token lifecycle here — the
// whole of it is one header.
type AirtelRCS struct {
	// BaseURL is the gateway root, e.g.
	// https://iqconversation.airtel.in/gateway/airtel-xchange
	BaseURL string

	// AuthToken is the base64 blob Airtel issues, sent verbatim after "Basic ".
	// It is NOT a username:password pair we encode ourselves — Airtel hands
	// over the encoded value.
	AuthToken string

	// CustomerID and SubAccountID identify the Airtel IQ account the agents
	// hang off. One account holds many agents — the agent itself arrives per
	// call, because it belongs to a customer and this connector serves all of
	// them. The capability endpoints do not want these two; template
	// registration and send both reject the request without them, with
	// "Mandatory Request Parameter(s) cannot be null!".
	CustomerID   string
	SubAccountID string

	HTTP *http.Client
}

// AirtelBulkMinimum is Airtel's floor for the bulk endpoint. It is not a
// rounding: a list of 499 numbers is refused outright with
// "Users list must contain between 500 and 10000 unique numbers!".
const AirtelBulkMinimum = 500

func (a *AirtelRCS) Vendor() string { return "airtel" }

func (a *AirtelRCS) client() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return rcsHTTP
}

// airtelEnvelope is the shape every Airtel response arrives in, success or not.
type airtelEnvelope struct {
	Success bool   `json:"success"`
	Code    int    `json:"code"`
	Message string `json:"message"`

	Features       []string `json:"features"`
	ReachableUsers []string `json:"reachableUsers"`

	// Template registration and fetch both answer with this.
	RCSTemplate *struct {
		TemplateID      string `json:"templateId"`
		TemplateStatus  string `json:"templateStatus"`
		RejectionReason string `json:"rejectionReason"`
	} `json:"rcsTemplate"`

	// Send answers with this and a status of INITIATED.
	MessageRequestID string `json:"messageRequestId"`
	Status           string `json:"status"`
}

func (a *AirtelRCS) Capability(ctx context.Context, agentID, msisdn string) (RCSCapability, error) {
	if a.BaseURL == "" || a.AuthToken == "" {
		return RCSCapability{}, ErrRCSNotConfigured
	}
	if agentID == "" {
		return RCSCapability{}, ErrRCSNoAgent
	}

	body := map[string]string{"phoneNumber": msisdn, "agentId": agentID}
	envelope, err := a.call(ctx, http.MethodGet, "/rcs-content-manager/v1/rcs/capabilities", nil, body)
	if err != nil {
		// Airtel reports "this handset cannot receive RCS from this agent" as a
		// validation failure carrying a wrapped Google 404, not as a successful
		// empty answer. Treating that as an error would make every unreachable
		// number look like an outage, and would fail a whole audience check on
		// its first non-RCS handset.
		if isAirtelUnreachable(err) {
			return RCSCapability{Msisdn: msisdn, Vendor: a.Vendor()}, nil
		}
		return RCSCapability{}, err
	}

	return RCSCapability{
		Msisdn:    msisdn,
		Reachable: true,
		Features:  envelope.Features,
		Vendor:    a.Vendor(),
	}, nil
}

func (a *AirtelRCS) Reachable(ctx context.Context, agentID string, msisdns []string) ([]string, error) {
	if a.BaseURL == "" || a.AuthToken == "" {
		return nil, ErrRCSNotConfigured
	}
	if agentID == "" {
		return nil, ErrRCSNoAgent
	}

	unique := dedupe(msisdns)
	switch {
	case len(unique) == 0:
		return nil, nil

	// Under Airtel's floor the bulk endpoint is not merely inefficient, it
	// refuses the request. Asking one at a time is the only way to answer at
	// all, and a list this small is the interactive case anyway — someone
	// pasting a handful of numbers into a screen, not a 30,000-contact
	// audience.
	case len(unique) < AirtelBulkMinimum:
		return checkEach(ctx, func(ctx context.Context, msisdn string) (RCSCapability, error) {
			return a.Capability(ctx, agentID, msisdn)
		}, unique)

	case len(unique) > MaxRCSBulkNumbers:
		return nil, ErrRCSTooManyNumbers
	}

	body := map[string]any{"agentId": agentID, "users": unique}
	envelope, err := a.call(ctx, http.MethodGet, "/rcs-content-manager/v1/rcs/users/reachability", nil, body)
	if err != nil {
		return nil, err
	}
	return envelope.ReachableUsers, nil
}

// call issues one Airtel request and unwraps their envelope.
//
// Both capability endpoints are documented as GET carrying a JSON body, which
// is unusual and deliberate on their side — it is transcribed from their curl
// examples, not a mistake here. net/http sends it; some proxies will not, and
// that is worth knowing if this ever fails in an environment where it worked
// locally. Template registration and send are ordinary POSTs.
func (a *AirtelRCS) call(ctx context.Context, method, path string, query url.Values, payload any) (airtelEnvelope, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return airtelEnvelope{}, notSent(err)
		}
		body = bytes.NewReader(encoded)
	}

	endpoint := strings.TrimRight(a.BaseURL, "/") + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return airtelEnvelope{}, notSent(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Basic "+a.AuthToken)

	response, err := a.client().Do(request)
	if err != nil {
		return airtelEnvelope{}, fmt.Errorf("airtel rcs: %w", err)
	}
	defer response.Body.Close()

	// 429 is the one status worth naming. Airtel allows 40 TPS per customer id
	// by default, and a caller that cannot tell throttling from a malformed
	// request will retry the wrong things and back off from the right ones.
	//
	// Two different things arrive as 429 (RCS API document v2.1): Airtel's
	// own gateway limit, {"message":"API rate limit exceeded"} (p.66), which
	// clears in a second and is retried; and Google's RESOURCE_EXHAUSTED
	// passed through (p.67), "quotas associated with reputation model and
	// business times in India" — the agent's 28-day reach cap or the
	// 7am-10pm promotional window, which no retry within hours can clear. The
	// second is a refusal of this message, so it is not reported as throttling.
	if response.StatusCode == http.StatusTooManyRequests {
		var envelope airtelEnvelope
		_ = json.NewDecoder(response.Body).Decode(&envelope)
		if text := strings.ToUpper(envelope.Message); strings.Contains(text, "RESOURCE_EXHAUSTED") ||
			strings.Contains(text, "QUOTA") {
			return airtelEnvelope{}, airtelError{status: response.StatusCode, message: envelope.Message}
		}
		return airtelEnvelope{}, rcsThrottle{after: retryAfter(response.Header, time.Now())}
	}

	var envelope airtelEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return airtelEnvelope{}, airtelError{status: response.StatusCode,
			message: "unreadable body: " + err.Error()}
	}

	// success is authoritative, not the HTTP status: Airtel's documented error
	// bodies carry code 400 in JSON, and relying on the transport status alone
	// would let one through as an empty success.
	if !envelope.Success || response.StatusCode < 200 || response.StatusCode >= 300 {
		return airtelEnvelope{}, airtelError{status: response.StatusCode, message: envelope.Message}
	}
	return envelope, nil
}

// isAirtelUnreachable recognises the wrapped Google NOT_FOUND that Airtel
// returns for a handset their agent cannot reach — either the handset has no
// RCS, or the agent has not launched on that subscriber's carrier.
//
// Matching on the message text is not something to be proud of. Airtel gives
// no distinguishing code for it: the envelope says 400 and "Validation Error"
// for a malformed number and for an unreachable one alike, and the only thing
// separating them is the Google error they pass through verbatim. The
// alternative is reporting every non-RCS handset as a system failure, which is
// worse. Revisit if Airtel ever gives this its own code.
func isAirtelUnreachable(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "404 Not Found") ||
		strings.Contains(message, "NOT_FOUND") ||
		strings.Contains(message, "has not launched on the user's carrier")
}

// Name is the Connector interface's word for what Vendor() already answers.
// Kept as a one-line delegation rather than a second literal so the two can
// never drift.
func (a *AirtelRCS) Name() string { return a.Vendor() }

func (a *AirtelRCS) Health(ctx context.Context) Health {
	if !a.sendConfigured() {
		return Health{Healthy: false, Detail: "airtel rcs: credentials are incomplete"}
	}
	// Deliberately not a live call. Airtel publishes no health endpoint, and
	// spending a capability check against a real handset every time something
	// asks whether the process is up would bill for a status page.
	return Health{Healthy: true, Detail: "airtel rcs: configured"}
}

// sendConfigured is stricter than the capability check's own guard: templates
// and sends need the account identifiers that capability discovery does not.
func (a *AirtelRCS) sendConfigured() bool {
	return a.BaseURL != "" && a.AuthToken != "" &&
		a.CustomerID != "" && a.SubAccountID != ""
}

// account is the three identifiers every non-capability Airtel call repeats.
// Two are the deployment's Airtel IQ account; the third is the customer's own
// agent and arrives with the call.
func (a *AirtelRCS) account(agentID string) map[string]any {
	return map[string]any{
		"customerId":   a.CustomerID,
		"subAccountId": a.SubAccountID,
		"agentId":      agentID,
	}
}

func (a *AirtelRCS) RegisterTemplate(ctx context.Context, agentID string, spec RCSTemplateSpec) (RCSTemplateRegistration, error) {
	if !a.sendConfigured() {
		return RCSTemplateRegistration{}, ErrRCSNotConfigured
	}
	if agentID == "" {
		return RCSTemplateRegistration{}, ErrRCSNoAgent
	}
	// Checked here rather than only at the API layer so a caller that reaches
	// this connector any other way still cannot spend a 24-hour review on
	// something countable.
	if err := ValidateAirtelTemplate(spec); err != nil {
		return RCSTemplateRegistration{}, err
	}

	body := a.account(agentID)
	body["templateName"] = spec.Name
	// Only the text shape is modelled. Submitting a card as TEXT would have
	// Airtel store and approve something that is not the template Relay holds.
	body["templateCategory"] = "TEXT"
	body["templateUseCase"] = spec.UseCase
	body["createdBy"] = spec.SubmittedBy
	body["updatedBy"] = spec.SubmittedBy
	body["templateData"] = map[string]any{
		"text": RenderAirtelText(spec.Text, spec.Variables),
	}
	if spec.TTL > 0 {
		body["ttl"] = spec.TTL
	}

	envelope, err := a.call(ctx, http.MethodPost,
		"/rcs-content-manager/v1/rcs/template", nil, body)
	if err != nil {
		return RCSTemplateRegistration{}, err
	}
	if envelope.RCSTemplate == nil || envelope.RCSTemplate.TemplateID == "" {
		// Without an id there is nothing to send against and nothing for the
		// approval webhook to match on later, so a "success" that omits it is
		// a failure however Airtel labelled it.
		return RCSTemplateRegistration{}, fmt.Errorf(
			"airtel rcs: template accepted but no templateId returned")
	}
	return RCSTemplateRegistration{
		CarrierTemplateID: envelope.RCSTemplate.TemplateID,
		Status:            normaliseCarrierTemplateStatus(envelope.RCSTemplate.TemplateStatus),
		RejectionReason:   envelope.RCSTemplate.RejectionReason,
	}, nil
}

func (a *AirtelRCS) TemplateStatus(ctx context.Context, agentID, carrierTemplateID string) (RCSTemplateRegistration, error) {
	if !a.sendConfigured() {
		return RCSTemplateRegistration{}, ErrRCSNotConfigured
	}
	if agentID == "" {
		return RCSTemplateRegistration{}, ErrRCSNoAgent
	}

	query := url.Values{}
	query.Set("customerId", a.CustomerID)
	query.Set("subAccountId", a.SubAccountID)
	query.Set("agentId", agentID)
	query.Set("templateId", carrierTemplateID)

	envelope, err := a.call(ctx, http.MethodGet,
		"/rcs-content-manager/v1/rcs/template", query, nil)
	if err != nil {
		return RCSTemplateRegistration{}, err
	}
	if envelope.RCSTemplate == nil {
		return RCSTemplateRegistration{}, fmt.Errorf(
			"airtel rcs: no template returned for %s", carrierTemplateID)
	}
	return RCSTemplateRegistration{
		CarrierTemplateID: envelope.RCSTemplate.TemplateID,
		Status:            normaliseCarrierTemplateStatus(envelope.RCSTemplate.TemplateStatus),
		RejectionReason:   envelope.RCSTemplate.RejectionReason,
	}, nil
}

// Submit sends one message per submission — Airtel documents no batch send
// endpoint, so the batching in the Connector interface is satisfied here rather
// than on the wire.
//
// Concurrency is capped well under the default 40 TPS. Exceeding it earns a 429
// for the whole customer id, which would take down every tenant's sending on
// this deployment, not just the campaign that caused it. Behind the RCSRouter
// the account's limiter and in-flight slots do this instead (SendOne).
func (a *AirtelRCS) Submit(ctx context.Context, submissions []Submission) ([]Receipt, error) {
	if !a.sendConfigured() {
		return nil, ErrRCSNotConfigured
	}
	return submitEach(ctx, a.submitOne, submissions)
}

func (a *AirtelRCS) submitOne(ctx context.Context, submission Submission) Receipt {
	if submission.CarrierTemplateID == "" {
		// Airtel refuses a free-form send outside an open conversation, so this
		// is not a case worth attempting and discovering at the gateway.
		return Receipt{
			MessageID: submission.MessageID,
			Accepted:  false,
			ErrorCode: "template_not_registered",
		}
	}
	if submission.AgentID == "" {
		// Airtel rejects an empty agentId outright. Refusing here names the
		// real cause — this sender has no agent launched on Airtel — instead of
		// spending a round trip to be told a mandatory parameter was null.
		return Receipt{
			MessageID: submission.MessageID,
			Accepted:  false,
			ErrorCode: "agent_not_resolved",
		}
	}

	body := a.account(submission.AgentID)
	body["msisdn"] = submission.Msisdn
	body["templateId"] = submission.CarrierTemplateID
	// Airtel wants the values alone, in the template's own order. The names
	// travel with them only so Vi can use the same submission.
	if len(submission.TemplateVariables) > 0 {
		values := make([]string, 0, len(submission.TemplateVariables))
		for _, variable := range submission.TemplateVariables {
			values = append(values, variable.Value)
		}
		body["templateVariableData"] = map[string]any{"textVariables": values}
	}
	if submission.TTLSeconds > 0 {
		body["ttl"] = submission.TTLSeconds
	}

	envelope, err := a.call(ctx, http.MethodPost,
		"/conversation-message-acceptor/v1/rcs/message/send", nil, body)
	if errors.Is(err, ErrRCSThrottled) {
		return throttledReceipt(submission.MessageID, throttleWait(err))
	}
	if err != nil {
		return Receipt{
			MessageID: submission.MessageID,
			Accepted:  false,
			ErrorCode: airtelSendErrorCode(err),
		}
	}
	// INITIATED means Airtel took it, not that a handset received it. Delivery
	// arrives later on the webhook, which is why this sets no delivered flag.
	return Receipt{
		MessageID:  submission.MessageID,
		Accepted:   true,
		CarrierRef: envelope.MessageRequestID,
	}
}

// airtelError is an answer from Airtel's gateway that was not a success: its
// HTTP status and the message it gave, if any.
type airtelError struct {
	status  int
	message string
}

func (e airtelError) Error() string {
	return fmt.Sprintf("airtel rcs: http %d: %s", e.status, e.message)
}

// airtelSendErrorCode turns a failed send into a code a ledger can hold and a
// screen can group by.
func airtelSendErrorCode(err error) string {
	if errors.Is(err, ErrRCSThrottled) {
		return RCSThrottled
	}
	var answer airtelError
	if !errors.As(err, &answer) {
		// No answer at all. Refused only if it provably never left; otherwise
		// Airtel may have accepted it (SubmitTimeout keeps the hold).
		return rcsSendFailure(err)
	}
	if code := airtelErrorCode(answer.message); code != "" {
		return code
	}
	switch answer.status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "carrier_unauthorized"
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType:
		return "platform_request_invalid"
	case http.StatusRequestTimeout:
		// Airtel's gateway never received the whole request.
		return "carrier_unreachable"
	case 499, http.StatusGatewayTimeout:
		// Airtel's upstream was still working on it: it may yet be accepted.
		return SubmitTimeout
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable:
		return "carrier_unavailable"
	}
	return "carrier_rejected"
}

// airtelErrorCode names the failure in one of Airtel IQ's documented messages
// (RCS API document, "IQ Validation Errors" 1-21, and Google's NOT_FOUND they
// pass through), or returns "" for one it does not know. Airtel gives these as
// sentences, not codes, in the send answer and in an INTERNAL_ERROR webhook
// alike, so this is text matching. The carrier's sentence is never returned:
// it can quote the agent id, and codes reach tenant screens.
func airtelErrorCode(message string) string {
	text := strings.ToLower(message)
	has := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(text, part) {
				return true
			}
		}
		return false
	}
	switch {
	case text == "":
		return ""
	case has("rcs is not enabled for this customer"): // 5: our Airtel account, not the phone
		return "rcs_account_not_enabled"
	case has("not linked with this subaccountid"): // 6
		return "rcs_agent_not_linked"
	case has("agent is not launched"): // 7
		return "agent_not_launched"
	case has("free flow messages have been limited"): // 8
		return "conversation_required"
	case has("template not found"): // 9
		return "template_not_registered"
	case has("template is not active"): // 10
		return "template_not_approved"
	case has("invalid template category"): // 11
		return "template_category_invalid"
	case has("cannot be greater than 30"): // 15
		return "template_variable_too_long"
	case has("mediaid or mediaurl", "invalid url provided for media"): // 16-18
		return "template_media_invalid"
	case has("suggested action variables", "action url variables"): // 20-21
		return "template_action_url_invalid"
	case has("variable data not provided", "values for all the variables"): // 12-14, 19
		return "template_variables_invalid"
	case has("invalid phone number", "phone number parse error"): // 3-4
		return "invalid_recipient"
	case has("mandatory request parameter", "either message content or templateid"): // 1-2
		return "platform_request_invalid"
	case has("resource_exhausted", "quota"): // Google's agent quota, p.67
		return "agent_quota_exhausted"
	case has("communication blocked", "opted out"): // Google 650
		return "recipient_opted_out"
	case has("404 not found", "not_found", "has not launched on the user's carrier"):
		return "unreachable_handset"
	}
	return ""
}

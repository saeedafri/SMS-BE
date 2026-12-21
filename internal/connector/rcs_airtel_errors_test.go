package connector

import (
	"errors"
	"fmt"
	"net"
	"testing"
)

// Every failure Airtel IQ documents for a send (RCS API document, "IQ
// Validation Errors" 1-21 and its standard API codes) gets a code a customer
// can act on, and "RCS is not enabled for this customer" is our account, not
// the recipient's phone.
func TestEveryDocumentedAirtelSendFailureHasItsOwnCode(t *testing.T) {
	sentence := func(message string) error { return airtelError{status: 400, message: message} }
	for _, tc := range []struct {
		err  error
		want string
	}{
		{sentence("Validation Error - Mandatory Request Parameter(s) cannot be null!"), "platform_request_invalid"},
		{sentence("Either message content or templateId is required for sending message!!"), "platform_request_invalid"},
		{sentence("Validation Error - Invalid Phone Number!"), "invalid_recipient"},
		{sentence("Phone Number Parse Error. The string supplied did not seem to be a phone number."), "invalid_recipient"},
		{sentence("RCS is not enabled for this customer!!"), "rcs_account_not_enabled"},
		{sentence("This agentId is not linked with this subAccountId!!"), "rcs_agent_not_linked"},
		{sentence("Agent is not launched yet. Only launched agents can send messages!!"), "agent_not_launched"},
		{sentence("Free Flow Messages have been limited for this agent. Only Template Messages can be sent until a conversation is initiated!"), "conversation_required"},
		{sentence("Template not found for provided templateId"), "template_not_registered"},
		{sentence("Template is not active/approved!!"), "template_not_approved"},
		{sentence("Invalid Template Category encountered!!"), "template_category_invalid"},
		{sentence("Variable data not provided!!"), "template_variables_invalid"},
		{sentence("Values for all the variables not provided!!"), "template_variables_invalid"},
		{sentence("Variable length cannot be greater than 30 characters!!"), "template_variable_too_long"},
		{sentence("Either mediaId or mediaUrl is required for this template/card!!"), "template_media_invalid"},
		{sentence("Invalid URL provided for media!!"), "template_media_invalid"},
		{sentence("Values for all the suggested action variables not provided!!"), "template_action_url_invalid"},
		{sentence("Invalid URLs provided for action url variables!!"), "template_action_url_invalid"},
		{sentence("Failed to fetch capabilities: 404 Not Found ... \"status\" : \"NOT_FOUND\""), "unreachable_handset"},
		{airtelError{status: 401, message: "Unauthorized"}, "carrier_unauthorized"},
		{airtelError{status: 403, message: "You cannot consume this service"}, "carrier_unauthorized"},
		{airtelError{status: 404, message: "no Route matched with those values"}, "platform_request_invalid"},
		{airtelError{status: 415, message: "Unsupported Media Type"}, "platform_request_invalid"},
		// 499 and 504: Airtel's upstream was still working on it, so it may yet be accepted.
		{airtelError{status: 499, message: "unreadable body: EOF"}, SubmitTimeout},
		{airtelError{status: 504, message: "The upstream server is timing out"}, SubmitTimeout},
		{airtelError{status: 408, message: "Request timeout"}, "carrier_unreachable"},
		{airtelError{status: 503, message: "Service unavailable"}, "carrier_unavailable"},
		{airtelError{status: 400, message: "Bad request"}, "carrier_rejected"},
		// A reset after the request was written: it may have been accepted.
		{fmt.Errorf("airtel rcs: %w", errors.New("connection reset")), SubmitTimeout},
		// Failed before anything left: safe to refuse at once.
		{fmt.Errorf("airtel rcs: %w", &net.OpError{Op: "dial", Err: errors.New("connection refused")}), "carrier_unreachable"},
		{fmt.Errorf("airtel rcs: %w", &net.DNSError{Err: "no such host", Name: "iqconversation.airtel.in"}), "carrier_unreachable"},
		{notSent(errors.New("could not encode")), "carrier_unreachable"},
		{ErrRCSThrottled, "carrier_throttled"},
	} {
		if got := airtelSendErrorCode(tc.err); got != tc.want {
			t.Errorf("%v = %q, want %q", tc.err, got, tc.want)
		}
	}
}

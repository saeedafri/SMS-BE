package connector

import (
	"crypto/tls"
	"errors"
	"net"
)

// SubmitTimeout is the receipt code for a send whose outcome is unknown: the
// request may have reached the carrier, but no answer came back. It is the code
// SMPP uses for a submit written and never answered (smpp.go), and the send path
// treats both the same way (sending.outcomeOf): the message stays submitted with
// its hold, and otherwise the reconciler expires it and releases the hold. It is
// never refunded at once and never sent again, because the carrier may already
// be delivering it.
//
// Whether a later delivery report can settle it depends on who chose the
// carrier's message id, because the report quotes that id and nothing else:
//
//   - Jio, Vi and Google take Relay's own message id (the messageId query
//     parameter). The lost reply's receipt still carries it (unanswered), the
//     send path records it as the message's ref (sending.refsFor), and the
//     delivery webhook settles the submitted message straight to delivered or
//     undelivered (messaging.legalTransitions).
//   - Airtel (messageRequestId) and TrustSignal (transaction_id) issue their
//     own id, and it was in the reply that was lost. Neither send API accepts
//     an id of ours (Airtel IQ RCS API v2.1 pp.29-30), and their webhooks
//     name the message by that id alone, so the report cannot be matched: the
//     message expires and is refunded, and the receipt is logged as matching
//     no message. Matching on number, template and time instead could charge
//     the wrong message of two sent to one person, so it is not attempted.
//   - SMPP: the operator issues the id in submit_sm_resp. A late response
//     still settles it (connector.LateSubmit); a lost one cannot be matched.
//
// Before this, every RCS transport error was refused as carrier_unreachable and
// refunded. Under load a reply that is late or lost is common: on the 4-vCPU
// load test (documentation/rcs-real-capacity/REPORT.md, 21 Dec 2026) 10,700 of
// 10 lakh messages the carrier had accepted were refunded as unreachable, and
// 6,209 of their delivery reports then "matched no message".
const SubmitTimeout = "SUBMIT_TIMEOUT"

// notSentError marks a failure that happened before the request left this
// process (an access-token fetch, encoding the body, building the request), so
// the carrier cannot have the message and refusing it at once is safe.
type notSentError struct{ err error }

func (e notSentError) Error() string { return e.err.Error() }
func (e notSentError) Unwrap() error { return e.err }

// notSent wraps err as a failure before sending; nil stays nil.
func notSent(err error) error {
	if err == nil {
		return nil
	}
	return notSentError{err: err}
}

// neverSent reports whether a send failed before any byte of the request could
// reach the carrier: our own pre-send steps, a DNS failure, a failed dial, or a
// TLS handshake that did not complete. Anything else (a timeout waiting for the
// answer, a connection reset or closed after writing) may have been accepted.
func neverSent(err error) bool {
	var before notSentError
	if errors.As(err, &before) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return true
	}
	var alert tls.AlertError
	if errors.As(err, &alert) {
		return true
	}
	var header tls.RecordHeaderError
	return errors.As(err, &header)
}

// unanswered is the receipt for a send that got no HTTP answer, given its
// code (rcsSendFailure, or a vendor's own reading of the error). relayID is the
// id Relay sent as the carrier's message id, empty where the carrier issues
// its own: on an unknown outcome it is kept as the CarrierRef, because the
// delivery report will quote it and it is the only way back to the message.
// A send that provably never left has no ref: nothing will report on it.
func unanswered(messageID, code, relayID string) Receipt {
	receipt := Receipt{MessageID: messageID, ErrorCode: code}
	if code == SubmitTimeout {
		receipt.CarrierRef = relayID
	}
	return receipt
}

// rcsSendFailure is the receipt code for a send that got no HTTP answer.
func rcsSendFailure(err error) string {
	if neverSent(err) {
		return "carrier_unreachable"
	}
	return SubmitTimeout
}

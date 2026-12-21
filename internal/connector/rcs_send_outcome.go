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
// its hold, a late delivery report settles it, and otherwise the reconciler
// expires it and releases the hold. It is never refunded at once and never sent
// again, because the carrier may already be delivering it.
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

// rcsSendFailure is the receipt code for a send that got no HTTP answer.
func rcsSendFailure(err error) string {
	if neverSent(err) {
		return "carrier_unreachable"
	}
	return SubmitTimeout
}

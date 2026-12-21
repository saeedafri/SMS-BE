package connector

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A carrier that read the whole request and then dropped the connection may
// have accepted the message: the send is unknown, kept with its hold
// (SubmitTimeout), never refused and refunded. This is the case the 4-vCPU load
// test hit 10,700 times (documentation/rcs-real-capacity/REPORT.md).
func TestARCSSendWhoseAnswerIsLostIsKeptNotRefunded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("no hijacker")
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			t.Fatal(err)
		}
		conn.Close() // took the request, never answered
	}))
	defer server.Close()
	ts := &TrustsignalRCS{BaseURL: server.URL, APIKey: "k", HTTP: server.Client()}
	receipt := ts.submitOne(context.Background(), Submission{MessageID: "m1", Msisdn: "+919800000000",
		CarrierTemplateID: "tmpl", AgentID: "bot"})
	if receipt.Accepted || receipt.ErrorCode != SubmitTimeout {
		t.Fatalf("receipt = %+v, want an unknown outcome (%s)", receipt, SubmitTimeout)
	}
}

// A send that timed out waiting for the answer is unknown too.
func TestARCSSendThatTimesOutAfterSendingIsKept(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 50 * time.Millisecond
	ts := &TrustsignalRCS{BaseURL: server.URL, APIKey: "k", HTTP: client}
	receipt := ts.submitOne(context.Background(), Submission{MessageID: "m2", Msisdn: "+919800000000",
		CarrierTemplateID: "tmpl", AgentID: "bot"})
	if receipt.ErrorCode != SubmitTimeout {
		t.Fatalf("receipt = %+v, want %s", receipt, SubmitTimeout)
	}
}

// Nothing listening: the request never left, so refusing (and refunding) at
// once is right.
func TestARCSSendThatCouldNotConnectIsRefused(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	ts := &TrustsignalRCS{BaseURL: "http://" + address, APIKey: "k", HTTP: &http.Client{Timeout: 2 * time.Second}}
	receipt := ts.submitOne(context.Background(), Submission{MessageID: "m3", Msisdn: "+919800000000",
		CarrierTemplateID: "tmpl", AgentID: "bot"})
	if receipt.Accepted || receipt.ErrorCode != "carrier_unreachable" {
		t.Fatalf("receipt = %+v, want carrier_unreachable", receipt)
	}
}

// hangUp reads nothing more and closes the connection without an answer: the
// carrier took the request and the reply was lost.
func hangUp(w http.ResponseWriter) {
	if hijacker, ok := w.(http.Hijacker); ok {
		if conn, _, err := hijacker.Hijack(); err == nil {
			conn.Close()
		}
	}
}

// Where Relay chose the carrier's message id (Jio, Vi and Google take ours), a
// lost reply still names it: the delivery webhook will quote that id back, and
// it is the only way the message can be found and settled. Bug 1 of the
// 21 Dec 2026 audit: the receipt carried no ref, the webhook matched nothing,
// and the delivered message was refunded after 48 hours.
func TestALostRCSReplyKeepsTheIDRelayChose(t *testing.T) {
	jio := jioStub(t, &fakeJio{send: func(w http.ResponseWriter, r *http.Request) { hangUp(w) }})
	var tokens int32
	vi := viStub(t, &tokens, func(w http.ResponseWriter, r *http.Request) { hangUp(w) })
	google := startFakeGoogle(t)
	google.lost = true
	googleRBM := google.adapter(t)

	for name, send := range map[string]func(context.Context, Submission) Receipt{
		"jio": jio.submitOne, "vi": vi.submitOne, "google": googleRBM.submitOne,
	} {
		submission := jioSubmission()
		submission.Msisdn, submission.CarrierTemplateID = "+919820000001", "tmpl"
		if name == "google" {
			submission.AgentID = "relay_agent@rbm.goog"
		}
		receipt := send(context.Background(), submission)
		if receipt.Accepted || receipt.ErrorCode != SubmitTimeout {
			t.Errorf("%s: receipt = %+v, want an unknown outcome (%s)", name, receipt, SubmitTimeout)
			continue
		}
		if receipt.CarrierRef != submission.MessageID {
			t.Errorf("%s: CarrierRef = %q, want the id Relay sent (%s)", name, receipt.CarrierRef, submission.MessageID)
		}
	}
}

// Airtel and TrustSignal issue their own ids, in the reply that was lost.
// Nothing is invented in its place: the message stays submitted and, unless a
// late answer comes, the reconciler expires and refunds it.
func TestALostReplyFromACarrierThatIssuesItsOwnIDHasNoRef(t *testing.T) {
	airtel := airtelSendStub(t, func(w http.ResponseWriter, r *http.Request) { hangUp(w) })
	ts := &TrustsignalRCS{BaseURL: airtel.BaseURL, APIKey: "k", HTTP: airtel.HTTP}
	submission := Submission{MessageID: "m9", Msisdn: "+919800000000", CarrierTemplateID: "tmpl", AgentID: "bot"}
	for name, receipt := range map[string]Receipt{
		"airtel":      airtel.submitOne(context.Background(), submission),
		"trustsignal": ts.submitOne(context.Background(), submission),
	} {
		if receipt.ErrorCode != SubmitTimeout || receipt.CarrierRef != "" {
			t.Errorf("%s: receipt = %+v, want %s with no ref", name, receipt, SubmitTimeout)
		}
	}
}

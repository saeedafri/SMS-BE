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

package connector

import (
	"testing"

	"github.com/linxGnu/gosmpp/data"
	"github.com/linxGnu/gosmpp/pdu"
)

func deliverSM(t *testing.T, esm byte, from, to, text string, coding data.Encoding) *pdu.DeliverSM {
	t.Helper()
	d := pdu.NewDeliverSM().(*pdu.DeliverSM)
	d.EsmClass = esm
	_ = d.SourceAddr.SetAddress(from)
	_ = d.DestAddr.SetAddress(to)
	message, err := pdu.NewShortMessageWithEncoding(text, coding)
	if err != nil {
		t.Fatal(err)
	}
	d.Message = message
	return d
}

func recordingBind() (*SMPPBind, *[]DeliveryReport, *[]InboundSMS) {
	var reports []DeliveryReport
	var inbound []InboundSMS
	b := &SMPPBind{config: SMPPConfig{Carrier: "VIDEOCON"}, events: SMPPEvents{
		Report:  func(r DeliveryReport) { reports = append(reports, r) },
		Inbound: func(m InboundSMS) { inbound = append(inbound, m) },
	}}
	return b, &reports, &inbound
}

// P1-2. A handset's reply is a deliver_sm without the receipt bit. It used to be
// acknowledged and thrown away.
func TestAHandsetReplyBecomesAnInboundMessage(t *testing.T) {
	b, reports, inbound := recordingBind()
	resp, closing := b.handle(deliverSM(t, 0x00, "919876501234", "TEXTFI", "STOP", data.GSM7BIT))
	if resp == nil || closing {
		t.Fatalf("a reply must be acknowledged and keep the bind: resp=%v closing=%v", resp, closing)
	}
	if len(*reports) != 0 {
		t.Errorf("a reply was treated as a delivery receipt: %+v", *reports)
	}
	if len(*inbound) != 1 {
		t.Fatalf("inbound events = %d, want 1", len(*inbound))
	}
	got := (*inbound)[0]
	if got.Carrier != "VIDEOCON" || got.From != "919876501234" || got.To != "TEXTFI" || got.Text != "STOP" {
		t.Errorf("inbound = %+v", got)
	}
}

// Hindi replies arrive UCS-2 and must reach the inbox as text, not bytes.
func TestAUnicodeReplyIsDecoded(t *testing.T) {
	b, _, inbound := recordingBind()
	b.handle(deliverSM(t, 0x00, "919876501234", "TEXTFI", "रोकें", data.UCS2))
	if len(*inbound) != 1 || (*inbound)[0].Text != "रोकें" {
		t.Fatalf("inbound = %+v, want the Devanagari text", *inbound)
	}
}

// No regression: a receipt still settles and is not also an inbound message.
func TestAReceiptIsStillAReceipt(t *testing.T) {
	b, reports, inbound := recordingBind()
	b.handle(deliverSM(t, 0x04, "919876501234", "TEXTFI",
		"id:77 sub:001 dlvrd:001 submit date:2609131200 done date:2609131201 stat:DELIVRD err:000 text:x", data.GSM7BIT))
	if len(*reports) != 1 || (*reports)[0].CarrierRef != "77" {
		t.Fatalf("reports = %+v, want the receipt for 77", *reports)
	}
	if len(*inbound) != 0 {
		t.Errorf("a receipt was also reported as a reply: %+v", *inbound)
	}
}

// SMPP 3.4 Appendix B and Table 5-6: ACCEPTD and ENROUTE say where a message
// is, not how it ended. Bug 3 of the 21 Dec 2026 audit: they were settled as
// failures, refunding a message whose DELIVRD was still to come. They are
// acknowledged (an unanswered deliver_sm is resent forever) and settle nothing.
func TestAnIntermediateReceiptIsAcknowledgedAndSettlesNothing(t *testing.T) {
	for _, stat := range []string{"ACCEPTD", "ENROUTE", "enroute"} {
		b, reports, inbound := recordingBind()
		acked := false
		b.events.ReportAck = func(DeliveryReport, func()) { acked = true }
		resp, closing := b.handle(deliverSM(t, 0x04, "919876501234", "TEXTFI",
			"id:78 sub:001 dlvrd:000 submit date:2609131200 done date:2609131201 stat:"+stat+" err:000 text:x",
			data.GSM7BIT))
		if resp == nil || closing {
			t.Errorf("%s: resp=%v closing=%v, want it answered at once", stat, resp, closing)
		}
		if len(*reports) != 0 || acked || len(*inbound) != 0 {
			t.Errorf("%s: reports %+v, logged %v, inbound %+v; want nothing", stat, *reports, acked, *inbound)
		}
	}
}

// The other kind of intermediate notice: esm_class message type 1000
// (0x20, SMPP 3.4 §5.2.12). It lacks the receipt bit, and used to be filed in
// the inbox as a person's reply.
func TestAnIntermediateNotificationIsNotAReply(t *testing.T) {
	b, reports, inbound := recordingBind()
	resp, _ := b.handle(deliverSM(t, 0x20, "919876501234", "TEXTFI",
		"id:79 sub:001 dlvrd:000 submit date:2609131200 done date:2609131201 stat:ENROUTE err:000 text:x",
		data.GSM7BIT))
	if resp == nil {
		t.Error("an intermediate notification must be acknowledged")
	}
	if len(*reports) != 0 || len(*inbound) != 0 {
		t.Errorf("reports %+v, inbound %+v; want nothing", *reports, *inbound)
	}
}

package connector

import (
	"testing"
	"time"

	"github.com/linxGnu/gosmpp/data"
	"github.com/linxGnu/gosmpp/pdu"
)

// Whatever shape a receipt has, storing it compactly and expanding it again
// gives back the carrier's exact bytes, and a standard receipt is stored as
// nothing at all.
func TestACompactedReceiptExpandsToTheCarriersExactBytes(t *testing.T) {
	const text = "Your order 4471902 has shipped and will arrive Monday"
	const hindi = "नमस्ते आपका ऑर्डर भेज दिया गया है"
	for _, c := range []struct {
		name, raw, text string
		otp             bool
		stored          bool // kept verbatim
	}{
		{"standard delivered", "id:4471902 sub:001 dlvrd:001 submit date:2609291000 done date:2609291001 stat:DELIVRD err:000 text:Your order 4471902 h", text, false, false},
		{"standard undelivered", "id:77 sub:001 dlvrd:000 submit date:2609131200 done date:2609131405 stat:UNDELIV err:001 text:Your order 4471902 h", text, false, false},
		{"seconds in the dates", "id:9A0F sub:001 dlvrd:001 submit date:260929100007 done date:260929100013 stat:DELIVRD err:000 text:Your order 4471902 h", text, false, false},
		{"seconds layout that happens to land on :00", "id:9A0F sub:001 dlvrd:001 submit date:260929100000 done date:260929100100 stat:DELIVRD err:000 text:Your order 4471902 h", text, false, true},
		{"short text", "id:5 sub:001 dlvrd:001 submit date:2609291000 done date:2609291000 stat:DELIVRD err:000 text:Hi", "Hi", false, false},
		{"unicode text cut at 20 characters", "id:5 sub:001 dlvrd:001 submit date:2609291000 done date:2609291000 stat:DELIVRD err:000 text:" + string([]rune(hindi)[:20]), hindi, false, false},
		{"one-time code, text blanked", "id:6 sub:001 dlvrd:001 submit date:2609291000 done date:2609291000 stat:DELIVRD err:000 text:Your OTP is 4821", "", true, false},
		{"lower-case stat", "id:7 sub:001 dlvrd:001 submit date:2609291000 done date:2609291000 stat:delivrd err:000 text:Your order 4471902 h", text, false, true},
		{"extra vendor field", "id:8 sub:001 dlvrd:001 submit date:2609291000 done date:2609291000 stat:DELIVRD err:000 text:Your order 4471902 h tlv:abc", text, false, true},
		{"text the carrier re-encoded", "id:9 sub:001 dlvrd:001 submit date:2609291000 done date:2609291000 stat:DELIVRD err:000 text:Y?ur order 4471902 h", text, false, true},
		{"multipart sub count", "id:10 sub:002 dlvrd:002 submit date:2609291000 done date:2609291000 stat:DELIVRD err:000 text:Your order 4471902 h", text, false, true},
		{"no dates", "id:11 stat:DELIVRD err:000", text, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			receipt := pdu.NewDeliverSM().(*pdu.DeliverSM)
			receipt.EsmClass = 0x04
			receipt.Message, _ = pdu.NewShortMessageWithEncoding(c.raw, data.UCS2)
			report, ok := parseDeliveryReceipt(receipt)
			if !ok {
				t.Fatal("receipt not parsed")
			}
			raw := report.Raw
			if c.otp {
				raw = BlankReceiptText(raw)
			}
			stored := CompactReceipt(raw, report.CarrierRef, report.Stat, report.ReceiptErr,
				report.SubmittedAt, report.DoneAt, c.text)
			if (stored != "") != c.stored {
				t.Fatalf("stored %q; want verbatim=%v", stored, c.stored)
			}
			back := ExpandReceipt(stored, report.CarrierRef, report.Stat, report.ReceiptErr,
				report.SubmittedAt, report.DoneAt, c.text)
			if back != raw {
				t.Fatalf("expanded %q\n         want %q", back, raw)
			}
		})
	}
}

// A webhook channel has no raw receipt: nothing to compact, nothing invented.
func TestAnAbsentReceiptStaysAbsent(t *testing.T) {
	if got := CompactReceipt("", "1", "DELIVRD", "000", testTime(), testTime(), "x"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func testTime() time.Time { return time.Date(2026, 9, 29, 4, 30, 0, 0, time.UTC) }

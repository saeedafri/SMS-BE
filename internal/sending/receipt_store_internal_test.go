package sending

import (
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/store"
)

// A standard SMPP receipt is stored empty, because the row rebuilds it; one in
// any other shape is stored verbatim; a one-time code's is blanked first. In
// every case the operator gets back the bytes the carrier sent (less an OTP).
func TestASettledReceiptIsStoredOnlyWhenTheRowCannotRebuildIt(t *testing.T) {
	ref, text := "4471902", "Your order 4471902 has shipped"
	submitted := time.Date(2026, 9, 29, 4, 30, 0, 0, time.UTC)
	done := submitted.Add(time.Minute)
	standard := connector.ReceiptLine(ref, "DELIVRD", "000", submitted, done, text)
	for _, c := range []struct {
		name, raw, want string
		otp, verbatim   bool
	}{
		{"standard", standard, standard, false, false},
		{"other shape", standard + " tlv:1", standard + " tlv:1", false, true},
		{"one-time code", standard, connector.BlankReceiptText(standard), true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			record := store.MessageRecord{CarrierRef: &ref, RenderedText: &text, OTP: c.otp}
			if c.otp {
				record.RenderedText = nil // a code's text is never stored
			}
			applyReceipt(&record, connector.DeliveryReport{Stat: "DELIVRD", ReceiptErr: "000",
				SubmittedAt: submitted, DoneAt: done, Raw: c.raw})
			if record.DLRRaw == nil {
				t.Fatal("dlr_raw is NULL; NULL means no receipt at all")
			}
			if (*record.DLRRaw != "") != c.verbatim {
				t.Fatalf("stored %q, want verbatim=%v", *record.DLRRaw, c.verbatim)
			}
			var renderedText string
			if record.RenderedText != nil {
				renderedText = *record.RenderedText
			}
			got := connector.ExpandReceipt(*record.DLRRaw, ref, *record.DLRStat, *record.DLRErr,
				*record.DLRSubmittedAt, *record.DLRDoneAt, renderedText)
			if got != c.want {
				t.Fatalf("expanded %q, want %q", got, c.want)
			}
		})
	}
}

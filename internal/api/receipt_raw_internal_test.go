package api

import (
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/store"
)

// The operator console's dlr.raw is unchanged in shape and content: rebuilt
// when stored empty, verbatim when stored whole, null when there was none.
func TestTheConsoleShowsTheCarriersReceiptHoweverItWasStored(t *testing.T) {
	ref, text, stat, receiptErr := "77", "Your order has shipped", "UNDELIV", "001"
	submitted := time.Date(2026, 9, 13, 6, 30, 0, 0, time.UTC)
	done := submitted.Add(2 * time.Hour)
	line := connector.ReceiptLine(ref, stat, receiptErr, submitted, done, text)
	record := store.MessageRecord{CarrierRef: &ref, RenderedText: &text, DLRStat: &stat,
		DLRErr: &receiptErr, DLRSubmittedAt: &submitted, DLRDoneAt: &done}

	empty, verbatim := "", "id:77 something else"
	for _, c := range []struct {
		name   string
		stored *string
		want   *string
	}{
		{"rebuilt", &empty, &line},
		{"verbatim", &verbatim, &verbatim},
		{"none", nil, nil},
	} {
		record.DLRRaw = c.stored
		got := dlrOf(record).Raw
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: raw %v, want %v", c.name, got, c.want)
		}
	}
	// Once the content is erased, the rebuilt line's text: is empty too.
	record.DLRRaw, record.RenderedText = &empty, nil
	if got := *dlrOf(record).Raw; got != connector.BlankReceiptText(line) {
		t.Errorf("after erasure: %q", got)
	}
}

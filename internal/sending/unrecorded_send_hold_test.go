package sending_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// An API send held its money and then failed to write its queued row: the
// single-send path and the batch without a journal (no SEND_JOURNAL_DIR, or a
// journal disk that refused the write) kept that money for good, because the
// reconciler finds messages and there was none (review-sendpath-money,
// finding 7). The hold is now recorded in pending_holds, and the sweep gives
// it back exactly once.
func TestAnAPISendWhoseRowNeverLandedGetsItsHoldBack(t *testing.T) {
	for _, batched := range []bool{false, true} {
		name := map[bool]string{false: "sendOne", true: "coalescer without journal"}[batched]
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			before := f.balance()

			broken := *f.service
			broken.Writer = f.failingWriter()
			if batched {
				coalescer := sending.NewCoalescer(func(context.Context) *sending.Service {
					return &sending.Service{DB: f.service.DB, ClickHouse: f.service.ClickHouse,
						Connector: f.service.Connector, Writer: broken.Writer}
				})
				coalescer.Start()
				t.Cleanup(coalescer.Stop)
				broken.Coalescer = coalescer
			}
			if _, err := broken.Send(ctx, f.identity, sending.SendRequest{SenderID: f.senderID,
				TemplateID: &f.templateID, Msisdn: "9876543216", Body: "Hello"}); err == nil {
				t.Fatal("a send whose row could not be written succeeded")
			}
			if held := before - f.balance(); held <= 0 {
				t.Fatalf("held %d: the test never reached the point after the hold", held)
			}

			operator, err := store.OpenOperatorPool(ctx, os.Getenv("TEST_DATABASE_URL"))
			if err != nil {
				t.Fatalf("open operator pool: %v", err)
			}
			t.Cleanup(operator.Close)
			for range 2 { // the second sweep finds nothing left to give back
				if _, err := f.service.ReleaseUnrecordedHolds(ctx, operator, time.Now().Add(time.Second), 1000); err != nil {
					t.Fatalf("release unrecorded holds: %v", err)
				}
			}
			if after := f.balance(); after != before {
				t.Fatalf("balance %d, want %d back: the hold for a message never written is stranded",
					after, before)
			}
		})
	}
}

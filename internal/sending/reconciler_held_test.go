package sending_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// The reconciler's incremental read against real ClickHouse: a slice paged by
// primary key returns each held message exactly once, skips settled ones, and
// reports what it read (review-sendpath-money finding 3).
func TestHeldMessagesPagesASliceOnceInKeyOrder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	// A slice of its own, an hour wide, far enough back to hold no one else's
	// and inside the 365-day TTL, which would drop the rows.
	from := time.Now().UTC().Add(-300 * 24 * time.Hour).Truncate(time.Hour).
		Add(time.Duration(time.Now().UnixNano()%1000) * time.Hour)
	to := from.Add(time.Hour)
	want := map[uuid.UUID]bool{}
	var rows []store.MessageRecord
	for i := range 25 {
		at := from.Add(time.Duration(i%5) * time.Millisecond) // shared created_at: the id breaks ties
		status := "accepted"
		if i%6 == 0 {
			status = "delivered"
		}
		id := uuid.New()
		rows = append(rows, store.MessageRecord{TenantID: f.identity.TenantID, ID: id, Channel: "SMS",
			Country: "IN", SenderHeader: "SENDCO", Msisdn: "919876543210", Status: status,
			FraudFlag: "none", Segments: 1, CostMinor: 12, Currency: "INR", CreatedAt: at, UpdatedAt: at,
			Version: 2})
		if status == "accepted" {
			want[id] = true
		}
	}
	if err := store.InsertMessages(ctx, f.service.ClickHouse, rows); err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]int{}
	var after *store.MessageKey
	var read uint64
	for pages := 0; pages < 20; pages++ {
		page, n, err := store.HeldMessages(ctx, f.service.ClickHouse, from, to, after, 7)
		if err != nil {
			t.Fatal(err)
		}
		read += n
		for _, m := range page {
			got[m.ID]++
		}
		if len(page) < 7 {
			break
		}
		last := page[len(page)-1]
		after = &store.MessageKey{TenantID: last.TenantID, ID: last.ID, CreatedAt: last.CreatedAt}
	}
	for id := range want {
		if got[id] != 1 {
			t.Errorf("held message %s returned %d times, want once", id, got[id])
		}
	}
	if len(got) != len(want) {
		t.Errorf("returned %d messages, want the %d held ones", len(got), len(want))
	}
	if read == 0 {
		t.Error("no rows read reported: the catch-up's budget would never be spent")
	}
}

package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
)

// A flush retried after the server already committed it (Send timed out, the
// rows were in) is stored once: the messages, the events, the campaign counts
// the events feed and the hourly rollup. And a different flush whose rollup
// rows happen to be identical is still counted. Needs migration 014.
func TestARetriedFlushIsStoredOnceAndADifferentOneIsNot(t *testing.T) {
	url := os.Getenv("TEST_CLICKHOUSE_URL")
	if url == "" {
		t.Skip("TEST_CLICKHOUSE_URL not set")
	}
	ctx := context.Background()
	conn, err := OpenClickHouse(ctx, url)
	if err != nil {
		t.Fatalf("open clickhouse: %v", err)
	}
	defer conn.Close()
	w := NewMessageWriter(func(context.Context) (driver.Conn, error) { return conn, nil },
		time.Hour, 1000)

	tenant, campaign := uuid.New(), uuid.New()
	at := time.Now().UTC().Truncate(time.Millisecond)
	write := func() MessageWrite {
		fixture := dedupFixture(tenant, at)
		r := &fixture.Records[0]
		r.CampaignID, r.Channel, r.Country, r.SenderHeader = &campaign, "SMS", "IN", "ACME"
		r.Msisdn, r.FraudFlag, r.Segments, r.Currency, r.CreatedAt = "919876543210", "none", 1, "INR", at
		fixture.Events[0].CampaignID = &campaign
		return fixture
	}

	first := newFlushBatch([]writeRequest{{write: write()}})
	if err := w.flush(ctx, first); err != nil {
		t.Fatalf("flush: %v", err)
	}
	// The client never heard back, so it sends everything again.
	first.landed = [flushTables]bool{}
	if err := w.flush(ctx, first); err != nil {
		t.Fatalf("retry: %v", err)
	}

	count := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := conn.QueryRow(ctx, query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	check := func(stage string, want int64) {
		t.Helper()
		for _, c := range []struct {
			name, query string
		}{
			{"message rows (no FINAL)", `SELECT toInt64(count()) FROM messages WHERE tenant_id = ?`},
			{"event rows", `SELECT toInt64(count()) FROM message_events WHERE tenant_id = ?`},
			{"rollup message_count", `SELECT toInt64(sum(message_count)) FROM message_rollup_hourly WHERE tenant_id = ?`},
			{"campaign_counts delivered", `SELECT toInt64(sum(delta)) FROM campaign_counts WHERE tenant_id = ? AND status = 'delivered'`},
		} {
			if got := count(c.query, tenant); got != want {
				t.Errorf("%s: %s = %d, want %d", stage, c.name, got, want)
			}
		}
	}
	check("after a retried flush", 1)

	// Another message, same tenant, hour, status and price: its rollup row is
	// identical to the first one's and must still count.
	if err := w.flush(ctx, newFlushBatch([]writeRequest{{write: write()}})); err != nil {
		t.Fatalf("second flush: %v", err)
	}
	check("after a second, different flush", 2)
}

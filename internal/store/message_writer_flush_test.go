package store_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// A write nobody waits for still lands when the writer is stopped straight
// after it: shutdown must not drop a page's outcomes on the floor.
func TestAWriterFinishesWritesNobodyWaitsForBeforeStopping(t *testing.T) {
	url := os.Getenv("TEST_CLICKHOUSE_URL")
	if url == "" {
		t.Skip("TEST_CLICKHOUSE_URL not set")
	}
	ctx := context.Background()
	conn, err := store.OpenClickHouse(ctx, url)
	if err != nil {
		t.Fatalf("open clickhouse: %v", err)
	}
	defer conn.Close()

	// An hour between flushes: only the stop can write it.
	writer := store.NewMessageWriter(func(context.Context) (driver.Conn, error) { return conn, nil },
		time.Hour, 1_000_000)
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { writer.Run(runCtx); close(done) }()

	tenantID, id, now := uuid.New(), uuid.New(), time.Now().UTC()
	writer.WriteLater(store.MessageWrite{Records: []store.MessageRecord{{TenantID: tenantID, ID: id,
		Channel: "SMS", Country: "IN", SenderHeader: "X", Msisdn: "+919876543210", Status: "accepted",
		FraudFlag: "none", Segments: 1, Currency: "INR", CreatedAt: now, UpdatedAt: now, Version: 2}}}, nil)
	stop()
	<-done

	var rows uint64
	if err := conn.QueryRow(ctx, `SELECT count() FROM messages WHERE tenant_id = ? AND id = ?`,
		tenantID, id).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows %d (%v), want the write that was in flight at the stop", rows, err)
	}
}

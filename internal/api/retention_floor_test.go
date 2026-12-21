package api_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// DPDP Rules r.8(3): once the floor is in force a 30-day tenant's messages are
// no longer deleted at 30 days. Their record stays for the year; only their
// text goes. Needs migrations 014-016.
func TestTheLegalFloorKeepsEveryRecordAYearAndErasesOnlyTheContent(t *testing.T) {
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	h.setRetention(tenant, 30)
	h.server.RetentionFloor = store.LegalFloor{Days: 365, From: time.Now().AddDate(0, 0, -1)}

	ctx := context.Background()
	conn, err := h.server.ClickHouse.Conn(ctx)
	if err != nil {
		t.Fatalf("clickhouse: %v", err)
	}
	day, now := 24*time.Hour, time.Now().UTC()
	text := "Hi Asha, your order 4471902 has shipped"
	verbatim := "id:1 sub:001 dlvrd:001 submit date:2612010930 done date:2612010931 stat:DELIVRD err:000 text:Hi Asha, your order"
	recent, old, oldCompact := uuid.New(), uuid.New(), uuid.New()
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO messages (
		tenant_id, id, channel, country, sender_header, msisdn, status, fraud_flag, segments,
		cost_minor, currency, created_at, updated_at, version, rendered_text, dlr_stat, dlr_raw)`)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	for _, row := range []struct {
		id  uuid.UUID
		age time.Duration
		raw string
	}{{recent, 10 * day, verbatim}, {old, 40 * day, verbatim}, {oldCompact, 40 * day, ""}} {
		raw, at := row.raw, now.Add(-row.age)
		if err := batch.Append(tenant.TenantID, row.id, "SMS", "IN", "ACME", "919876543210",
			"delivered", "none", uint8(1), int64(10), "INR", at, at, uint64(3), &text,
			"DELIVRD", &raw); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	if err := batch.Send(); err != nil {
		t.Fatalf("send: %v", err)
	}

	for range 2 { // the second cycle finds nothing left and issues no mutation
		if err := h.server.EnforceMessageRetention(ctx); err != nil {
			t.Fatalf("enforce: %v", err)
		}
	}
	if got := h.messageCount(tenant); got != 3 {
		t.Fatalf("%d messages left, want all 3: the record is kept a year", got)
	}
	read := func(id uuid.UUID) (*string, *string) {
		var rendered, raw *string
		if err := conn.QueryRow(ctx, `SELECT rendered_text, dlr_raw FROM messages FINAL
			WHERE tenant_id = ? AND id = ?`, tenant.TenantID, id).Scan(&rendered, &raw); err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		return rendered, raw
	}
	if rendered, raw := read(recent); rendered == nil || *rendered != text || raw == nil || *raw != verbatim {
		t.Errorf("10-day message lost content it should keep: %v %v", rendered, raw)
	}
	if rendered, raw := read(old); rendered != nil || raw == nil || !strings.HasSuffix(*raw, " text:") ||
		!strings.HasPrefix(*raw, "id:1 sub:001") {
		t.Errorf("40-day message: rendered %v, receipt %v; want no text and the receipt less its text", rendered, raw)
	}
	if rendered, raw := read(oldCompact); rendered != nil || raw == nil || *raw != "" {
		t.Errorf("40-day compact receipt: rendered %v, receipt %v; want no text, receipt still ''", rendered, raw)
	}
}

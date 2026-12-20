package api

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/domain/failures"
	"github.com/saeedafri/sms-be/internal/store"
)

// settledServer is a Server whose tenant has no webhook endpoint (cached as
// read a moment ago), so delivery never reaches a database.
func settledServer(tenant uuid.UUID, hot *store.HotCache) (*Server, *webhookPool) {
	pool := &webhookPool{jobs: make(chan func(context.Context), 1),
		endpoints: map[uuid.UUID]cachedEndpoints{tenant: {read: time.Now()}}}
	return &Server{webhooks: pool, Hot: hot, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, pool
}

func failedRecord(tenant uuid.UUID) store.MessageRecord {
	code := "0x00000045"
	return store.MessageRecord{TenantID: tenant, ID: uuid.New(), Channel: "SMS",
		Status: "carrier_rejected", ErrorCode: &code, Msisdn: "+919820000001"}
}

// A settled failure for a tenant with no webhook does no webhook work: no
// payload, no failure-dictionary read. With no database behind the Server,
// reading the dictionary would panic, which is how this test catches it.
func TestASettledMessageWithNoWebhookDoesNoWebhookWork(t *testing.T) {
	tenant := uuid.New()
	s, pool := settledServer(tenant, nil)
	s.MessageSettled(context.Background(), store.Identity{TenantID: tenant}, failedRecord(tenant))
	job := <-pool.jobs
	job(context.Background())
}

// BenchmarkMessageSettledNoWebhook is the settle-time webhook work per message
// for a tenant with no endpoint, the case the 21k msg/s profile measured at
// 2.0% of API CPU. The failure dictionary is cached, as in production.
func BenchmarkMessageSettledNoWebhook(b *testing.B) {
	tenant := uuid.New()
	hot := store.NewHotCache(time.Hour)
	hot.Put("failure-rules", []failures.Rule{})
	s, pool := settledServer(tenant, hot)
	identity, record := store.Identity{TenantID: tenant}, failedRecord(tenant)
	b.ReportAllocs()
	for range b.N {
		s.MessageSettled(context.Background(), identity, record)
		(<-pool.jobs)(context.Background())
	}
}

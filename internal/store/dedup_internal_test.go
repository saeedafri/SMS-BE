package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
)

func dedupFixture(tenant uuid.UUID, at time.Time) MessageWrite {
	id := uuid.New()
	return MessageWrite{
		Records: []MessageRecord{{TenantID: tenant, ID: id, Status: "delivered", Version: 3,
			UpdatedAt: at, CostMinor: 12}},
		Events: []MessageEvent{{TenantID: tenant, MessageID: id, FromState: "accepted",
			ToState: "delivered", OccurredAt: at}},
		Rollups: []RollupRow{{TenantID: tenant, Hour: at.Truncate(time.Hour), Channel: "SMS",
			Country: "IN", Status: "delivered", MessageCount: 1, SegmentCount: 1, CostMinor: 12,
			Currency: "INR"}},
	}
}

// The same rows always get the same tokens: that is what lets the server drop
// a retry.
func TestARetriedFlushCarriesTheSameTokens(t *testing.T) {
	write := dedupFixture(uuid.New(), time.Now())
	first, again := dedupTokens(write), dedupTokens(write)
	if first != again || first.Messages == "" || first.Events == "" || first.Rollups == "" {
		t.Fatalf("tokens differ or are missing: %+v vs %+v", first, again)
	}
	if first.Messages == first.Events || first.Events == first.Rollups {
		t.Fatalf("tables share a token: %+v", first)
	}
}

// A new version of a message is a new row, and must not be taken for a repeat.
func TestANewVersionOfAMessageGetsANewToken(t *testing.T) {
	write := dedupFixture(uuid.New(), time.Now())
	before := dedupTokens(write)
	write.Records[0].Version = 4
	write.Records[0].Status = "read"
	if after := dedupTokens(write); after.Messages == before.Messages {
		t.Fatal("a changed row kept its token; the server would drop it")
	}
}

// Two flushes in the same hour can carry identical rollup rows (one delivered
// message each, same tenant and price). Deduplicating the second would lose
// its count, so the rollup token follows the messages, not the sums.
func TestIdenticalRollupsFromDifferentMessagesAreNotTakenForARepeat(t *testing.T) {
	tenant, at := uuid.New(), time.Now()
	one, two := dedupFixture(tenant, at), dedupFixture(tenant, at)
	if one.Rollups[0] != two.Rollups[0] {
		t.Fatal("fixture: rollups should be identical")
	}
	if dedupTokens(one).Rollups == dedupTokens(two).Rollups {
		t.Fatal("two different flushes share a rollup token")
	}
}

func TestDedupSettingsTurnOffAsyncInsertSoTheTokenCounts(t *testing.T) {
	settings := dedupSettings("messages-abc")
	if settings["async_insert"] != 0 || settings["insert_deduplicate"] != 1 ||
		settings["insert_deduplication_token"] != "messages-abc" {
		t.Fatalf("settings %v", settings)
	}
	if ctx := context.Background(); dedupContext(ctx, "") != ctx {
		t.Fatal("an empty token must leave the context alone")
	}
}

// A flush whose rollups fail is retried from the rollups: the messages and
// events that already landed are not sent again.
func TestARetryResendsOnlyTheTablesThatFailed(t *testing.T) {
	sent := map[int]int{}
	failRollups := true
	restore := flushInsert
	t.Cleanup(func() { flushInsert = restore })
	flushInsert = func(_ context.Context, _ driver.Conn, table int, _ *flushBatch) error {
		sent[table]++
		if table == flushRollups && failRollups {
			return errors.New("clickhouse blip")
		}
		return nil
	}
	w := NewMessageWriter(func(context.Context) (driver.Conn, error) { return nil, nil },
		time.Hour, 1000)
	batch := newFlushBatch([]writeRequest{{write: dedupFixture(uuid.New(), time.Now())}})
	if err := w.flush(context.Background(), batch); err == nil {
		t.Fatal("first attempt should fail on rollups")
	}
	tokens := batch.tokens
	failRollups = false
	if err := w.flush(context.Background(), batch); err != nil {
		t.Fatalf("retry: %v", err)
	}
	want := map[int]int{flushMessages: 1, flushEvents: 1, flushRollups: 2, flushRefs: 1}
	for table, n := range want {
		if sent[table] != n {
			t.Errorf("table %d sent %d times, want %d", table, sent[table], n)
		}
	}
	if batch.tokens != tokens {
		t.Error("the retry changed the tokens")
	}
}

// The batch is gathered once, with rollups folded, so every attempt sends the
// same blocks.
func TestAFlushBatchGathersEveryRequestOnce(t *testing.T) {
	tenant, at := uuid.New(), time.Now()
	batch := newFlushBatch([]writeRequest{{write: dedupFixture(tenant, at)},
		{write: dedupFixture(tenant, at)}})
	if len(batch.write.Records) != 2 || len(batch.write.Events) != 2 ||
		len(batch.write.Rollups) != 1 || batch.write.Rollups[0].MessageCount != 2 {
		t.Fatalf("batch %+v", batch.write)
	}
}

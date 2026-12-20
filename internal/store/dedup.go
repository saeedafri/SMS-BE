package store

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/google/uuid"
)

// flushTokens are the insert_deduplication_token of each table a flush writes.
type flushTokens struct {
	Messages, Events, Rollups string
}

// dedupTokens derives each table's token from the rows it carries, so the same
// rows always get the same token: a retry of a flush, whether the first try
// failed or only looked as if it had, is dropped by the server instead of
// written twice.
//
// The rollup token is the one that must not be a hash of its own rows alone.
// Two flushes in the same hour can legitimately carry identical rollup rows
// (one delivered message each, same tenant, same price), and the server would
// drop the second. Its token is built from the flush's messages and events
// too, which are unique per flush: a message's (id, version, status, time) and
// an event's (message, transition, time) do not repeat unless the rows really
// are the same rows.
func dedupTokens(write MessageWrite) flushTokens {
	var tokens flushTokens
	if len(write.Records) > 0 {
		h := newTokenHash()
		for i := range write.Records {
			r := &write.Records[i]
			h.id(r.ID)
			h.uint(r.Version)
			h.str(r.Status)
			h.time(r.UpdatedAt)
			h.optStr(r.CarrierRef)
			h.optStr(r.ErrorCode)
			h.optStr(r.DLRStat)
			h.optTime(r.SentAt)
			h.optTime(r.DeliveredAt)
			h.optTime(r.ReadAt)
			h.uint(uint64(r.CostMinor))
		}
		tokens.Messages = "messages-" + h.sum()
	}
	if len(write.Events) > 0 {
		h := newTokenHash()
		for i := range write.Events {
			e := &write.Events[i]
			h.id(e.MessageID)
			h.str(e.FromState)
			h.str(e.ToState)
			h.optStr(e.ErrorCode)
			h.str(e.Detail)
			h.time(e.OccurredAt)
		}
		tokens.Events = "events-" + h.sum()
	}
	if len(write.Rollups) > 0 {
		h := newTokenHash()
		h.str(tokens.Messages)
		h.str(tokens.Events)
		for i := range write.Refs {
			h.str(write.Refs[i].Key)
		}
		for i := range write.Rollups {
			r := &write.Rollups[i]
			h.id(r.TenantID)
			h.time(r.Hour)
			h.str(r.Channel)
			h.str(r.Country)
			h.str(r.Status)
			h.str(r.Currency)
			h.uint(r.MessageCount)
			h.uint(r.SegmentCount)
			h.uint(uint64(r.CostMinor))
		}
		tokens.Rollups = "rollups-" + h.sum()
	}
	return tokens
}

// dedupSettings are the per-insert settings that make a token count.
//
// async_insert is switched off for these inserts. The connection turns it on
// (OpenClickHouse) so that many small concurrent inserts share one part, but
// an asynchronous insert into a non-replicated MergeTree is never
// deduplicated: async_insert_deduplicate applies to Replicated tables only, so
// the token would be silently ignored. The writer's flushes are already one
// large insert per table, which is what async_insert exists to produce, so
// nothing is lost by sending them synchronously. It also drops the 10 ms
// async_insert_busy_timeout_ms each flush used to wait out.
//
// insert_deduplicate is on by default; it is said here so a server profile
// that turns it off cannot quietly bring the double counts back.
//
// deduplicate_blocks_in_dependent_materialized_views: dropping a retried block
// from message_events does NOT stop the campaign_counts_from_events view from
// running on it. Without this setting (and a deduplication window on
// campaign_counts, migration 017) a retried flush still added its deltas to
// campaign_counts twice — TestARetriedFlushIsStoredOnceAndADifferentOneIsNot
// failed with delivered = 2 against the local stack.
func dedupSettings(token string) clickhouse.Settings {
	return clickhouse.Settings{
		"async_insert":               0,
		"insert_deduplicate":         1,
		"insert_deduplication_token": token,
		"deduplicate_blocks_in_dependent_materialized_views": 1,
	}
}

// dedupContext carries dedupSettings into one insert.
func dedupContext(ctx context.Context, token string) context.Context {
	if token == "" {
		return ctx
	}
	return clickhouse.Context(ctx, clickhouse.WithSettings(dedupSettings(token)))
}

// tokenHash writes fields with their lengths, so "ab"+"c" and "a"+"bc" differ.
type tokenHash struct {
	h   hash.Hash
	buf [8]byte
}

func newTokenHash() *tokenHash { return &tokenHash{h: sha256.New()} }

func (t *tokenHash) uint(v uint64) {
	binary.LittleEndian.PutUint64(t.buf[:], v)
	t.h.Write(t.buf[:])
}

func (t *tokenHash) str(s string) {
	t.uint(uint64(len(s)))
	t.h.Write([]byte(s))
}

func (t *tokenHash) id(id uuid.UUID) { t.h.Write(id[:]) }

func (t *tokenHash) time(at time.Time) { t.uint(uint64(at.UnixNano())) }

// Absent and empty are different values.
func (t *tokenHash) optStr(s *string) {
	if s == nil {
		t.uint(0)
		return
	}
	t.uint(1)
	t.str(*s)
}

func (t *tokenHash) optTime(at *time.Time) {
	if at == nil {
		t.uint(0)
		return
	}
	t.uint(1)
	t.time(*at)
}

// sum is 128 bits of the hash: far past any chance of two different flushes
// colliding inside the deduplication window.
func (t *tokenHash) sum() string { return hex.EncodeToString(t.h.Sum(nil)[:16]) }

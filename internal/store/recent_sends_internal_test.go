package store

import (
	"testing"

	"github.com/google/uuid"
)

// What RecentSends holds is never older than what was written: a receipt that
// settles from it must see the newest row, or a hold is released twice.
func TestRecentSendsNeverHoldsAnOlderRowThanWasWritten(t *testing.T) {
	recent := NewRecentSends(2)
	row := func(id uuid.UUID, version uint64, status string) MessageRecord {
		return MessageRecord{ID: id, Version: version, Status: status}
	}
	ref := func(key string, record MessageRecord) MessageRef {
		return MessageRef{Key: key, MessageID: record.ID, Record: &record}
	}
	a, b, c := uuid.New(), uuid.New(), uuid.New()

	// Accepted and, in the same flush, already settled: the settled row wins.
	recent.landed([]MessageRecord{row(a, 2, "accepted"), row(a, 3, "delivered")},
		[]MessageRef{ref("OP:1", row(a, 2, "accepted"))})
	if _, got, ok := recent.Find("OP:1"); !ok || got.Version != 3 || got.Status != "delivered" {
		t.Fatalf("same flush: %+v %v, want version 3 delivered", got, ok)
	}

	// A later row from any path replaces it; an older one never does.
	recent.landed([]MessageRecord{row(a, 4, "read")}, nil)
	recent.landed([]MessageRecord{row(a, 3, "delivered")}, nil)
	if _, got, _ := recent.Find("OP:1"); got.Version != 4 {
		t.Fatalf("version %d, want 4", got.Version)
	}

	// The ref written again with its accepted row does not take it back.
	recent.landed(nil, []MessageRef{ref("OP:1", row(a, 2, "accepted"))})
	if _, got, _ := recent.Find("OP:1"); got.Version != 4 {
		t.Fatalf("re-sent ref rolled back to version %d", got.Version)
	}

	// Full at two: the oldest goes, and a miss is a miss.
	recent.landed(nil, []MessageRef{ref("OP:2", row(b, 2, "accepted"))})
	recent.landed(nil, []MessageRef{ref("OP:3", row(c, 2, "accepted"))})
	if _, _, ok := recent.Find("OP:1"); ok {
		t.Error("the oldest message is still held past the limit")
	}
	if ref, got, ok := recent.Find("OP:3"); !ok || ref.MessageID != c || got.ID != c || ref.Record != nil {
		t.Errorf("OP:3 = %+v %+v %v", ref, got, ok)
	}

	// Rows of messages never held are not added.
	recent.landed([]MessageRecord{row(uuid.New(), 9, "expired")}, nil)
	if len(recent.byID) != 2 {
		t.Errorf("%d held, want 2", len(recent.byID))
	}
}

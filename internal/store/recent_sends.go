package store

import (
	"sync"

	"github.com/google/uuid"
)

// RecentSends holds the newest row of messages an operator accepted lately,
// keyed by the operator's id, so a receipt settles without reading ClickHouse
// twice: once for message_refs, once for the row. Measured on the 2-CPU copy of
// production, those two reads were 81 of ClickHouse's 190 CPU-seconds per
// million messages.
//
// The MessageWriter fills it after a flush has landed, and every row it writes
// later for the same message replaces the held one when its version is newer,
// whoever wrote it: so what is held is never older than ClickHouse. A miss —
// after a restart, or a receipt older than the oldest held — falls back to the
// ClickHouse reads.
//
// ponytail: FIFO eviction at a fixed count; an LRU or a byte budget if receipts
// arrive much later than the held window at full rate.
type RecentSends struct {
	mu    sync.Mutex
	max   int
	byKey map[string]*recentSend
	byID  map[uuid.UUID]*recentSend
	order []*recentSend // insertion order, a ring of max entries
	next  int
}

type recentSend struct {
	ref    MessageRef
	record MessageRecord
}

// NewRecentSends holds at most max messages.
func NewRecentSends(max int) *RecentSends {
	return &RecentSends{max: max, byKey: make(map[string]*recentSend, max),
		byID: make(map[uuid.UUID]*recentSend, max), order: make([]*recentSend, max)}
}

// Find returns the message an operator's id names and its newest row.
func (r *RecentSends) Find(key string) (MessageRef, MessageRecord, bool) {
	if r == nil {
		return MessageRef{}, MessageRecord{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	held, ok := r.byKey[key]
	if !ok {
		return MessageRef{}, MessageRecord{}, false
	}
	return held.ref, held.record, true
}

// landed records a flush that has been written: refs that carry their row are
// held, then every row replaces a held older one of the same message.
func (r *RecentSends) landed(records []MessageRecord, refs []MessageRef) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ref := range refs {
		if ref.Record == nil {
			continue
		}
		if _, ok := r.byID[ref.MessageID]; ok {
			continue // the rows below bring it up to date
		}
		if old := r.order[r.next]; old != nil {
			if r.byKey[old.ref.Key] == old {
				delete(r.byKey, old.ref.Key)
			}
			if r.byID[old.ref.MessageID] == old {
				delete(r.byID, old.ref.MessageID)
			}
		}
		held := &recentSend{ref: ref, record: *ref.Record}
		held.ref.Record = nil
		r.order[r.next] = held
		r.next = (r.next + 1) % r.max
		r.byKey[ref.Key] = held
		r.byID[ref.MessageID] = held
	}
	for _, record := range records {
		if held, ok := r.byID[record.ID]; ok && record.Version >= held.record.Version {
			held.record = record
		}
	}
}

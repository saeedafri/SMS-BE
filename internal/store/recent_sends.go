package store

import (
	"hash/maphash"
	"sync"
	"time"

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
// Each held message is ONE pointer-free byte slice (the key, then the row
// encoded by appendRecord), and both indexes are maps of plain integers, so
// the garbage collector marks 100,000 blobs and scans nothing inside them. It
// used to hold each MessageRecord as is: a dozen *string/*uuid/*time fields and
// a string-keyed map, about 1.5 million pointers the collector walked on every
// cycle (GC was ~12% of API CPU at 21k msg/s, rea-findings.md; 300k held was
// measured slower than 100k for exactly this reason). BenchmarkRecentSendsGC:
// see documentation/hardening-2026-12-20/perf-hot-path.md. A slot's buffer is
// reused when the ring wraps, so steady traffic allocates nothing to hold a
// message; Find decodes, once per receipt.
//
// ponytail: FIFO eviction at a fixed count; an LRU or a byte budget if receipts
// arrive much later than the held window at full rate.
type RecentSends struct {
	mu    sync.Mutex
	max   int
	seed  maphash.Seed
	byKey map[uint64]int32    // maphash of the key -> slot; the slot's own key is checked
	byID  map[uuid.UUID]int32 // message id -> slot
	slots []recentSlot        // a ring of max entries, in insertion order
	next  int
}

// recentSlot is one held message, every field pointer-free but buf.
type recentSlot struct {
	used     bool
	keyHash  uint64
	keyLen   int32
	id       uuid.UUID
	tenantID uuid.UUID
	createdS int64 // CreatedAt of the ref, as Unix seconds and nanoseconds:
	createdN int32 // a time.Time would carry a *Location pointer
	createdZ bool  // CreatedAt was the zero time
	version  uint64
	buf      []byte // key bytes, then the encoded record
}

// NewRecentSends holds at most max messages.
func NewRecentSends(max int) *RecentSends {
	return &RecentSends{max: max, seed: maphash.MakeSeed(),
		byKey: make(map[uint64]int32, max), byID: make(map[uuid.UUID]int32, max),
		slots: make([]recentSlot, max)}
}

// Find returns the message an operator's id names and its newest row.
func (r *RecentSends) Find(key string) (MessageRef, MessageRecord, bool) {
	if r == nil {
		return MessageRef{}, MessageRecord{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	index, ok := r.byKey[maphash.String(r.seed, key)]
	if !ok {
		return MessageRef{}, MessageRecord{}, false
	}
	slot := &r.slots[index]
	// Two keys with one hash: the later replaced the earlier in byKey, so
	// the earlier is a miss, which only costs the ClickHouse read.
	if string(slot.buf[:slot.keyLen]) != key {
		return MessageRef{}, MessageRecord{}, false
	}
	record, err := decodeRecord(slot.buf[slot.keyLen:])
	if err != nil {
		return MessageRef{}, MessageRecord{}, false
	}
	ref := MessageRef{Key: key, TenantID: slot.tenantID, MessageID: slot.id}
	if !slot.createdZ {
		ref.CreatedAt = time.Unix(slot.createdS, int64(slot.createdN)).UTC()
	}
	return ref, record, true
}

// landed records a flush that has been written: refs that carry their row are
// held, then every row replaces a held older one of the same message.
func (r *RecentSends) landed(records []MessageRecord, refs []MessageRef) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range refs {
		ref := &refs[i]
		if ref.Record == nil {
			continue
		}
		if _, ok := r.byID[ref.MessageID]; ok {
			continue // the rows below bring it up to date
		}
		index := int32(r.next)
		slot := &r.slots[index]
		if slot.used {
			if r.byKey[slot.keyHash] == index {
				delete(r.byKey, slot.keyHash)
			}
			if r.byID[slot.id] == index {
				delete(r.byID, slot.id)
			}
		}
		buf := append(slot.buf[:0], ref.Key...)
		*slot = recentSlot{used: true, keyHash: maphash.String(r.seed, ref.Key),
			keyLen: int32(len(ref.Key)), id: ref.MessageID, tenantID: ref.TenantID,
			createdZ: ref.CreatedAt.IsZero(), version: ref.Record.Version,
			buf: appendRecord(buf, ref.Record)}
		if !slot.createdZ {
			slot.createdS, slot.createdN = ref.CreatedAt.Unix(), int32(ref.CreatedAt.Nanosecond())
		}
		r.next = (r.next + 1) % r.max
		r.byKey[slot.keyHash] = index
		r.byID[ref.MessageID] = index
	}
	for i := range records {
		record := &records[i]
		if index, ok := r.byID[record.ID]; ok && record.Version >= r.slots[index].version {
			slot := &r.slots[index]
			slot.version = record.Version
			slot.buf = appendRecord(slot.buf[:slot.keyLen], record)
		}
	}
}

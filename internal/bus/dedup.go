package bus

import "sync"

// Dedup remembers the last capacity event ids, so a consumer whose effect is
// not idempotent by itself can skip a redelivery.
//
// It is a window, not a guarantee: an id older than the window, or one seen by
// a process that has since restarted, is not remembered. Sinks that must never
// apply a fact twice carry the id into the write itself — a ClickHouse
// insert_deduplication_token, a unique ledger key on (message, entry type) —
// and use this only to save the round trip.
type Dedup struct {
	mu   sync.Mutex
	seen map[string]struct{}
	ring []string
	next int
}

// NewDedup remembers up to capacity ids (at least 1).
func NewDedup(capacity int) *Dedup {
	capacity = max(capacity, 1)
	return &Dedup{seen: make(map[string]struct{}, capacity), ring: make([]string, capacity)}
}

// First reports whether id has not been seen within the window, and records it.
func (d *Dedup) First(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.seen[id]; ok {
		return false
	}
	if old := d.ring[d.next]; old != "" {
		delete(d.seen, old)
	}
	d.ring[d.next] = id
	d.next = (d.next + 1) % len(d.ring)
	d.seen[id] = struct{}{}
	return true
}

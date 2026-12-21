// Package outcomes keeps the one thing a message adds that nothing else in
// Relay already knows: how it ended.
//
// A message is identified by its place in a send (a campaign, or a tenant's API
// stream for a day) rather than by a random id. Everything a message repeats
// from its send — tenant, sender, template and text, route, price, the
// recipient from the frozen audience snapshot — is stored once with the send.
// Per message only the outcome remains: status and failure reason packed into
// 16 bits, and for a limited time the minute the operator reported delivery.
// Sorted by (send, position) that compresses to about a bit per message, so
// hundreds of crores of messages a day cost megabytes, not gigabytes
// (documentation/architecture-study/message-data-model.md).
//
// The Store interface is the port: ClickHouse is the first adapter, and any
// other store (Postgres with roaring bitmaps, Parquet on object storage, …)
// can replace it by passing the same conformance tests.
package outcomes

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Status is how a message ended. Values are stored, so they never change
// meaning; new ones are appended.
type Status uint8

const (
	Pending     Status = 0 // no final outcome yet
	Delivered   Status = 1 // handset confirmed (charged)
	Undelivered Status = 2 // operator reported failure (refunded)
	Expired     Status = 3 // no receipt within validity (refunded)
	Rejected    Status = 4 // operator refused the submit (refunded)
	Refused     Status = 5 // our own gate refused it before sending
	Read        Status = 6 // RCS/WhatsApp read receipt (delivered and read)
)

const (
	statusBits = 4
	reasonBits = 12
	// MaxReason is the largest reason id a packed outcome can carry.
	MaxReason = 1<<reasonBits - 1
)

// Outcome packs a status (high 4 bits) and a reason id (low 12 bits; 0 means
// none). Delivered messages, the vast majority, are all the same value, which
// is what makes the column compress to almost nothing.
type Outcome uint16

// ErrOutOfRange is returned when a status or reason does not fit in 16 bits.
var ErrOutOfRange = errors.New("outcomes: value out of range")

// Pack combines a status and a reason id.
func Pack(status Status, reason uint16) (Outcome, error) {
	if status >= 1<<statusBits || reason > MaxReason {
		return 0, fmt.Errorf("%w: status %d reason %d", ErrOutOfRange, status, reason)
	}
	return Outcome(uint16(status)<<reasonBits | reason), nil
}

// Status returns the packed status.
func (o Outcome) Status() Status { return Status(o >> reasonBits) }

// Reason returns the packed reason id (0: none).
func (o Outcome) Reason() uint16 { return uint16(o) & MaxReason }

// Key names one message: its send and its position in that send.
type Key struct {
	Send uint64 // campaign, or a tenant's API stream for one day
	Seq  uint32 // position in the send's frozen audience / API counter
}

// Record is everything stored per message.
type Record struct {
	Key
	Day     uint16  // days since 1970-01-01 of the send; partitions and ages the data
	Outcome Outcome // status + reason
	// DeliveryMinute is minutes from the send's start to the operator's
	// reported delivery, plus one (0: unknown). Operators report delivery to
	// the minute, so this keeps all the timing they give. Adapters may expire
	// it earlier than the outcome itself.
	DeliveryMinute uint16
}

// Store is the port every outcome store implements.
type Store interface {
	// Write stores records. batchID identifies the batch: writing the same
	// batch again (a retry) must not create duplicates, and writing a record
	// for a key that already exists replaces it.
	Write(ctx context.Context, batchID string, records []Record) error
	// Lookup returns the stored records for keys; absent keys are missing from
	// the map.
	Lookup(ctx context.Context, keys []Key) (map[Key]Record, error)
	// Summary counts a send's messages by outcome.
	Summary(ctx context.Context, send uint64) (map[Outcome]uint64, error)
}

// Reasons is the dictionary of raw failure codes ("smpp_receipt:UNDELIV:027",
// "rcs_vendor:airtel:5003", …). Each raw code is stored once and messages carry
// its small id. Safe for concurrent use.
type Reasons struct {
	mu    sync.Mutex
	ids   map[string]uint16
	codes []string // index = id - 1
}

// NewReasons returns a dictionary preloaded with known codes, in id order
// (ids start at 1).
func NewReasons(known []string) (*Reasons, error) {
	r := &Reasons{ids: map[string]uint16{}}
	for _, code := range known {
		if _, err := r.ID(code); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// ID returns the id of a raw code, assigning the next one if it is new.
func (r *Reasons) ID(code string) (uint16, error) {
	if code == "" {
		return 0, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.ids[code]; ok {
		return id, nil
	}
	if len(r.codes) >= MaxReason {
		return 0, fmt.Errorf("%w: more than %d distinct reasons", ErrOutOfRange, MaxReason)
	}
	r.codes = append(r.codes, code)
	id := uint16(len(r.codes))
	r.ids[code] = id
	return id, nil
}

// Code returns the raw code for an id ("" for 0 or unknown).
func (r *Reasons) Code(id uint16) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == 0 || int(id) > len(r.codes) {
		return ""
	}
	return r.codes[id-1]
}

// Codes returns every code in id order, for persisting the dictionary.
func (r *Reasons) Codes() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.codes...)
}

package store

import (
	"encoding/binary"
	"errors"
	"time"

	"github.com/google/uuid"
)

// appendRecord and decodeRecord turn a MessageRecord into one flat byte slice
// and back, so RecentSends can hold 100,000 of them without giving the garbage
// collector a pointer to follow inside any (see RecentSends).
//
// Every field, in declaration order. TestTheRecordCodecKeepsEveryField fills
// every field of MessageRecord by reflection and fails if a round trip loses
// one, so a field added to the struct and not here cannot silently vanish from
// the row a receipt settles.
//
// Times decode as UTC: the same instant, which is all ClickHouse stores.

var errRecordCodec = errors.New("store: malformed held record")

func appendRecord(b []byte, r *MessageRecord) []byte {
	b = append(b, r.TenantID[:]...)
	b = append(b, r.ID[:]...)
	b = appendUUIDPtr(b, r.CampaignID)
	b = appendStringPtr(b, r.CampaignName)
	b = appendUUIDPtr(b, r.JourneyID)
	b = appendStringPtr(b, r.JourneyName)
	b = appendString(b, r.Channel)
	b = appendString(b, r.Country)
	b = appendString(b, r.SenderHeader)
	b = appendUUIDPtr(b, r.TemplateID)
	b = appendString(b, r.Msisdn)
	b = appendStringPtr(b, r.Email)
	b = appendString(b, r.Status)
	b = appendStringPtr(b, r.ErrorCode)
	b = appendStringPtr(b, r.ErrorClass)
	b = appendString(b, r.FraudFlag)
	b = append(b, r.Segments)
	b = binary.AppendVarint(b, r.CostMinor)
	b = appendString(b, r.Currency)
	b = appendStringPtr(b, r.RouteID)
	b = appendStringPtr(b, r.CarrierRef)
	b = appendString(b, r.Carrier)
	b = appendStringPtr(b, r.DeliveredChannel)
	b = appendTime(b, r.CreatedAt)
	b = appendTimePtr(b, r.SentAt)
	b = appendTimePtr(b, r.DeliveredAt)
	b = appendTimePtr(b, r.ReadAt)
	b = appendTime(b, r.UpdatedAt)
	b = binary.AppendUvarint(b, r.Version)
	b = appendString(b, r.SentByKind)
	b = appendUUIDPtr(b, r.SentByID)
	b = appendStringPtr(b, r.RenderedText)
	b = appendBool(b, r.OTP)
	b = appendBool(b, r.Simulated)
	b = appendString(b, r.FallbackReason)
	b = appendStringPtr(b, r.ProviderBilling)
	b = appendStringPtr(b, r.DLRStat)
	b = appendStringPtr(b, r.DLRErr)
	b = appendTimePtr(b, r.DLRSubmittedAt)
	b = appendTimePtr(b, r.DLRDoneAt)
	b = appendTimePtr(b, r.DLRReceivedAt)
	b = appendStringPtr(b, r.DLRRaw)
	return b
}

func decodeRecord(b []byte) (MessageRecord, error) {
	// One string for every text field and one block for every pointer
	// target: a decode is 3 allocations, not one per field (22 measured).
	d := recordDecoder{b: b, text: string(b), backing: new(recordBacking)}
	var r MessageRecord
	r.TenantID = d.uuid()
	r.ID = d.uuid()
	r.CampaignID = d.uuidPtr()
	r.CampaignName = d.stringPtr()
	r.JourneyID = d.uuidPtr()
	r.JourneyName = d.stringPtr()
	r.Channel = d.string()
	r.Country = d.string()
	r.SenderHeader = d.string()
	r.TemplateID = d.uuidPtr()
	r.Msisdn = d.string()
	r.Email = d.stringPtr()
	r.Status = d.string()
	r.ErrorCode = d.stringPtr()
	r.ErrorClass = d.stringPtr()
	r.FraudFlag = d.string()
	r.Segments = d.byte()
	r.CostMinor = d.varint()
	r.Currency = d.string()
	r.RouteID = d.stringPtr()
	r.CarrierRef = d.stringPtr()
	r.Carrier = d.string()
	r.DeliveredChannel = d.stringPtr()
	r.CreatedAt = d.time()
	r.SentAt = d.timePtr()
	r.DeliveredAt = d.timePtr()
	r.ReadAt = d.timePtr()
	r.UpdatedAt = d.time()
	r.Version = d.uvarint()
	r.SentByKind = d.string()
	r.SentByID = d.uuidPtr()
	r.RenderedText = d.stringPtr()
	r.OTP = d.bool()
	r.Simulated = d.bool()
	r.FallbackReason = d.string()
	r.ProviderBilling = d.stringPtr()
	r.DLRStat = d.stringPtr()
	r.DLRErr = d.stringPtr()
	r.DLRSubmittedAt = d.timePtr()
	r.DLRDoneAt = d.timePtr()
	r.DLRReceivedAt = d.timePtr()
	r.DLRRaw = d.stringPtr()
	if d.bad || len(d.b) != 0 {
		return MessageRecord{}, errRecordCodec
	}
	return r, nil
}

func appendBool(b []byte, v bool) []byte {
	if v {
		return append(b, 1)
	}
	return append(b, 0)
}

func appendString(b []byte, s string) []byte {
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

func appendStringPtr(b []byte, s *string) []byte {
	if s == nil {
		return append(b, 0)
	}
	return appendString(append(b, 1), *s)
}

func appendUUIDPtr(b []byte, id *uuid.UUID) []byte {
	if id == nil {
		return append(b, 0)
	}
	return append(append(b, 1), id[:]...)
}

// appendTime writes a flag (0 zero time, 1 set), then seconds and nanoseconds:
// UnixNano alone overflows outside 1678-2262 and cannot say "zero".
func appendTime(b []byte, t time.Time) []byte {
	if t.IsZero() {
		return append(b, 0)
	}
	b = binary.AppendVarint(append(b, 1), t.Unix())
	return binary.AppendUvarint(b, uint64(t.Nanosecond()))
}

func appendTimePtr(b []byte, t *time.Time) []byte {
	if t == nil {
		return append(b, 0)
	}
	return appendTime(append(b, 1), *t)
}

// recordDecoder reads what appendRecord wrote. A short or malformed buffer
// sets bad and reads zeros from then on, checked once at the end.
type recordDecoder struct {
	b   []byte
	bad bool
	// text is b as one string; string fields are slices of it.
	text    string
	backing *recordBacking
}

// recordBacking holds the values a decoded record's pointers point at. Sized
// for MessageRecord today; a field beyond it is allocated on its own.
type recordBacking struct {
	strings    [16]string
	ids        [8]uuid.UUID
	times      [8]time.Time
	ns, ni, nt int
}

func (d *recordDecoder) take(n int) []byte {
	if d.bad || n < 0 || len(d.b) < n {
		d.bad = true
		return nil
	}
	out := d.b[:n]
	d.b = d.b[n:]
	return out
}

func (d *recordDecoder) byte() byte {
	if got := d.take(1); got != nil {
		return got[0]
	}
	return 0
}

func (d *recordDecoder) bool() bool { return d.byte() == 1 }

func (d *recordDecoder) uvarint() uint64 {
	if d.bad {
		return 0
	}
	v, n := binary.Uvarint(d.b)
	if n <= 0 {
		d.bad = true
		return 0
	}
	d.b = d.b[n:]
	return v
}

func (d *recordDecoder) varint() int64 {
	if d.bad {
		return 0
	}
	v, n := binary.Varint(d.b)
	if n <= 0 {
		d.bad = true
		return 0
	}
	d.b = d.b[n:]
	return v
}

func (d *recordDecoder) string() string {
	n := d.uvarint()
	if n > uint64(len(d.b)) {
		d.bad = true
		return ""
	}
	start := len(d.text) - len(d.b)
	if d.take(int(n)) == nil && n > 0 {
		return ""
	}
	return d.text[start : start+int(n)]
}

func (d *recordDecoder) stringPtr() *string {
	if d.byte() == 0 {
		return nil
	}
	s := d.string()
	if back := d.backing; back.ns < len(back.strings) {
		back.strings[back.ns] = s
		back.ns++
		return &back.strings[back.ns-1]
	}
	spill := new(string) // not &s: that would heap-allocate s on every call
	*spill = s
	return spill
}

func (d *recordDecoder) uuid() uuid.UUID {
	var id uuid.UUID
	copy(id[:], d.take(16))
	return id
}

func (d *recordDecoder) uuidPtr() *uuid.UUID {
	if d.byte() == 0 {
		return nil
	}
	id := d.uuid()
	if back := d.backing; back.ni < len(back.ids) {
		back.ids[back.ni] = id
		back.ni++
		return &back.ids[back.ni-1]
	}
	spill := new(uuid.UUID) // not &id: that would heap-allocate id on every call
	*spill = id
	return spill
}

func (d *recordDecoder) time() time.Time {
	if d.byte() == 0 {
		return time.Time{}
	}
	seconds := d.varint()
	nanos := d.uvarint()
	return time.Unix(seconds, int64(nanos)).UTC()
}

func (d *recordDecoder) timePtr() *time.Time {
	if d.byte() == 0 {
		return nil
	}
	t := d.time()
	if back := d.backing; back.nt < len(back.times) {
		back.times[back.nt] = t
		back.nt++
		return &back.times[back.nt-1]
	}
	spill := new(time.Time) // not &t: that would heap-allocate t on every call
	*spill = t
	return spill
}

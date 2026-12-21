package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fillEvery sets every field of a struct to a distinct non-zero value, pointers
// included, by reflection: a field added to MessageRecord is filled without
// this test changing, and a codec that forgot it fails the round trip.
func fillEvery(t *testing.T, v reflect.Value, seed int) {
	t.Helper()
	for i := range v.NumField() {
		field, n := v.Field(i), seed*100+i+1
		fillValue(t, v.Type().Field(i).Name, field, n)
	}
}

func fillValue(t *testing.T, name string, field reflect.Value, n int) {
	t.Helper()
	switch {
	case field.Type() == reflect.TypeOf(uuid.UUID{}):
		field.Set(reflect.ValueOf(uuid.NewSHA1(uuid.NameSpaceOID, []byte{byte(n), byte(n >> 8)})))
	case field.Type() == reflect.TypeOf(time.Time{}):
		field.Set(reflect.ValueOf(time.Unix(1_790_000_000+int64(n), int64(n)*1_001).UTC()))
	case field.Kind() == reflect.Pointer:
		inner := reflect.New(field.Type().Elem())
		fillValue(t, name, inner.Elem(), n)
		field.Set(inner)
	case field.Kind() == reflect.String:
		field.SetString(name + "-" + string(rune('a'+n%26)) + "é")
	case field.Kind() == reflect.Bool:
		field.SetBool(true)
	case field.CanInt():
		field.SetInt(int64(n) * -7)
	case field.CanUint():
		field.SetUint(uint64(n))
	default:
		t.Fatalf("field %s has kind %s the codec test cannot fill: extend fillValue and the codec",
			name, field.Kind())
	}
}

func TestTheRecordCodecKeepsEveryField(t *testing.T) {
	var full MessageRecord
	fillEvery(t, reflect.ValueOf(&full).Elem(), 1)
	got, err := decodeRecord(appendRecord(nil, &full))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, full) {
		t.Fatalf("round trip lost a field:\n got %+v\nwant %+v", got, full)
	}
	// Every field set alone, so no field's encoding can hide another's.
	v := reflect.ValueOf(&full).Elem()
	for i := range v.NumField() {
		var one MessageRecord
		reflect.ValueOf(&one).Elem().Field(i).Set(v.Field(i))
		got, err := decodeRecord(appendRecord(nil, &one))
		if err != nil || !reflect.DeepEqual(got, one) {
			t.Errorf("%s alone: %v, %+v", v.Type().Field(i).Name, err, got)
		}
	}
	// Nil pointers and pointers to zero values stay distinct.
	empty, zero := "", time.Time{}
	sparse := MessageRecord{Email: &empty, SentAt: &zero}
	if got, _ := decodeRecord(appendRecord(nil, &sparse)); !reflect.DeepEqual(got, sparse) {
		t.Errorf("pointer to zero: %+v", got)
	}
	// A cut buffer is refused, never half-read.
	encoded := appendRecord(nil, &full)
	for cut := range len(encoded) {
		if _, err := decodeRecord(encoded[:cut]); err == nil {
			t.Fatalf("a record cut at %d of %d decoded", cut, len(encoded))
		}
	}
}

// Find returns exactly the newest row, whole, and the ref it was held under.
func TestRecentSendsReturnsTheWholeHeldRow(t *testing.T) {
	var record MessageRecord
	fillEvery(t, reflect.ValueOf(&record).Elem(), 3)
	recent := NewRecentSends(4)
	created := time.Date(2026, 12, 20, 10, 0, 0, 123, time.UTC)
	recent.landed(nil, []MessageRef{{Key: "AIRTEL:9", TenantID: record.TenantID,
		MessageID: record.ID, CreatedAt: created, Record: &record}})
	ref, got, ok := recent.Find("AIRTEL:9")
	if !ok || !reflect.DeepEqual(got, record) {
		t.Fatalf("held row changed: %v %+v", ok, got)
	}
	if ref.Key != "AIRTEL:9" || ref.MessageID != record.ID || ref.TenantID != record.TenantID ||
		!ref.CreatedAt.Equal(created) || ref.Record != nil {
		t.Fatalf("ref = %+v", ref)
	}
	if _, _, ok := recent.Find("AIRTEL:90"); ok {
		t.Fatal("a key never held was found")
	}
}

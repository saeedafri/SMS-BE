package store

import (
	"sort"
	"testing"

	"github.com/google/uuid"
)

// review-sendpath-money finding 11: one tenant's refund entries lock its
// wallet rows in the same order whatever order the messages came in.
func TestRefundEntriesLockWalletsInCurrencyOrder(t *testing.T) {
	campaign := uuid.MustParse("00000000-0000-0000-0000-0000000000aa")
	a := []entryKey{{currency: "USD"}, {currency: "INR", campaign: campaign}, {currency: "INR"}, {currency: "AED"}}
	b := []entryKey{{currency: "INR"}, {currency: "AED"}, {currency: "INR", campaign: campaign}, {currency: "USD"}}
	for _, keys := range [][]entryKey{a, b} {
		sort.Slice(keys, func(i, j int) bool { return entryLess(keys[i], keys[j]) })
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("orders differ at %d: %v vs %v", i, a, b)
		}
	}
	if a[0].currency != "AED" || a[3].currency != "USD" {
		t.Errorf("not by currency first: %v", a)
	}
}

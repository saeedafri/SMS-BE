package store

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSumRollupsFoldsRowsThatShareAKey(t *testing.T) {
	tenant, hour := uuid.New(), time.Now().Truncate(time.Hour)
	row := RollupRow{TenantID: tenant, Hour: hour, Channel: "SMS", Country: "IN", Status: "accepted",
		MessageCount: 1, SegmentCount: 2, CostMinor: 12, Currency: "INR"}
	other := row
	other.Status = "rejected"
	got := SumRollups([]RollupRow{row, row, other, row})
	if len(got) != 2 || got[0].MessageCount != 3 || got[0].SegmentCount != 6 || got[0].CostMinor != 36 ||
		got[1].MessageCount != 1 {
		t.Fatalf("got %+v", got)
	}
}

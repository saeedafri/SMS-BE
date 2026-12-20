package store_test

import (
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/store"
)

func TestTheLegalFloorKeepsTheRecordAndLetsTheContentGo(t *testing.T) {
	from := time.Date(2027, 5, 13, 0, 0, 0, 0, time.UTC)
	dpdp := store.LegalFloor{Days: 365, From: from}
	before, after := from.Add(-time.Hour), from.Add(time.Hour)
	days := func(at time.Time, d int) time.Time { return at.AddDate(0, 0, -d) }

	for _, c := range []struct {
		name          string
		now           time.Time
		tenant        int
		floor         store.LegalFloor
		rows, content time.Time
	}{
		{"before the date, a 30-day tenant loses whole rows at 30", before, 30, dpdp, days(before, 30), time.Time{}},
		{"before the date, 365 days is the table TTL's to erase", before, 365, dpdp, time.Time{}, time.Time{}},
		{"from the date, a 30-day tenant keeps the record a year, the text 30 days", after, 30, dpdp, time.Time{}, days(after, 30)},
		{"from the date, a 180-day tenant's text goes at 180", after, 180, dpdp, time.Time{}, days(after, 180)},
		{"from the date, a 365-day tenant keeps both a year", after, 365, dpdp, time.Time{}, time.Time{}},
		{"on the date itself the floor is in force", from, 90, dpdp, time.Time{}, days(from, 90)},
		{"no floor configured", after, 30, store.LegalFloor{}, days(after, 30), time.Time{}},
		{"a shorter floor still deletes rows, at the floor", after, 30, store.LegalFloor{Days: 180, From: from},
			days(after, 180), days(after, 30)},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan := store.PlanRetention(c.now, c.tenant, c.floor)
			if !plan.RowsBefore.Equal(c.rows) || !plan.ContentBefore.Equal(c.content) {
				t.Fatalf("rows before %s, content before %s; want %s and %s",
					plan.RowsBefore, plan.ContentBefore, c.rows, c.content)
			}
		})
	}
}

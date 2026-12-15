package api

import "testing"

func TestLoggedQueriesHidePhoneNumbersAndEmails(t *testing.T) {
	cases := map[string]string{
		"recipient=%2B919876543210&limit=50": "recipient=%2B******3210&limit=50",
		"to=9876543210":                      "to=******3210",
		"q=asha.k%40example.com&page=2":      "q=***%40example.com&page=2",
		"campaignId=7&from=2026-12-01":       "campaignId=7&from=2026-12-01",
	}
	for query, want := range cases {
		if got := maskPersonal(query); got != want {
			t.Errorf("maskPersonal(%q) = %q, want %q", query, got, want)
		}
	}
}

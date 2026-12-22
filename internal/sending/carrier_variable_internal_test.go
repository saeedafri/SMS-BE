package sending

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// carrierVariableTooLong is the one rule all three send paths ask: sendOne,
// the coalescer's planMixedBatch and a campaign page's prepareBatch.
func TestCarrierVariableTooLong(t *testing.T) {
	template := store.Template{ID: uuid.New(), Variables: []string{"first_name", "code"}}
	ok := map[string]string{"first_name": "Priya", "code": strings.Repeat("9", 30)}
	long := map[string]string{"first_name": "Priya", "code": strings.Repeat("9", 31)}
	linked := store.Template{ID: uuid.New(), Variables: []string{"first_name", "link", "track_url"}}

	cases := []struct {
		name     string
		channel  string
		carrier  string
		template store.Template
		values   map[string]string
		want     string
	}{
		{"airtel, 30 characters", "RCS", "AIRTEL", template, ok, ""},
		{"airtel, 31 characters", "RCS", "AIRTEL", template, long, "code"},
		// A value nobody filled is an empty string, which is not too long;
		// the unresolved-variable rule speaks for it.
		{"airtel, missing value", "RCS", "AIRTEL", template, map[string]string{}, ""},
		// No carrier configured: the sandbox, where no limit applies.
		{"sandbox", "RCS", "", template, long, ""},
		{"vi has no documented limit", "RCS", "VI", template, long, ""},
		{"sms is DLT's rule, not this one", "SMS", "", template, long, ""},
		{"no template", "RCS", "AIRTEL", store.Template{}, long, ""},
		// A value passed for a name the template does not declare never
		// reaches Airtel, so it cannot be refused there.
		{"undeclared name", "RCS", "AIRTEL", template,
			map[string]string{"other": strings.Repeat("x", 40)}, ""},
		// A link slot is exempt, as DLT's {#url#} is: Relay's tracked link
		// (https://<host>/l/<code>) is longer than 30 characters, and Airtel's
		// #15 is about text variables; a link's place is actionUrlVariables,
		// which Airtel checks only for being a URL (#19-21).
		{"link slot", "RCS", "AIRTEL", linked,
			map[string]string{"first_name": "Priya", "link": "https://links.relay.test/l/Ab3dE7x"}, ""},
		{"url slot", "RCS", "AIRTEL", linked,
			map[string]string{"first_name": "Priya", "track_url": strings.Repeat("u", 60)}, ""},
		// The exemption is the link's alone: the other slots are still held.
		{"long name beside a link", "RCS", "AIRTEL", linked,
			map[string]string{"first_name": strings.Repeat("x", 31), "link": "https://l.test/l/a"},
			"first_name"},
	}
	for _, c := range cases {
		if got := carrierVariableTooLong(c.channel, c.carrier, c.template, c.values); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

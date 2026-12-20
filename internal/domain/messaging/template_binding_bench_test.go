package messaging

import "testing"

// The gate's template check, once per recipient. "same-body" is a campaign
// page whose rendered text repeats; "fixed" a template with no variables.
func BenchmarkMatchesTemplate(b *testing.B) {
	cases := map[string][2]string{
		"same-body": {"Hi {{firstName}}, your order has shipped and arrives tomorrow.",
			"Hi Customer, your order has shipped and arrives tomorrow."},
		"fixed": {"Your order has shipped and arrives tomorrow. - ACME",
			"Your order has shipped and arrives tomorrow. - ACME"},
	}
	for name, c := range cases {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if !MatchesTemplate(c[0], c[1]) {
					b.Fatal("no match")
				}
			}
		})
	}
}

// The remembered verdict is the verdict for THAT text: alternating a match and
// a mismatch on one template, from many goroutines, never returns the other's.
func TestTheRememberedTemplateVerdictBelongsToItsText(t *testing.T) {
	template := "Hi {{firstName}}, your order has shipped."
	good, bad := "Hi Asha, your order has shipped.", "Hi Asha, your order was cancelled."
	done := make(chan struct{})
	for g := range 8 {
		go func() {
			defer func() { done <- struct{}{} }()
			for i := range 2_000 {
				text, want := good, true
				if (i+g)%2 == 0 {
					text, want = bad, false
				}
				if MatchesTemplate(template, text) != want {
					t.Errorf("%q: got %t", text, !want)
					return
				}
			}
		}()
	}
	for range 8 {
		<-done
	}
}

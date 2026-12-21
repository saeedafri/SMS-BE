package compliance

import "testing"

// The per-recipient link check of a campaign page: most Indian transactional
// SMS carry no link, some carry one approved link.
func BenchmarkUnapprovedLink(b *testing.B) {
	approved := []string{"acme.in", "www.acme.co.in", "track.acme.in"}
	for name, text := range map[string]string{
		"no-link":   "Dear customer, your order 70421 has shipped and arrives tomorrow. - ACME",
		"with-link": "Dear customer, your order 70421 has shipped. Track: https://track.acme.in/o/70421 - ACME",
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				_, _ = UnapprovedLink(text, approved)
			}
		})
	}
}

// The "://" shortcut finds no fewer links than the pattern.
func TestTheLinkShortcutMissesNoLink(t *testing.T) {
	for text, want := range map[string]int{
		"no link here":                       0,
		"Visit HTTPS://Acme.in/x now":        1,
		"http://a.in and https://b.in/p?q=1": 2,
		"see http:/broken or acme.in":        0,
		"ftp://x.in is not a web link":       0,
	} {
		if got := len(LinksIn(text)); got != want {
			t.Errorf("%q: %d links, want %d", text, got, want)
		}
		if got := len(linkPattern.FindAllString(text, -1)); got != want {
			t.Errorf("%q: the pattern itself finds %d, want %d", text, got, want)
		}
	}
	if host, _ := UnapprovedLink("no link", nil); host != "" {
		t.Error("a text with no link needs no approved list")
	}
	if host, _ := UnapprovedLink("go to https://evil.in", []string{"acme.in"}); host != "evil.in" {
		t.Errorf("an unlisted host passed: %q", host)
	}
}

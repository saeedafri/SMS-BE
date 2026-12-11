package connector

import "testing"

// A tenant controls its domain's A record, so it can point the name at our own
// loopback or private network. The certificate check must never dial there.
func TestDomainDialerRefusesInternalAddresses(t *testing.T) {
	if domainDialer.Control == nil {
		t.Fatal("the domain dialer has no address guard")
	}
	for _, address := range []string{"127.0.0.1:443", "10.0.0.1:443", "169.254.169.254:443", "[::1]:443"} {
		if domainDialer.Control("tcp", address, nil) == nil {
			t.Errorf("%s was allowed", address)
		}
	}
	if err := domainDialer.Control("tcp", "93.184.216.34:443", nil); err != nil {
		t.Errorf("a public address was refused: %v", err)
	}
}

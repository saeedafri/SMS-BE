package connector

import "testing"

// A tenant controls its domain's A record, so it can point the name at our own
// loopback or private network. The certificate check must never dial there.
func TestDomainDialerRefusesInternalAddresses(t *testing.T) {
	if domainDialer.Control == nil {
		t.Fatal("the domain dialer has no address guard")
	}
	for _, address := range []string{"127.0.0.1:443", "10.0.0.1:443", "169.254.169.254:443", "[::1]:443",
		"240.0.0.1:443", "255.255.255.255:443", "198.18.0.1:443", "192.0.0.8:443",
		"[64:ff9b::a00:1]:443", "[2002:a00:1::1]:443", "[2001::1]:443", "[::ffff:127.0.0.1]:443"} {
		if domainDialer.Control("tcp", address, nil) == nil {
			t.Errorf("%s was allowed", address)
		}
	}
	for _, address := range []string{"93.184.216.34:443", "[2606:2800:220:1:248:1893:25c8:1946]:443"} {
		if err := domainDialer.Control("tcp", address, nil); err != nil {
			t.Errorf("a public address was refused: %v", err)
		}
	}
}

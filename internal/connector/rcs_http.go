package connector

import (
	"crypto/tls"
	"net/http"
	"time"
)

// rcsHTTP is the client every RCS gateway uses unless a test gives it its own.
//
// It used to be a bare http.Client on Go's default transport, which keeps two
// idle connections per host. A campaign has 16 requests in flight per carrier
// (32 campaigns: 512), so most requests closed their connection afterwards and
// the next one paid a fresh TLS handshake: measured at 256 in flight, 75% of
// requests opened a new connection, 1,236 us of CPU a message against 59 us
// with connections kept, and 38% less throughput (throughput study, 20 Dec 2026).
var rcsHTTP = newRCSClient(nil)

// newRCSClient builds that client; tlsConfig is for tests that trust their own
// certificate.
func newRCSClient(tlsConfig *tls.Config) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Idle connections kept per carrier host: enough for every request a full
	// set of campaigns has in flight, so a finished request hands its
	// connection to the next instead of closing it.
	transport.MaxIdleConns = 4096
	transport.MaxIdleConnsPerHost = 1024
	transport.IdleConnTimeout = 90 * time.Second
	transport.ForceAttemptHTTP2 = true
	if tlsConfig != nil {
		transport.TLSClientConfig = tlsConfig
	}
	return &http.Client{Timeout: 15 * time.Second, Transport: transport}
}

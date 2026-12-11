// Package webhook signs and delivers outbound event payloads.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// HTTPClient has a short timeout because a customer's slow endpoint must not hold
// our worker open. Redirects are refused: following one would send a signed
// payload somewhere the customer never registered.
//
// Every connection is checked after DNS resolution. ValidateURL only sees a
// hostname, and a name that resolves to 169.254.169.254 or 10.0.0.5 would
// otherwise reach the instance metadata service or our own network. No proxy,
// for the same reason: the check must see the address actually dialled.
var HTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: publicOnlyTransport(),
}

func publicOnlyTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = (&net.Dialer{Timeout: 5 * time.Second, Control: RefuseInternal}).DialContext
	return transport
}

// RefuseInternal runs on the resolved address just before each connect, as a
// net.Dialer Control: anything not public is refused.
func RefuseInternal(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || isInternal(ip) {
		return fmt.Errorf("refusing to connect to %s: not a public address", host)
	}
	return nil
}

// Result is what one delivery attempt produced.
type Result struct {
	Outcome         string
	HTTPStatus      *int
	ResponseSnippet *string
	Payload         []byte
}

// Sign computes the signature a receiver verifies.
//
// The timestamp is inside the signed string, not merely alongside it. Signing
// the body alone lets an attacker who captures one request replay it forever;
// binding the timestamp means a receiver can reject anything older than its
// tolerance window and the signature still covers that decision.
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", timestamp)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Deliver posts a signed payload and reports what happened.
func Deliver(ctx context.Context, endpoint, eventType string, payload []byte, secret string) Result {
	return DeliverWith(ctx, endpoint, eventType, payload, secret, nil)
}

// DeliverWith is Deliver plus the customer's own request headers, which a vendor
// integration needs to carry its API key. They cannot override ours.
func DeliverWith(ctx context.Context, endpoint, eventType string, payload []byte, secret string,
	headers map[string]string) Result {

	timestamp := time.Now().Unix()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		bytes.NewReader(payload))
	if err != nil {
		return failed(payload, fmt.Sprintf("could not build request: %v", err))
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Relay-Event", eventType)
	request.Header.Set("X-Relay-Timestamp", strconv.FormatInt(timestamp, 10))
	request.Header.Set("X-Relay-Signature", "v1="+Sign(secret, timestamp, payload))
	for name, value := range headers {
		if !ReservedHeader(name) {
			request.Header.Set(name, value)
		}
	}

	response, err := HTTPClient.Do(request)
	if err != nil {
		// A network failure is recorded as a failed attempt rather than an
		// error, because it is the customer's endpoint that failed and they
		// need to see that in the delivery log.
		return failed(payload, truncate(err.Error()))
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, 512))
	snippet := truncate(string(body))
	status := response.StatusCode
	outcome := "failed"
	// Any 2xx is success. A 3xx is not: we refuse redirects, so a redirect
	// means the payload was never accepted where it was registered.
	if status >= 200 && status < 300 {
		outcome = "succeeded"
	}
	return Result{Outcome: outcome, HTTPStatus: &status,
		ResponseSnippet: &snippet, Payload: payload}
}

func failed(payload []byte, detail string) Result {
	return Result{Outcome: "failed", ResponseSnippet: &detail, Payload: payload}
}

func truncate(value string) string {
	const limit = 300
	if len(value) > limit {
		return value[:limit]
	}
	return value
}

// SamplePayload is the body of a test event. It mirrors a real
// message.delivered payload so a customer's parser is exercised properly
// rather than against a shape that never occurs in production.
func SamplePayload() []byte {
	return []byte(`{"event":"message.delivered","data":{` +
		`"messageId":"00000000-0000-0000-0000-000000000000",` +
		`"status":"delivered","msisdn":"+919876543210","segments":1,` +
		`"test":true}}`)
}

// ValidateURL refuses endpoints we must not sign payloads for.
//
// Plain http leaks message content and lets anyone on the path forge our
// events. Private and loopback addresses are refused because an endpoint
// pointing at our own network turns the webhook sender into an SSRF primitive
// — a tenant could otherwise use it to probe internal services from inside our
// perimeter.
func ValidateURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return errors.New("That URL could not be parsed.")
	}
	if parsed.Scheme != "https" {
		return errors.New("Webhook endpoints must use https.")
	}
	host := parsed.Hostname()
	if host == "" {
		return errors.New("That URL has no host.")
	}
	if ip := net.ParseIP(host); ip != nil && isInternal(ip) {
		return errors.New("That address is not routable on the public internet.")
	}
	return nil
}

// reservedNets are not public, or embed an IPv4 address that a gateway would
// reach for us (NAT64, 6to4, Teredo): none is a place a customer's server lives.
var reservedNets = func() []*net.IPNet {
	var nets []*net.IPNet
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32"} {
		_, network, _ := net.ParseCIDR(cidr)
		nets = append(nets, network)
	}
	return nets
}()

func isInternal(ip net.IP) bool {
	for _, network := range reservedNets {
		if network.Contains(ip) {
			return true
		}
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// ValidateCIDR rejects a malformed allowlist entry. Storing one would silently
// match nothing and lock a tenant out of their own API with no indication why.
func ValidateCIDR(value string) error {
	if _, _, err := net.ParseCIDR(value); err != nil {
		// A bare address is a reasonable thing to type, so it is accepted and
		// treated as a single-host range rather than rejected pedantically.
		if net.ParseIP(value) == nil {
			return errors.New("That is not a valid IP address or CIDR range.")
		}
	}
	return nil
}

// ReservedHeader says whether a customer may not set this header: ours, and the
// ones that would change what the request is.
func ReservedHeader(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "x-relay-") {
		return true
	}
	switch lower {
	case "host", "content-length", "content-type", "transfer-encoding", "connection",
		"upgrade", "te", "trailer", "proxy-authorization", "proxy-authenticate", "expect":
		return true
	}
	return false
}

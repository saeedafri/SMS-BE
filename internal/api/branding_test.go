package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (h *harness) publicBranding(host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/v1/branding/public?host="+host, nil)
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func uniqueDomain() string { return "login-" + uuid.NewString()[:8] + ".example.org" }

var brandBody = func(domain string) map[string]any {
	return map[string]any{"displayName": "Acme Messaging", "logoUrl": "https://cdn.example.org/logo.png",
		"primaryColor": "#1A73E8", "secondaryColor": "#202124", "supportEmail": "help@example.org",
		"customDomain": domain}
}

// A custom domain is stored at once and served only after the owner proves
// control of it in DNS; a squatter's claim never themes anybody's page.
func TestACustomDomainIsServedOnlyOnceItsDNSProofExists(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	domain := uniqueDomain()

	res := h.do(http.MethodPut, "/v1/branding", tenant.Token, brandBody(strings.ToUpper(domain)))
	var out struct {
		DomainVerified bool
		CustomDomain   string
		DNSRecord      struct{ Type, Name, Value string }
	}
	_ = json.Unmarshal(res.Body, &out)
	if res.Code != 200 || out.CustomDomain != domain || out.DomainVerified ||
		out.DNSRecord.Name != "_relay-verify."+domain || !strings.HasPrefix(out.DNSRecord.Value, "relay-verify=") {
		t.Fatalf("put = %d %s", res.Code, res.Body)
	}
	if rec := h.publicBranding(domain); rec.Code != 404 {
		t.Fatalf("an unverified domain was served: %d %s", rec.Code, rec.Body)
	}

	// Wrong record: still not served.
	h.server.TXT = func(context.Context, string) ([]string, error) { return []string{"relay-verify=nope"}, nil }
	res = h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil)
	if !strings.Contains(string(res.Body), `"domainVerified":false`) || h.publicBranding(domain).Code != 404 {
		t.Fatalf("a wrong record verified: %s", res.Body)
	}
	// The right record.
	h.server.TXT = func(_ context.Context, name string) ([]string, error) {
		if name != "_relay-verify."+domain {
			t.Errorf("looked up %q", name)
		}
		return []string{"v=spf1 -all", out.DNSRecord.Value}, nil
	}
	if res = h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil); !strings.Contains(string(res.Body), `"domainVerified":true`) {
		t.Fatalf("verify = %s", res.Body)
	}
	rec := h.publicBranding(domain)
	var shown map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &shown)
	if rec.Code != 200 || shown["displayName"] != "Acme Messaging" || shown["primaryColor"] != "#1A73E8" {
		t.Fatalf("public = %d %s", rec.Code, rec.Body)
	}
	if _, leaked := shown["domainToken"]; leaked || strings.Contains(rec.Body.String(), "relay-verify") {
		t.Errorf("the public lookup leaked the verification token: %s", rec.Body)
	}

	// Changing the domain drops the proof, which was for the old name.
	other := uniqueDomain()
	h.do(http.MethodPut, "/v1/branding", tenant.Token, brandBody(other))
	if h.publicBranding(domain).Code != 404 || h.publicBranding(other).Code != 404 {
		t.Errorf("a changed domain kept serving on proof for the old one")
	}
}

func TestOnlyOneAccountMayClaimADomain(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	one, two := h.newAccount("owner"), h.newAccount("owner")
	domain := uniqueDomain()
	if res := h.do(http.MethodPut, "/v1/branding", one.Token, brandBody(domain)); res.Code != 200 {
		t.Fatalf("first claim = %d", res.Code)
	}
	if res := h.do(http.MethodPut, "/v1/branding", two.Token, brandBody(domain)); res.Code != http.StatusConflict {
		t.Errorf("second claim = %d %s, want 409", res.Code, res.Body)
	}
	var seen struct{ Configured bool }
	_ = json.Unmarshal(h.do(http.MethodGet, "/v1/branding", two.Token, nil).Body, &seen)
	if seen.Configured {
		t.Errorf("a refused claim left settings behind")
	}
}

func TestBrandingRefusesWhatCouldBreakAPageOrAPerson(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	with := func(k string, v any) map[string]any {
		b := brandBody(uniqueDomain())
		b[k] = v
		return b
	}
	for name, body := range map[string]map[string]any{
		"http logo":        with("logoUrl", "http://cdn.example.org/l.png"),
		"javascript logo":  with("logoUrl", "javascript:alert(1)"),
		"data logo":        with("logoUrl", "data:image/svg+xml,<svg/>"),
		"credentials logo": with("logoUrl", "https://u:p@cdn.example.org/l.png"),
		"css colour":       with("primaryColor", "red;background:url(x)"),
		"short colour":     with("primaryColor", "#fff"),
		"bad email":        with("supportEmail", "not-an-email"),
		"name and address": with("supportEmail", "Help <help@example.org>"),
		"ip as domain":     with("customDomain", "10.0.0.1"),
		"bare domain":      with("customDomain", "localhost"),
		"domain with path": with("customDomain", "a.example.org/x"),
		"domain with port": with("customDomain", "a.example.org:8080"),
		"long name":        with("displayName", strings.Repeat("a", 81)),
		"unknown field":    with("tenantId", uuid.NewString()),
	} {
		if res := h.do(http.MethodPut, "/v1/branding", tenant.Token, body); res.Code != 422 {
			t.Errorf("%s = %d %s, want 422", name, res.Code, res.Body)
		}
	}
	for _, host := range []string{"", "nope", "a.example.org%0d%0ax", "1.2.3.4", "unknown-" + uuid.NewString()[:6] + ".example.org"} {
		if rec := h.publicBranding(host); rec.Code != 404 {
			t.Errorf("public host %q = %d, want 404", host, rec.Code)
		}
	}
	if res := h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil); res.Code != 409 {
		t.Errorf("verify with no domain = %d, want 409", res.Code)
	}
	member := h.newAccount("member")
	if res := h.do(http.MethodPut, "/v1/branding", member.Token, brandBody(uniqueDomain())); res.Code != 403 {
		t.Errorf("member = %d, want 403", res.Code)
	}
	if res := h.do(http.MethodGet, "/v1/branding", "", nil); res.Code != 401 {
		t.Errorf("anonymous = %d, want 401", res.Code)
	}
	if res := h.do(http.MethodDelete, "/v1/branding", tenant.Token, nil); res.Code != 204 {
		t.Errorf("delete = %d", res.Code)
	}
}

// Ask 95: the name on a tenant's emails and the SMS sender its brand uses. The
// sender must be one of the tenant's own approved SMS senders.
func TestBrandingNamesAreStoredAndChecked(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant, other := h.newAccount("owner"), h.newAccount("owner")
	h.seedNamedSender(tenant, "ACMEOT", "SMS", "approved")
	h.seedNamedSender(tenant, "ACMEPD", "SMS", "pending_review")
	h.seedNamedSender(tenant, "ACMEWA", "WHATSAPP", "approved")
	h.seedNamedSender(other, "OTHRAP", "SMS", "approved")

	res := h.do(http.MethodPut, "/v1/branding", tenant.Token,
		map[string]any{"emailFromName": "  Acme Alerts ", "smsSenderName": "acmeot"})
	var out struct{ EmailFromName, SMSSenderName string }
	_ = json.Unmarshal(res.Body, &out)
	if res.Code != 200 || out.EmailFromName != "Acme Alerts" || out.SMSSenderName != "ACMEOT" {
		t.Fatalf("put = %d %s", res.Code, res.Body)
	}
	_ = json.Unmarshal(h.do(http.MethodGet, "/v1/branding", tenant.Token, nil).Body, &out)
	if out.EmailFromName != "Acme Alerts" || out.SMSSenderName != "ACMEOT" {
		t.Errorf("get lost the names: %+v", out)
	}

	res = h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"emailFromName": strings.Repeat("a", 81)})
	if res.Code != 422 || !strings.Contains(string(res.Body), `"validation_failed"`) ||
		!strings.Contains(string(res.Body), "emailFromName") {
		t.Errorf("81 characters = %d %s, want 422 naming emailFromName", res.Code, res.Body)
	}
	for _, name := range []string{"Acme\r\nBcc: victim@example.org", "ceo@bank.example", "Acme <x@evil.example>",
		`Say "hi"`, "Acme\u2028Alerts", "Acme\tAlerts", "Acme\x00"} {
		res := h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"emailFromName": name})
		if res.Code != 422 || !strings.Contains(string(res.Body), "emailFromName") {
			t.Errorf("emailFromName %q = %d %s, want 422", name, res.Code, res.Body)
		}
	}
	if res := h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"emailFromName": "Acme, Inc. (Alerts)"}); res.Code != 200 {
		t.Errorf("an ordinary company name was refused: %d %s", res.Code, res.Body)
	}
	for _, header := range []string{"ACMEPD", "ACMEWA", "OTHRAP", "NOSUCH"} {
		res := h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"smsSenderName": header})
		if res.Code != 422 || !strings.Contains(string(res.Body), `"sender_not_approved"`) {
			t.Errorf("smsSenderName %s = %d %s, want 422 sender_not_approved", header, res.Code, res.Body)
		}
	}
	_ = json.Unmarshal(h.do(http.MethodGet, "/v1/branding", tenant.Token, nil).Body, &out)
	if out.SMSSenderName != "ACMEOT" || out.EmailFromName != "Acme, Inc. (Alerts)" {
		t.Errorf("a refused PUT changed the sender: %+v", out)
	}
}

// BrandingInput is "any subset of these fields": a key that is not sent keeps
// its value, an explicit null clears it.
func TestBrandingPutKeepsFieldsItIsNotSent(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	h.seedNamedSender(tenant, "ACMEKP", "SMS", "approved")
	domain := uniqueDomain()
	body := brandBody(domain)
	body["emailFromName"], body["smsSenderName"] = "Acme", "ACMEKP"
	res := h.do(http.MethodPut, "/v1/branding", tenant.Token, body)
	var put struct{ DNSRecord struct{ Value string } }
	_ = json.Unmarshal(res.Body, &put)
	h.server.TXT = func(context.Context, string) ([]string, error) { return []string{put.DNSRecord.Value}, nil }
	if res := h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil); !strings.Contains(string(res.Body), `"domainVerified":true`) {
		t.Fatalf("verify = %s", res.Body)
	}

	if res := h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"displayName": "New"}); res.Code != 200 {
		t.Fatalf("subset put = %d %s", res.Code, res.Body)
	}
	var got struct {
		DisplayName, CustomDomain, EmailFromName, SMSSenderName, PrimaryColor string
		DomainVerified                                                        bool
	}
	_ = json.Unmarshal(h.do(http.MethodGet, "/v1/branding", tenant.Token, nil).Body, &got)
	if got.DisplayName != "New" || got.CustomDomain != domain || !got.DomainVerified ||
		got.EmailFromName != "Acme" || got.SMSSenderName != "ACMEKP" || got.PrimaryColor != "#1A73E8" {
		t.Fatalf("a subset PUT changed what it was not sent: %+v", got)
	}

	if res := h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"DISPLAYNAME": "Upper"}); res.Code != 200 ||
		!strings.Contains(string(res.Body), `"displayName":"Upper"`) {
		t.Fatalf("a key in another case was ignored: %d %s", res.Code, res.Body)
	}
	if res := h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"emailFromName": nil}); res.Code != 200 {
		t.Fatalf("null put = %d %s", res.Code, res.Body)
	}
	var cleared map[string]any
	_ = json.Unmarshal(h.do(http.MethodGet, "/v1/branding", tenant.Token, nil).Body, &cleared)
	if cleared["emailFromName"] != nil || cleared["smsSenderName"] != "ACMEKP" || cleared["displayName"] != "Upper" {
		t.Errorf("null cleared the wrong fields: %v", cleared)
	}
}

// Ask 95: once the domain is verified, branding says whether the domain serves
// a certificate for its own name: pending until it does, failed when it still
// does not 72 hours after verification, issued (for good) once it does. Only
// one request dials, and never twice within 30 seconds, whatever the tenant does.
func TestCertificateStateFollowsWhatTheDomainServes(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	dns := &fakeDomains{txt: map[string][]string{}}
	h.server.Domains = dns
	tenant := h.newAccount("owner")
	domain := uniqueDomain()
	read := func(res response) map[string]any {
		t.Helper()
		var out map[string]any
		if err := json.Unmarshal(res.Body, &out); err != nil || res.Code != 200 {
			t.Fatalf("%d %s", res.Code, res.Body)
		}
		return out
	}
	age := func(verified, checked string) {
		t.Helper()
		if _, err := h.admin.Exec(context.Background(), `UPDATE tenant_branding
			SET domain_verified_at = now() - $2::interval, certificate_checked_at = now() - $3::interval
			WHERE tenant_id = $1`, tenant.TenantID, verified, checked); err != nil {
			t.Fatal(err)
		}
	}
	get := func() map[string]any { return read(h.do(http.MethodGet, "/v1/branding", tenant.Token, nil)) }

	put := read(h.do(http.MethodPut, "/v1/branding", tenant.Token, brandBody(domain)))
	if _, shown := put["certificateState"]; shown {
		t.Fatalf("an unverified domain has a certificate state: %v", put)
	}
	token := put["dnsRecord"].(map[string]any)["value"].(string)
	h.server.TXT = func(context.Context, string) ([]string, error) { return []string{token}, nil }

	verified := read(h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil))
	if verified["certificateState"] != "pending" || verified["certificateCheckedAt"] == nil || dns.dials.Load() != 1 {
		t.Fatalf("verified, not serving = %v after %d dials, want pending with a check time", verified, dns.dials.Load())
	}
	// Verifying again at once, or reading, does not dial again.
	dns.https = true
	read(h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil))
	if got := get(); got["certificateState"] != "pending" || dns.dials.Load() != 1 {
		t.Fatalf("re-verify inside 30 s = %v after %d dials, want pending and no new dial", got, dns.dials.Load())
	}

	dns.https = false
	age("73 hours", "11 minutes")
	if got := get(); got["certificateState"] != "failed" {
		t.Fatalf("not serving 73 h after verification = %v, want failed", got)
	}

	// Many readers at once: one dial.
	dns.https = true
	age("73 hours", "11 minutes")
	before := dns.dials.Load()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); h.do(http.MethodGet, "/v1/branding", tenant.Token, nil) }()
	}
	wg.Wait()
	if n := dns.dials.Load() - before; n != 1 {
		t.Errorf("8 concurrent reads dialled %d times, want 1", n)
	}
	if got := get(); got["certificateState"] != "issued" {
		t.Fatalf("serving = %v, want issued", got)
	}

	// Issued stays issued: one bad handshake a day later is not a regression.
	dns.https = false
	age("100 hours", "25 hours")
	before = dns.dials.Load()
	if got := get(); got["certificateState"] != "issued" || dns.dials.Load() != before {
		t.Errorf("issued domain a day later = %v after %d dials, want issued and no dial", got, dns.dials.Load()-before)
	}

	// A new domain starts over, but the 30 s floor still holds.
	changed := read(h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"customDomain": uniqueDomain()}))
	if _, shown := changed["certificateState"]; shown {
		t.Errorf("a changed domain kept the old one's certificate state: %v", changed)
	}
	var stored *string
	_ = h.admin.QueryRow(context.Background(), `SELECT certificate_state FROM tenant_branding WHERE tenant_id = $1`,
		tenant.TenantID).Scan(&stored)
	if stored != nil {
		t.Errorf("the stored certificate state survived a domain change: %s", *stored)
	}
	if _, err := h.admin.Exec(context.Background(), `UPDATE tenant_branding SET certificate_checked_at = now()
		WHERE tenant_id = $1`, tenant.TenantID); err != nil {
		t.Fatal(err)
	}
	before = dns.dials.Load()
	read(h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil))
	if dns.dials.Load() != before {
		t.Errorf("changing the domain and re-verifying dialled inside the 30 s floor")
	}
}

// Ask 95: a custom domain pointed at the API is themed by its own Host, with
// no ?host= needed. ?host= still wins when both are present.
func TestPublicBrandingResolvesByRequestHost(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	h.server.Domains = &fakeDomains{txt: map[string][]string{}}
	tenant, unverified := h.newAccount("owner"), h.newAccount("owner")
	domain, pending := uniqueDomain(), uniqueDomain()
	var put struct{ DNSRecord struct{ Value string } }
	_ = json.Unmarshal(h.do(http.MethodPut, "/v1/branding", tenant.Token, brandBody(domain)).Body, &put)
	h.server.TXT = func(context.Context, string) ([]string, error) { return []string{put.DNSRecord.Value}, nil }
	h.do(http.MethodPost, "/v1/branding/verify-domain", tenant.Token, nil)
	h.do(http.MethodPut, "/v1/branding", unverified.Token, brandBody(pending))

	byHost := func(path, host string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.router.ServeHTTP(rec, req)
		return rec
	}
	rec := byHost("/v1/branding/public", strings.ToUpper(domain)+":443")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Acme Messaging") {
		t.Fatalf("own host = %d %s", rec.Code, rec.Body)
	}
	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Host") {
		t.Errorf("Vary = %q, want Host", vary)
	}
	if rec := byHost("/v1/branding/public", domain); rec.Code != 200 {
		t.Errorf("own host without port = %d", rec.Code)
	}
	for _, host := range []string{pending, "srv2130239.hstgr.cloud", "127.0.0.1:8080"} {
		if rec := byHost("/v1/branding/public", host); rec.Code != 404 {
			t.Errorf("host %s = %d, want 404", host, rec.Code)
		}
	}
	if rec := byHost("/v1/branding/public?host="+pending, domain); rec.Code != 404 {
		t.Errorf("?host= did not win over Host: %d", rec.Code)
	}
}

// Two people saving different fields at the same moment both keep their change.
func TestConcurrentBrandingPutsLoseNothing(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	h.do(http.MethodPut, "/v1/branding", tenant.Token, map[string]any{"displayName": "Start"})
	for round := range 15 {
		name, email := fmt.Sprintf("Name %d", round), fmt.Sprintf("help%d@example.org", round)
		var wg sync.WaitGroup
		for _, body := range []map[string]any{{"displayName": name}, {"supportEmail": email}} {
			wg.Add(1)
			go func() { defer wg.Done(); h.do(http.MethodPut, "/v1/branding", tenant.Token, body) }()
		}
		wg.Wait()
		var got struct{ DisplayName, SupportEmail string }
		_ = json.Unmarshal(h.do(http.MethodGet, "/v1/branding", tenant.Token, nil).Body, &got)
		if got.DisplayName != name || got.SupportEmail != email {
			t.Fatalf("round %d lost an update: %+v", round, got)
		}
	}
}

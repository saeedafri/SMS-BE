package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/saeedafri/sms-be/internal/store"
)

// White-label branding. Mounted directly until the contract declares it.
// GET /v1/branding/public is unauthenticated: it is what a custom sign-in
// domain's page calls to theme itself, and returns only what is already public
// on that page.
func (s *Server) mountBrandingRoutes(r chi.Router) {
	r.Get("/v1/branding", s.getBranding)
	r.Put("/v1/branding", s.putBranding)
	r.Delete("/v1/branding", s.deleteBranding)
	r.Post("/v1/branding/verify-domain", s.verifyBrandingDomain)
	r.Get("/v1/branding/public", s.publicBranding)
}

var (
	hexColour  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}$`)
)

type brandingBody struct {
	DisplayName    *string `json:"displayName"`
	LogoURL        *string `json:"logoUrl"`
	PrimaryColor   *string `json:"primaryColor"`
	SecondaryColor *string `json:"secondaryColor"`
	SupportEmail   *string `json:"supportEmail"`
	CustomDomain   *string `json:"customDomain"`
	EmailFromName  *string `json:"emailFromName"`
	SMSSenderName  *string `json:"smsSenderName"`
}

func (s *Server) lookupTXT(ctx context.Context, name string) ([]string, error) {
	if s.TXT != nil {
		return s.TXT(ctx, name)
	}
	return net.DefaultResolver.LookupTXT(ctx, name)
}

func brandingOut(b store.Branding, found bool) map[string]any {
	verified := b.DomainVerifiedAt != nil
	out := map[string]any{"configured": found, "displayName": b.DisplayName, "logoUrl": b.LogoURL,
		"primaryColor": b.PrimaryColor, "secondaryColor": b.SecondaryColor, "supportEmail": b.SupportEmail,
		"customDomain": b.CustomDomain, "domainVerified": verified, "domainVerifiedAt": b.DomainVerifiedAt,
		"emailFromName": b.EmailFromName, "smsSenderName": b.SMSSenderName}
	if verified {
		state := "pending"
		if b.CertificateState != nil {
			state = *b.CertificateState
		}
		out["certificateState"] = state
		if b.CertificateState != nil && b.CertificateCheckedAt != nil {
			out["certificateCheckedAt"] = b.CertificateCheckedAt
		}
	}
	if found && b.CustomDomain != nil && !verified {
		out["dnsRecord"] = map[string]string{"type": "TXT", "name": "_relay-verify." + *b.CustomDomain,
			"value": "relay-verify=" + b.DomainToken}
	}
	return out
}

func (s *Server) brandingIdentity(w http.ResponseWriter, r *http.Request, write bool) (store.Identity, bool) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "Missing or invalid bearer token")
		return identity, false
	}
	if write && !canManageSettings(identity.Role) {
		writeError(w, http.StatusForbidden, codeForbidden, "Member role cannot change branding.")
		return identity, false
	}
	return identity, true
}

func (s *Server) getBranding(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.brandingIdentity(w, r, false)
	if !ok {
		return
	}
	b, found, err := store.GetBranding(r.Context(), s.DB, identity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "an unexpected error occurred")
		return
	}
	s.checkCertificate(r.Context(), identity, &b)
	writeJSON(w, http.StatusOK, brandingOut(b, found))
}

// checkCertificate looks at whether the verified domain serves a certificate
// for its own name, when ClaimCertificateCheck grants the look (one caller, at
// most every 10 minutes, never once issued). Nothing here issues one: a domain
// still without one 72 hours after verification is failed.
// ponytail: runs inline on GET; move to a worker if GET latency matters.
func (s *Server) checkCertificate(ctx context.Context, identity store.Identity, b *store.Branding) {
	if b.CustomDomain == nil || b.DomainVerifiedAt == nil ||
		b.CertificateState != nil && *b.CertificateState == "issued" {
		return
	}
	claimed, err := store.ClaimCertificateCheck(ctx, s.DB, identity, *b.CustomDomain)
	if err != nil {
		s.Logger.Error("claim certificate check", "error", err.Error())
		return
	}
	if !claimed {
		return
	}
	dial, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	state := "pending"
	switch {
	case s.domainChecker().ServesHTTPS(dial, *b.CustomDomain):
		state = "issued"
	case ctx.Err() != nil:
		return // the caller left; that says nothing about the domain
	case time.Since(*b.DomainVerifiedAt) > 72*time.Hour:
		state = "failed"
	}
	now := time.Now()
	if err := store.SaveCertificateCheck(ctx, s.DB, identity, *b.CustomDomain, state, now); err != nil {
		s.Logger.Error("save certificate check", "error", err.Error())
		return
	}
	b.CertificateState, b.CertificateCheckedAt = &state, &now
}

func trimmed(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

// putBranding changes only the fields it is sent ("any subset"): a key that is
// absent keeps its value, an explicit null or blank clears it.
func (s *Server) putBranding(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.brandingIdentity(w, r, true)
	if !ok {
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		if isBodyTooLarge(err) {
			writeTooLarge(w, bodyLimitFor(r))
			return
		}
		writeError(w, http.StatusUnprocessableEntity, codeValidation, "can't read the body")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var body brandingBody
	if !decodeStrict(w, r, &body) {
		return
	}
	// encoding/json matched the keys without regard to case, so presence does too.
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys)
	sent := map[string]bool{}
	for key := range keys {
		sent[strings.ToLower(key)] = true
	}

	// Looked up before the branding row is locked: one connection at a time.
	var approvedHeader string
	senderApproved := true
	if sender := trimmed(body.SMSSenderName); sent["smssendername"] && sender != nil {
		header, approved, err := store.ApprovedSMSHeader(r.Context(), s.DB, identity, *sender)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "an unexpected error occurred")
			return
		}
		approvedHeader, senderApproved = header, approved
	}

	var problem, problemCode string
	saved, err := store.EditBranding(r.Context(), s.DB, identity, func(b *store.Branding) error {
		for key, field := range map[string]struct {
			value *string
			into  **string
		}{
			"displayname": {body.DisplayName, &b.DisplayName}, "logourl": {body.LogoURL, &b.LogoURL},
			"primarycolor": {body.PrimaryColor, &b.PrimaryColor}, "secondarycolor": {body.SecondaryColor, &b.SecondaryColor},
			"supportemail": {body.SupportEmail, &b.SupportEmail}, "customdomain": {body.CustomDomain, &b.CustomDomain},
			"emailfromname": {body.EmailFromName, &b.EmailFromName}, "smssendername": {body.SMSSenderName, &b.SMSSenderName},
		} {
			if sent[key] {
				*field.into = trimmed(field.value)
			}
		}
		if problem, problemCode = checkBranding(b), codeValidation; problem != "" {
			return errBrandingRefused
		}
		if !senderApproved {
			problem, problemCode = "smsSenderName must be one of your approved SMS sender IDs.", "sender_not_approved"
			return errBrandingRefused
		}
		if approvedHeader != "" {
			b.SMSSenderName = &approvedHeader
		}
		return nil
	})
	if errors.Is(err, errBrandingRefused) {
		writeError(w, http.StatusUnprocessableEntity, problemCode, problem)
		return
	}
	if errors.Is(err, store.ErrDomainTaken) {
		writeError(w, http.StatusConflict, "conflict", "Another account already uses that domain.")
		return
	}
	if err != nil {
		s.Logger.Error("save branding", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "internal", "an unexpected error occurred")
		return
	}
	writeJSON(w, http.StatusOK, brandingOut(saved, true))
}

// errBrandingRefused aborts a branding edit that failed its checks.
var errBrandingRefused = errors.New("branding refused")

func checkBranding(b *store.Branding) string {
	if b.DisplayName != nil && len(*b.DisplayName) > 80 {
		return "displayName is at most 80 characters."
	}
	if b.EmailFromName != nil {
		if utf8.RuneCountInString(*b.EmailFromName) > 80 {
			return "emailFromName is at most 80 characters."
		}
		// It becomes the name in an email's From header: no line breaks, and
		// nothing that reads as a second address.
		if strings.IndexFunc(*b.EmailFromName, func(r rune) bool {
			return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || strings.ContainsRune(`<>"@`, r)
		}) >= 0 {
			return `emailFromName may not contain line breaks, control characters or < > " @.`
		}
	}
	if b.LogoURL != nil {
		parsed, err := url.Parse(*b.LogoURL)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
			len(*b.LogoURL) > 2048 {
			return "logoUrl must be an https URL."
		}
	}
	for name, colour := range map[string]*string{"primaryColor": b.PrimaryColor, "secondaryColor": b.SecondaryColor} {
		if colour != nil && !hexColour.MatchString(*colour) {
			return name + " must be a colour like #1A73E8."
		}
	}
	if b.SupportEmail != nil {
		if addr, err := mail.ParseAddress(*b.SupportEmail); err != nil || addr.Address != *b.SupportEmail {
			return "supportEmail must be an email address."
		}
	}
	if b.CustomDomain != nil {
		domain := strings.ToLower(*b.CustomDomain)
		if !domainName.MatchString(domain) || len(domain) > 253 || net.ParseIP(domain) != nil {
			return "customDomain must be a host name such as login.example.com."
		}
		b.CustomDomain = &domain
	}
	return ""
}

func (s *Server) deleteBranding(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.brandingIdentity(w, r, true)
	if !ok {
		return
	}
	if err := store.DeleteBranding(r.Context(), s.DB, identity); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "an unexpected error occurred")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// verifyBrandingDomain checks the DNS record. Until it passes the domain is
// stored but never served.
func (s *Server) verifyBrandingDomain(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.brandingIdentity(w, r, true)
	if !ok {
		return
	}
	b, found, err := store.GetBranding(r.Context(), s.DB, identity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "an unexpected error occurred")
		return
	}
	if !found || b.CustomDomain == nil {
		writeError(w, http.StatusConflict, "conflict", "Set a customDomain first.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	records, _ := s.lookupTXT(ctx, "_relay-verify."+*b.CustomDomain)
	want := "relay-verify=" + b.DomainToken
	for _, record := range records {
		if strings.TrimSpace(record) == want {
			if err := store.MarkDomainVerified(r.Context(), s.DB, identity); err != nil {
				writeError(w, http.StatusInternalServerError, "internal", "an unexpected error occurred")
				return
			}
			now := time.Now()
			b.DomainVerifiedAt, b.CertificateState, b.CertificateCheckedAt = &now, nil, nil
			s.checkCertificate(r.Context(), identity, &b)
			writeJSON(w, http.StatusOK, brandingOut(b, true))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"domainVerified": false,
		"message":   "We could not find the TXT record yet. DNS changes can take a while to spread.",
		"dnsRecord": map[string]string{"type": "TXT", "name": "_relay-verify." + *b.CustomDomain, "value": want}})
}

// publicBranding answers for a verified custom domain only. Unknown, unverified
// and malformed hosts all get the same 404, so the endpoint cannot be used to
// find out which domains customers have claimed. With no ?host= it reads the
// request's own Host, for a custom domain pointed at the API itself.
func (s *Server) publicBranding(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "Host")
	host := r.URL.Query().Get("host")
	if host == "" {
		host = r.Host
		if bare, _, err := net.SplitHostPort(host); err == nil {
			host = bare
		}
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if !domainName.MatchString(host) {
		writeError(w, http.StatusNotFound, codeNotFound, "no branding for that host")
		return
	}
	b, found, err := store.BrandingForHost(r.Context(), s.operatorPool(), host)
	if err != nil || !found {
		writeError(w, http.StatusNotFound, codeNotFound, "no branding for that host")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{"displayName": b.DisplayName, "logoUrl": b.LogoURL,
		"primaryColor": b.PrimaryColor, "secondaryColor": b.SecondaryColor, "supportEmail": b.SupportEmail})
}

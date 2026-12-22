// Package config loads process configuration from the environment. It fails
// fast on anything missing rather than starting a half-configured process that
// only reveals the gap under load.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/saeedafri/sms-be/internal/api"
)

type Config struct {
	DatabaseURL      string
	DatabaseAdminURL string
	ClickHouseURL    string
	RedisURL         string
	ControlAPIAddr   string
	JWTSigningKey    string
	LogLevel         string

	// ReceiptLogDir is where operator receipts are kept until settled,
	// RECEIPT_LOG_DIR. Empty disables the log: receipts are then answered as
	// soon as they are queued, and a crash loses the ones not yet settled.
	ReceiptLogDir string

	// SendJournalDir is where accepted API sends are kept until finished, so
	// the send API can answer once a batch is on disk. SEND_JOURNAL_DIR; set
	// it empty to answer only after ClickHouse and the operator, as before.
	SendJournalDir string

	// CampaignConcurrency is how many campaigns fan out at once; the rest wait,
	// still queued. CAMPAIGN_CONCURRENCY, default 32.
	CampaignConcurrency int

	// ClickHouseWriteLinger is how long a small message write may wait for
	// others to share its ClickHouse insert: CLICKHOUSE_WRITE_LINGER, a Go
	// duration, default 100ms, 0 to flush as soon as rows wait, at most 1s.
	// Fewer, larger inserts leave ClickHouse fewer parts to merge; see
	// store.MessageWriter.Run. Wire to store.DefaultWriteLinger.
	ClickHouseWriteLinger time.Duration

	// RequestLogSuccessSample keeps 1 request line in this many successful
	// sends and carrier webhooks: REQUEST_LOG_SUCCESS_SAMPLE, default 1 (every
	// line, as before). Errors, refusals and slow requests are always logged.
	// Raise it only with legal sign-off on log retention (CERT-In, DPDP); see
	// api.RequestLogSuccessSample, which it is wired to.
	RequestLogSuccessSample int

	// Transactional email. All three are optional and travel together: with no
	// ResendAPIKey the mailer logs instead of sending, which is what local
	// development and the test suite want — neither should be able to put real
	// mail in a real inbox by accident.
	//
	// AppBaseURL is the FRONTEND's origin, not this API's. It builds the links
	// in those emails, and they must land on the pages that read ?token= —
	// pointing them at the API would send every recipient to a 404.
	ResendAPIKey string
	MailFrom     string
	AppBaseURL   string

	// EnableDevEndpoints exposes /v1/dev/*, the test hooks the browser suite
	// needs to force state a real carrier would take hours to produce —
	// approving a sender, ageing a campaign, emptying a wallet, demoting the
	// caller. They default to OFF and must stay off in production: one of them
	// changes the caller's own role, and another zeroes a balance.
	EnableDevEndpoints bool

	// SignupInviteCode gates public self-registration.
	//
	// Empty means signup is open to anyone, which is the right default for a
	// development instance and the wrong one for a deployment on the public
	// internet: a stranger self-registering was one half of a go-live blocker
	// reported on 2026-08-21 (the other half being that they could then fund
	// their own wallet for nothing). Set it and callers must present the same
	// value to create an account.
	SignupInviteCode string

	// ConnectionEncryptionKey is a base64-encoded 32-byte key for the operator
	// SMPP bind passwords. Empty means no bind password can be stored — the
	// deployment can describe its connections and cannot enable one, which is a
	// safer failure than storing a carrier credential in plaintext.
	ConnectionEncryptionKey string

	// AllowGreyRoutes permits enabling a route whose compliance standing is
	// grey — traffic that reaches handsets without being registered with the
	// operator behind it.
	//
	// Off by default, and it must stay off anywhere real traffic runs. A grey
	// route delivers until the carrier notices, and then it does not: messages
	// are filtered without a report, the sender id is blocked, and in India
	// the penalty lands on the principal entity, not on us. Two of them were
	// found ACTIVE on the production deployment on 2026-08-21 with registered
	// alternatives sitting right beside them in the same corridor.
	AllowGreyRoutes bool

	// RCS carrier credentials. All optional and per-vendor: a deployment
	// configures Airtel IQ or Vi RBM, or neither, in which case capability
	// discovery answers "not configured" instead of guessing.
	//
	// RCSVendor picks between them and is only needed when both are present.
	// The two are not interchangeable at the credential level — Airtel issues a
	// static Basic blob that never expires, Vi issues OAuth client credentials
	// that mint a rate-limited token — so there is no single set of fields that
	// could serve both.
	RCSVendor string

	// MediaRoot is where uploaded files are written. Empty disables uploads
	// entirely rather than falling back to a temporary directory: brand assets
	// and identity documents that vanish on restart are worse than an endpoint
	// that says it is not configured.
	MediaRoot string
	// MediaSigningKey signs the URLs assets are read back through. Empty
	// disables uploads for the same reason — an unsigned URL is a public one.
	MediaSigningKey string
	// MediaBaseURL is the externally reachable origin a carrier fetches from.
	// Not the listen address: a URL only resolvable inside the VPC is not one a
	// carrier can fetch, and that failure lands days later at the gateway.
	MediaBaseURL string

	// LinkBaseURL is the public origin short links are built on, LINK_BASE_URL,
	// no trailing slash. Empty keeps links on the request's own origin.
	LinkBaseURL string

	RCSAirtelBaseURL   string
	RCSAirtelAuthToken string
	// The account the agent hangs off. Capability discovery does not want
	// these; template registration and send both refuse without them.
	RCSAirtelCustomerID   string
	RCSAirtelSubAccountID string

	RCSViBaseURL      string
	RCSViTokenURL     string
	RCSViClientID     string
	RCSViClientSecret string

	// Google RBM, for testing on invited handsets before an operator launch.
	// RCSGoogleServiceAccountFile is the path to the key file Google issues;
	// RCSGoogleWebhookClientToken is the client token set beside the webhook URL
	// in Google's console, which signs every callback.
	RCSGoogleBaseURL            string
	RCSGoogleServiceAccountFile string
	RCSGoogleWebhookClientToken string

	// CarrierWebhookToken authenticates the RCS delivery and template
	// callbacks. Empty leaves those routes unmounted, which is right for any
	// deployment no carrier is calling. See internal/api/carrier_webhooks.go
	// for why the secret travels in the path.
	CarrierWebhookToken string

	// CarrierWebhookIPAllowlist restricts who may post one. Airtel documents IP
	// whitelisting in both directions; this is our half.
	CarrierWebhookIPAllowlist string

	// OperatorIPAllowlist restricts /v1/operator to known networks: addresses
	// or CIDRs, comma separated. Empty means no restriction, which is right for
	// development and wrong on the public internet — an operator account sees
	// every customer, so that surface should not be reachable from everywhere.
	OperatorIPAllowlist string

	// TrustedProxies are the peers whose X-Real-IP is believed: nginx on this
	// host. TRUSTED_PROXY_CIDRS, defaulting to loopback. A malformed value stops
	// the process — trusting nobody would break every allowlist, and trusting
	// everybody would let any caller choose its own address.
	TrustedProxies []*net.IPNet

	// Abuse limits, applied to every route (carrier webhooks and /healthz
	// excepted). ABUSE_IP_PER_MINUTE bans an address that goes over;
	// ABUSE_TOKEN_PER_MINUTE refuses a credential that goes over; zero turns
	// either off. ABUSE_IGNORE_CIDRS are never limited.
	AbuseIPPerMinute    int
	AbuseTokenPerMinute int
	// AbuseKeyPerMinute is ABUSE_TOKEN_PER_MINUTE for API keys:
	// ABUSE_KEY_PER_MINUTE, a safety net far above any real send rate.
	AbuseKeyPerMinute int
	// SendRatePerSecond is how many live sends a tenant may make a second,
	// the budget GET /v1/developer/rate-limit reports: SEND_RATE_PER_SECOND,
	// zero for none.
	SendRatePerSecond int
	AbuseIgnore       []*net.IPNet

	// DNDMode is how a promotional SMS to India meets the do-not-disturb
	// register. DND_MODE:
	//   deny     (default) no register: every such message is refused
	//            dnd_check_unavailable rather than risked;
	//   operator trust the operator's own DLT scrubbing and never refuse; its
	//            DND rejection comes back as a receipt, explained dnd_blocked;
	//   ncpr     a register lookup. No client is built yet, so it refuses
	//            exactly as deny does until one is.
	DNDMode string

	// ApprovedLinkCountries are the countries whose SMS may link only to hosts
	// on the tenant's approved list. APPROVED_LINK_COUNTRIES, comma separated,
	// default IN; "none" switches the rule off everywhere.
	ApprovedLinkCountries map[string]bool

	// LinkDomainTarget is the host a tenant's own link domain must CNAME to.
	// LINK_DOMAIN_TARGET; empty means this deployment offers no link domains.
	LinkDomainTarget string

	// BFFClientIPToken lets the dashboard server name its user's address.
	// BFF_CLIENT_IP_TOKEN; empty disables it. At least 32 bytes when set.
	BFFClientIPToken string

	// DLTTelemarketerChain is every telemarketer DLT id between a customer's
	// principal entity and the operator, comma separated, ending with Relay's
	// own. Hashed into TLV 5122 on every SMS; TRAI has rejected messages
	// without a valid PE-TM chain since 11 December 2024. Empty sends none.
	DLTTelemarketerChain []string

	// MessageLogLegalMinDays and MessageLogLegalMinFrom are the legal floor on
	// the per-message record: kept at least this many days, whatever the
	// tenant chose, from this date. DPDP Rules 2025 r.8(3) (in force 13 May
	// 2027) requires "personal data, associated traffic data and other logs
	// of the processing" for one year from the processing, then erasure.
	// MESSAGE_LOG_LEGAL_MIN_DAYS, default 365, 0 for none, at most 365 (the
	// messages table TTL, db/clickhouse/004, would erase sooner than a longer
	// floor promises). MESSAGE_LOG_LEGAL_MIN_FROM, YYYY-MM-DD, default
	// 2027-05-13. The tenant's setting still governs the message content.
	MessageLogLegalMinDays int
	MessageLogLegalMinFrom time.Time

	// SMPPEnvironment picks which operator connections are bound: "live" or
	// "test". Test binds are for operator acceptance; they must never carry
	// customer traffic on a live deployment by accident.
	SMPPEnvironment string

	// Multinode is the multi-server switchboard: bus driver, Kafka, node
	// identity, bind leases. All off by default; see multinode.go.
	Multinode Multinode
}

// ClickHouseURL is deliberately not required: message logs arrive in Stage 5,
// and until then the process runs correctly without it.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		DatabaseAdminURL: os.Getenv("DATABASE_ADMIN_URL"),
		ClickHouseURL:    os.Getenv("CLICKHOUSE_URL"),
		RedisURL:         os.Getenv("REDIS_URL"),
		ControlAPIAddr:   envOr("CONTROL_API_ADDR", ":8080"),
		JWTSigningKey:    os.Getenv("JWT_SIGNING_KEY"),
		LogLevel:         envOr("LOG_LEVEL", "info"),
		ReceiptLogDir:    envOr("RECEIPT_LOG_DIR", "/var/lib/relay/receipts"),
		ResendAPIKey:     os.Getenv("RESEND_API_KEY"),
		MailFrom:         envOr("MAIL_FROM", "Relay <noreply@srv2130239.hstgr.cloud>"),
		AppBaseURL:       strings.TrimRight(envOr("APP_BASE_URL", "http://localhost:3000"), "/"),
	}

	// Both opt-in, and off unless asked for: one mutates roles and balances,
	// the other permits unregistered carrier traffic. The default has to be the
	// safe one for each.
	var err error
	if cfg.EnableDevEndpoints, err = boolEnv("ENABLE_DEV_ENDPOINTS"); err != nil {
		return Config{}, err
	}
	if cfg.AllowGreyRoutes, err = boolEnv("ALLOW_GREY_ROUTES"); err != nil {
		return Config{}, err
	}
	// The dev hooks change roles and balances. A process told it is
	// production refuses to start with them rather than serve them: a flag
	// copied across from a test box must not be enough to expose them.
	if strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") && cfg.EnableDevEndpoints {
		return Config{}, errors.New("config: ENABLE_DEV_ENDPOINTS is on and APP_ENV=production; dev endpoints never run in production")
	}
	required := map[string]string{
		"DATABASE_URL":    cfg.DatabaseURL,
		"REDIS_URL":       cfg.RedisURL,
		"JWT_SIGNING_KEY": cfg.JWTSigningKey,
	}
	for name, value := range required {
		if value == "" {
			return Config{}, fmt.Errorf("config: %s is required", name)
		}
	}
	cfg.RCSVendor = strings.ToLower(strings.TrimSpace(os.Getenv("RCS_VENDOR")))
	cfg.MediaRoot = strings.TrimSpace(os.Getenv("MEDIA_ROOT"))
	cfg.MediaSigningKey = strings.TrimSpace(os.Getenv("MEDIA_SIGNING_KEY"))
	cfg.MediaBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("MEDIA_BASE_URL")), "/")
	cfg.LinkBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("LINK_BASE_URL")), "/")
	cfg.RCSAirtelBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("RCS_AIRTEL_BASE_URL")), "/")
	cfg.RCSAirtelAuthToken = strings.TrimSpace(os.Getenv("RCS_AIRTEL_AUTH_TOKEN"))
	cfg.RCSAirtelCustomerID = strings.TrimSpace(os.Getenv("RCS_AIRTEL_CUSTOMER_ID"))
	cfg.RCSAirtelSubAccountID = strings.TrimSpace(os.Getenv("RCS_AIRTEL_SUBACCOUNT_ID"))
	cfg.RCSViBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("RCS_VI_BASE_URL")), "/")
	cfg.RCSViTokenURL = strings.TrimSpace(os.Getenv("RCS_VI_TOKEN_URL"))
	cfg.RCSViClientID = strings.TrimSpace(os.Getenv("RCS_VI_CLIENT_ID"))
	cfg.RCSViClientSecret = strings.TrimSpace(os.Getenv("RCS_VI_CLIENT_SECRET"))
	cfg.RCSGoogleBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("RCS_GOOGLE_BASE_URL")), "/")
	if cfg.RCSGoogleBaseURL == "" {
		cfg.RCSGoogleBaseURL = "https://asia-rcsbusinessmessaging.googleapis.com"
	}
	cfg.RCSGoogleServiceAccountFile = strings.TrimSpace(os.Getenv("RCS_GOOGLE_SERVICE_ACCOUNT_FILE"))
	cfg.RCSGoogleWebhookClientToken = strings.TrimSpace(os.Getenv("RCS_GOOGLE_WEBHOOK_CLIENT_TOKEN"))
	cfg.CarrierWebhookToken = strings.TrimSpace(os.Getenv("RCS_WEBHOOK_TOKEN"))
	cfg.CarrierWebhookIPAllowlist = strings.TrimSpace(os.Getenv("RCS_WEBHOOK_IP_ALLOWLIST"))
	if err := cfg.validateRCS(); err != nil {
		return Config{}, err
	}

	cfg.SignupInviteCode = strings.TrimSpace(os.Getenv("SIGNUP_INVITE_CODE"))
	for _, id := range strings.Split(os.Getenv("DLT_TM_CHAIN"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			cfg.DLTTelemarketerChain = append(cfg.DLTTelemarketerChain, id)
		}
	}
	cfg.SMPPEnvironment = envOr("SMPP_ENVIRONMENT", "live")
	if cfg.SMPPEnvironment != "live" && cfg.SMPPEnvironment != "test" {
		return Config{}, fmt.Errorf("config: SMPP_ENVIRONMENT=%q must be live or test", cfg.SMPPEnvironment)
	}
	cfg.ConnectionEncryptionKey = strings.TrimSpace(os.Getenv("CONNECTION_ENCRYPTION_KEY"))
	cfg.OperatorIPAllowlist = strings.TrimSpace(os.Getenv("OPERATOR_IP_ALLOWLIST"))
	trusted, err := api.ParseIPAllowlist(envOr("TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128"))
	if err != nil {
		return Config{}, fmt.Errorf("config: TRUSTED_PROXY_CIDRS: %w", err)
	}
	cfg.TrustedProxies = trusted.Networks()
	if cfg.CampaignConcurrency, err = intEnv("CAMPAIGN_CONCURRENCY", 32); err != nil || cfg.CampaignConcurrency < 1 {
		return Config{}, fmt.Errorf("CAMPAIGN_CONCURRENCY must be a positive whole number")
	}
	linger := strings.TrimSpace(envOr("CLICKHOUSE_WRITE_LINGER", "100ms"))
	if cfg.ClickHouseWriteLinger, err = time.ParseDuration(linger); err != nil ||
		cfg.ClickHouseWriteLinger < 0 || cfg.ClickHouseWriteLinger > time.Second {
		return Config{}, fmt.Errorf("config: CLICKHOUSE_WRITE_LINGER=%q must be a duration from 0 to 1s, such as 100ms", linger)
	}
	if cfg.RequestLogSuccessSample, err = intEnv("REQUEST_LOG_SUCCESS_SAMPLE", 1); err != nil ||
		cfg.RequestLogSuccessSample < 1 {
		return Config{}, fmt.Errorf("config: REQUEST_LOG_SUCCESS_SAMPLE must be a whole number, 1 or more (1 logs every request)")
	}
	// Set but empty turns the journal off; unset is the default directory.
	var journalSet bool
	if cfg.SendJournalDir, journalSet = os.LookupEnv("SEND_JOURNAL_DIR"); !journalSet {
		cfg.SendJournalDir = "/var/lib/relay/sends"
	}
	if cfg.AbuseIPPerMinute, err = intEnv("ABUSE_IP_PER_MINUTE", 1200); err != nil {
		return Config{}, err
	}
	if cfg.AbuseTokenPerMinute, err = intEnv("ABUSE_TOKEN_PER_MINUTE", 6000); err != nil {
		return Config{}, err
	}
	if cfg.AbuseKeyPerMinute, err = intEnv("ABUSE_KEY_PER_MINUTE", 3_000_000); err != nil {
		return Config{}, err
	}
	if cfg.SendRatePerSecond, err = intEnv("SEND_RATE_PER_SECOND", 25_000); err != nil {
		return Config{}, err
	}
	if raw := strings.TrimSpace(os.Getenv("ABUSE_IGNORE_CIDRS")); raw != "" {
		ignore, err := api.ParseIPAllowlist(raw)
		if err != nil {
			return Config{}, fmt.Errorf("config: ABUSE_IGNORE_CIDRS: %w", err)
		}
		cfg.AbuseIgnore = ignore.Networks()
	}
	cfg.DNDMode = strings.ToLower(strings.TrimSpace(envOr("DND_MODE", "deny")))
	if cfg.DNDMode != "deny" && cfg.DNDMode != "operator" && cfg.DNDMode != "ncpr" {
		return Config{}, fmt.Errorf("config: DND_MODE=%q must be deny, operator or ncpr", cfg.DNDMode)
	}
	cfg.ApprovedLinkCountries = map[string]bool{}
	for _, country := range strings.Split(envOr("APPROVED_LINK_COUNTRIES", "IN"), ",") {
		if country = strings.ToUpper(strings.TrimSpace(country)); country != "" && country != "NONE" {
			cfg.ApprovedLinkCountries[country] = true
		}
	}
	if cfg.MessageLogLegalMinDays, err = intEnv("MESSAGE_LOG_LEGAL_MIN_DAYS", 365); err != nil {
		return Config{}, err
	}
	if cfg.MessageLogLegalMinDays > 365 {
		return Config{}, fmt.Errorf("config: MESSAGE_LOG_LEGAL_MIN_DAYS=%d is above 365, the messages "+
			"table TTL (db/clickhouse/004); raise the TTL first or rows go before the floor promises",
			cfg.MessageLogLegalMinDays)
	}
	from := envOr("MESSAGE_LOG_LEGAL_MIN_FROM", "2027-05-13")
	if cfg.MessageLogLegalMinFrom, err = time.Parse(time.DateOnly, strings.TrimSpace(from)); err != nil {
		return Config{}, fmt.Errorf("config: MESSAGE_LOG_LEGAL_MIN_FROM=%q must be a date, YYYY-MM-DD", from)
	}
	cfg.LinkDomainTarget = strings.ToLower(strings.TrimSpace(os.Getenv("LINK_DOMAIN_TARGET")))
	cfg.BFFClientIPToken = strings.TrimSpace(os.Getenv("BFF_CLIENT_IP_TOKEN"))
	if cfg.BFFClientIPToken != "" && len(cfg.BFFClientIPToken) < 32 {
		return Config{}, fmt.Errorf("config: BFF_CLIENT_IP_TOKEN must be at least 32 bytes")
	}
	if cfg.Multinode, err = loadMultinode(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// boolEnv reads an opt-in flag, defaulting to off and refusing anything that is
// not a boolean.
//
// It used to accept the exact string "true" and nothing else, on the reasoning
// that a typo should leave the feature off. The safety was right; the silence
// was not. Starting the API with ENABLE_DEV_ENDPOINTS=1 — the most ordinary way
// anyone writes a boolean — disabled every dev hook without a word, and the
// browser suite ran a full 26 minutes with all its state resets quietly 404ing.
// It reported 27 fewer passes and looked exactly like a code regression.
//
// So: accept what people actually type, and refuse to start on anything else.
// An unrecognised value is a misconfiguration, and this package's whole stance
// is to fail fast rather than run half-configured.
func boolEnv(name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "":
		return false, nil
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("config: %s=%q is not a boolean; use true or false",
			name, os.Getenv(name))
	}
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// RCSCarrierName is the vendor whose capability API this deployment will use,
// or "" when none is configured.
//
// Credentials arriving one field short is the failure this exists to catch. A
// half-configured Airtel — base URL and token but no agent id — would build a
// checker that returns ErrRCSNotConfigured on every call, and the endpoint
// would report "no RCS carrier" on a deployment whose operator had just
// finished setting one up. Refusing to start says which field is missing.
func (c Config) RCSCarrierName() string {
	airtel := c.airtelConfigured()
	vi := c.RCSViBaseURL != "" || c.RCSViTokenURL != "" || c.RCSViClientID != "" ||
		c.RCSViClientSecret != ""

	switch {
	case c.RCSVendor != "":
		return c.RCSVendor
	case airtel && !vi:
		return "airtel"
	case vi && !airtel:
		return "vi"
	default:
		return ""
	}
}

func (c Config) validateRCS() error {
	airtelPresent := c.airtelConfigured()
	viPresent := c.RCSViBaseURL != "" || c.RCSViTokenURL != "" || c.RCSViClientID != "" ||
		c.RCSViClientSecret != ""

	switch c.RCSVendor {
	case "", "airtel", "vi", "google":
	default:
		return fmt.Errorf("config: RCS_VENDOR=%q is not a carrier; use airtel, vi or google", c.RCSVendor)
	}
	// Google is chosen explicitly and never inferred: it is a test route, and a
	// deployment should not start sending through it because a key file exists.
	if c.RCSVendor == "google" {
		missing := missingFields(map[string]string{
			"RCS_GOOGLE_SERVICE_ACCOUNT_FILE": c.RCSGoogleServiceAccountFile,
			"RCS_GOOGLE_WEBHOOK_CLIENT_TOKEN": c.RCSGoogleWebhookClientToken,
		})
		if len(missing) > 0 {
			return fmt.Errorf("config: Google RBM is selected but %s missing",
				strings.Join(missing, ", ")+" is")
		}
	}
	// Both sets of credentials with nothing to choose between them is not a
	// default worth guessing: the two carriers answer the same question
	// differently for the same handset, and picking silently would make the
	// product's answer depend on field order in this file.
	if c.RCSVendor == "" && airtelPresent && viPresent {
		return errors.New("config: both Airtel and Vi RCS credentials are set; " +
			"set RCS_VENDOR to airtel or vi to say which one answers capability checks")
	}

	if c.RCSCarrierName() == "airtel" || (c.RCSVendor == "" && airtelPresent) {
		// No agent id among these, and none is read at all. The agent belongs to
		// a customer and travels with each call; RCS_AIRTEL_AGENT_ID was the
		// deployment-wide agent every tenant used to send under, and it was
		// removed rather than left optional so that a value lingering in an env
		// file cannot quietly become somebody's brand again.
		missing := missingFields(map[string]string{
			"RCS_AIRTEL_BASE_URL":      c.RCSAirtelBaseURL,
			"RCS_AIRTEL_AUTH_TOKEN":    c.RCSAirtelAuthToken,
			"RCS_AIRTEL_CUSTOMER_ID":   c.RCSAirtelCustomerID,
			"RCS_AIRTEL_SUBACCOUNT_ID": c.RCSAirtelSubAccountID,
		})
		if len(missing) > 0 {
			return fmt.Errorf("config: Airtel RCS is selected but %s missing",
				strings.Join(missing, ", ")+" is")
		}
	}
	if c.RCSCarrierName() == "vi" || (c.RCSVendor == "" && viPresent) {
		// No bot id either, for the reason given above Airtel's.
		missing := missingFields(map[string]string{
			"RCS_VI_BASE_URL":      c.RCSViBaseURL,
			"RCS_VI_TOKEN_URL":     c.RCSViTokenURL,
			"RCS_VI_CLIENT_ID":     c.RCSViClientID,
			"RCS_VI_CLIENT_SECRET": c.RCSViClientSecret,
		})
		if len(missing) > 0 {
			return fmt.Errorf("config: Vi RCS is selected but %s missing",
				strings.Join(missing, ", ")+" is")
		}
	}
	return nil
}

// missingFields returns the empty ones by name, sorted so the message reads the
// same on every boot rather than reshuffling with Go's map iteration.
func missingFields(fields map[string]string) []string {
	missing := make([]string, 0, len(fields))
	for name, value := range fields {
		if value == "" {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}

// airtelConfigured reports whether ANY Airtel field is set, which is what makes
// a half-configured carrier detectable at boot rather than at first send.
func (c Config) airtelConfigured() bool {
	return c.RCSAirtelBaseURL != "" || c.RCSAirtelAuthToken != "" ||
		c.RCSAirtelCustomerID != "" ||
		c.RCSAirtelSubAccountID != ""
}

// intEnv reads a non-negative integer, or fallback when unset.
func intEnv(name string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("config: %s=%q must be a whole number, 0 or more", name, raw)
	}
	return value, nil
}

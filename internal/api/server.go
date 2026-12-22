package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/saeedafri/sms-be/internal/platform/s3put"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/domain/compliance"
	"github.com/saeedafri/sms-be/internal/mailer"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"

	gen "github.com/saeedafri/sms-be/internal/gen/api"
	"github.com/saeedafri/sms-be/internal/platform/mediastore"
	"github.com/saeedafri/sms-be/internal/platform/secrets"
)

// Server satisfies the generated contract interface. Embedding Unimplemented
// means all 151 operations compile today and answer 501; each stage replaces
// operations by defining real methods on Server, which shadow the embedded
// stubs. Nothing else in the codebase changes when that happens.
type Server struct {
	Unimplemented
	DB     *pgxpool.Pool
	Redis  *redis.Client
	Logger *slog.Logger

	// progressPending holds the campaigns with a trailing progress event
	// already scheduled in this process; see CampaignProgressed.
	progressPending sync.Map

	// late applies late SMPP submit outcomes in batches, started on first
	// use; see queueLateSubmit.
	late     *lateApplier
	lateOnce sync.Once

	// Hot caches the configuration rows the send path re-reads per message.
	// Nil disables it and every send goes to Postgres for all of them.
	Hot *store.HotCache

	// ShadowSettled, when set, is handed a copy of every final state as it
	// settles: the multi-node cutover's SHADOW PUBLISH hook (BUS_SHADOW_PUBLISH,
	// off by default; cmd/control-api/multinode.go). It must return at once and
	// never fail the settlement — nothing reads the copies for real yet.
	ShadowSettled func(store.Identity, store.MessageRecord)

	// Sends batches the transactional send API: the sends already in flight go
	// through the pipeline together instead of one round trip at a time. Nil
	// means unbatched, which is what tests get and what this did before.
	Sends *sending.Coalescer
	// KeyedSendWait bounds how long a send holding an idempotency key waits
	// to be taken by a batch; zero is idempotentSendWait. A field so a test
	// can make a queued send outwait its caller without waiting a minute.
	KeyedSendWait time.Duration
	// keyedSends counts the keyed sends between their claim and their
	// stored outcome; WaitKeyedSends drains it at shutdown.
	keyedSends atomic.Int64
	// SendRatePerSecond is each tenant's live send budget; zero is none. The
	// harness leaves it zero, the binary sets it from SEND_RATE_PER_SECOND.
	SendRatePerSecond int
	// RetentionFloor is the shortest time a per-message record is kept,
	// whatever the tenant's own setting (DPDP Rules r.8(3)). The binary sets
	// it from MESSAGE_LOG_LEGAL_MIN_DAYS and MESSAGE_LOG_LEGAL_MIN_FROM; the
	// harness leaves it zero, which is no floor.
	RetentionFloor store.LegalFloor
	// SendJournal lets the send API answer once a batch is on disk; nil
	// answers after the operator. See StartSendJournal.
	SendJournal     *sending.SendJournal
	recoveredSends  []sending.RecoveredBatch
	stopSendJournal func()

	// EnableDevEndpoints mounts /v1/dev/*, the browser suite's state hooks.
	// Off unless the deployment opts in.
	EnableDevEndpoints bool

	// DevCodeTenant is the one tenant that may be issued the published dev OTP,
	// and only while EnableDevEndpoints is on. The demo tenant on a deployment;
	// zero, which matches nobody, when unset.
	DevCodeTenant uuid.UUID

	// Commit is the revision this binary was built from, reported by /healthz.
	// Empty on a build that did not stamp it, and then simply left out of the
	// payload rather than reported as an empty string.
	Commit string

	// OperatorAllowlist restricts /v1/operator to known networks. Nil or empty
	// means no restriction.
	OperatorAllowlist *ipAllowlist

	// Now is the clock the promotional window is judged by. Nil means the wall
	// clock; tests fix it, because the window is a question about the hour.
	Now func() time.Time

	// TrustedProxies are the peers whose X-Real-IP names the caller: nginx on
	// this host. Nil trusts nobody, so RemoteAddr stays the TCP peer.
	TrustedProxies []*net.IPNet

	// WebhookRetryDelays space the retries of a failed customer webhook. Nil
	// uses the production schedule; tests shorten it.
	WebhookRetryDelays []time.Duration

	// DND is the do-not-disturb register the send path checks a promotional
	// Indian SMS against. Nil refuses that traffic (dnd_check_unavailable).
	DND sending.DNDRegister

	// Abuse limits every caller per address and per credential, with bans.
	Abuse AbuseLimits

	// BFFClientIPToken is the secret the dashboard server sends to name its
	// user's address (ask 42). Empty ignores the dashboard's headers.
	BFFClientIPToken string

	// AllowGreyRoutes permits enabling a route with a grey compliance standing.
	// Off unless the deployment says otherwise; see the config field for why.
	AllowGreyRoutes bool

	// SignupInviteCode, when set, is required by POST /v1/auth/signup. Empty
	// leaves self-registration open.
	SignupInviteCode string

	// Media holds uploaded files and signs the URLs they are read back
	// through. Nil means uploads refuse rather than falling back to a path
	// anyone could read: brand assets and identity documents are exactly the
	// things a public bucket should not hold.
	Media *mediastore.Store

	// Secrets encrypts values that must be recoverable: SMPP bind passwords,
	// RCS and webhook credentials, TOTP secrets and unsubscribe tokens. Nil
	// when no key is configured, in which case storing a bind password or
	// enrolling a second factor refuses rather than falling back to plaintext.
	Secrets *secrets.Box

	// S3 uploads scheduled reports to a customer's bucket. The zero value talks to
	// AWS; a test points its Endpoint at a local server.
	S3 s3put.Client

	// TXT answers DNS TXT lookups for custom-domain verification. Nil uses the
	// system resolver; a test supplies its own.
	TXT func(ctx context.Context, name string) ([]string, error)

	// SMPP holds the live operator binds SMS goes out over. Nil in tests that
	// never bind. DLTChain is the telemarketer chain hashed into every SMS, and
	// SMPPEnvironment picks which connections — live or test — are bound.
	SMPP            *connector.SMPPRouter
	DLTChain        []string
	SMPPEnvironment string

	// Writer gathers every ClickHouse message write into large inserts, and
	// Settler applies delivery reports in batches through it. Both nil until
	// StartSettlement, which tests mostly never call: then each write and each
	// settlement goes straight through, as before.
	// Receipts keeps operator receipts on disk until they are settled.
	Receipts *sending.ReceiptLog

	runner   *campaignRunner
	webhooks *webhookPool

	Writer         *store.MessageWriter
	Settler        *sending.Settler
	stopSettlement func()

	// RCS holds the RCS operator accounts from rcs_connections, in the same
	// environment as SMPP. Unused while RCSCarrier comes from the environment.
	RCS *connector.RCSRouter

	// OperatorDB sees across tenants and is used ONLY by operator-console
	// handlers. Tenant handlers must keep using DB: that split is what stops a
	// mistake in one handler from becoming a cross-tenant leak.
	OperatorDB *pgxpool.Pool

	// AdminDB is the migration role, used by exactly one thing: the dev reset
	// hook, which rebuilds the demo tenant and therefore has to write across
	// tenants and briefly disable the ledger's append-only trigger. Nil unless
	// dev endpoints are enabled, so no request path can reach it in production.
	AdminDB *pgxpool.Pool

	// invoicedPeriod is the last month IssueMonthlyInvoices billed in full, so
	// its hourly tick scans the warehouse once a month rather than every hour.
	invoicedPeriod time.Time

	// ChannelModes, when set, replaces what this deployment's own connectors
	// say about each channel's mode. Tests set it: their carrier is the
	// sandbox, which on a real deployment is exactly what makes a channel not
	// live. Production leaves it nil.
	ChannelModes func(channel string) gen.CapabilityMode

	// WhatsApp is Meta's Cloud API. Nil uses the fake. The Meta* values are
	// the app's public identifiers (returned to the browser's SDK) and its
	// secrets (never returned); WhatsAppOnboardingCap is Meta's weekly cap.
	WhatsApp              connector.WhatsAppProvider
	MetaAppID             string
	MetaConfigID          string
	MetaGraphVersion      string
	MetaAppSecret         string
	MetaVerifyToken       string
	WhatsAppOnboardingCap int

	// Email is the email provider (SES). Nil uses the fake, which is what a
	// deployment without SES credentials has; EmailRegion is SES_REGION.
	Email       connector.EmailProvider
	EmailRegion string

	// Lookup answers what kind of line a number is. Nil means this deployment
	// has no lookup provider: platform.lookup is false and both lookup routes
	// answer 409 lookup_unavailable.
	Lookup connector.LineLookup

	// Domains reads a tenant link domain's DNS and certificate. Nil uses the
	// system resolver and a real TLS handshake.
	Domains connector.DomainChecker

	// DNDMode is DND_MODE: deny, operator or ncpr. See dnd_register in
	// channels.go for what each tells a tenant.
	DNDMode string

	// LinkDomainTarget is the host a tenant's own link domain must CNAME to;
	// empty means this deployment offers no link domains.
	LinkDomainTarget string

	// ApprovedLinkCountries are the countries whose SMS may link only to hosts
	// on the tenant's approved-links list (APPROVED_LINK_COUNTRIES).
	ApprovedLinkCountries map[string]bool

	// ConfigKeys says which configuration keys are present, by name. Values
	// are never held here, so none can be returned.
	ConfigKeys map[string]bool

	// Connector is the carrier the send path submits to. Nil means no data
	// plane, so campaign and send endpoints refuse rather than silently
	// accepting messages nothing will ever deliver.
	Connector connector.Connector

	// Carriers routes a channel to its own gateway — RCS to Airtel or Vi, and
	// everything else to Connector. Zero value sends everything to Connector,
	// which is how this behaved before RCS had a real carrier.
	Carriers connector.Registry

	// CarrierWebhookToken authenticates the RCS delivery and template webhooks.
	//
	// Neither vendor signs its callbacks and neither lets us set a header on
	// them, so the shared secret travels in the path. That is the weakest of
	// the usual options and it is chosen because the alternatives are not
	// available: a URL lands in access logs, so this is paired with an optional
	// IP allowlist and the token is rotated by changing one environment
	// variable. Empty means the webhook routes are not mounted at all.
	CarrierWebhookToken string

	// GoogleWebhookClientToken verifies the signature on Google RBM callbacks.
	GoogleWebhookClientToken string

	// CarrierWebhookAllowlist restricts who may post a carrier webhook. Airtel
	// documents IP whitelisting in both directions and this is our half of it.
	// Nil means no restriction.
	CarrierWebhookAllowlist *ipAllowlist

	// MetricsToken, when set, is the bearer token GET /metrics requires.
	// METRICS_TOKEN; empty leaves /metrics open to whoever can reach it.
	MetricsToken string

	// RCSCarrier answers handset capability discovery — whether a number can
	// receive RCS at all, and which rich features will render on it. Nil means
	// the deployment has no RCS carrier credentials, and the endpoint says so
	// rather than reporting every handset as unreachable, which would look
	// identical to a country with no RCS and quietly disable the channel.
	RCSCarrier connector.RCSCapabilityChecker

	// Gateway captures payments. Nil means the manual gateway, which records a
	// capture without contacting anyone — correct for bank-transfer and
	// invoice-paid customers, and the seam a real provider slots into.
	Gateway billing.PaymentGateway

	// ClickHouse holds message logs. It is a self-healing pool rather than a
	// fixed connection: a dependency whose absence is meant to be a degraded
	// screen must not become a permanent outage because it was down at boot or
	// restarted later.
	ClickHouse *store.ClickHousePool

	// Metrics is the live picture of this process. Nil disables collection
	// entirely, which keeps tests from accumulating state between cases.
	Metrics *Metrics

	// Mail sends verification links, password resets and team invitations. Nil,
	// or configured without an API key, logs instead of sending — so a missing
	// credential degrades to the previous behaviour rather than breaking
	// sign-up.
	Mail *mailer.Mailer

	// AppBaseURL is the frontend origin used to build links in those emails.
	AppBaseURL string

	// LinkBaseURL is the public origin every short link is built on,
	// LINK_BASE_URL. Unset, the API builds links on the request's own origin as
	// it always has, and a campaign's {{link}} cannot be made.
	LinkBaseURL string
}

// clickhouse dials on demand, so a restarted ClickHouse is picked up without
// restarting this process.
func (s *Server) clickhouse(ctx context.Context) (driver.Conn, error) {
	conn, err := s.ClickHouse.Conn(ctx)
	if err != nil {
		return nil, errClickHouseUnavailable
	}
	return conn, nil
}

// clickhouseFailed reports a failed query. It deliberately does NOT close the
// shared handle any more, and that is the whole point of the function existing
// as a named place to say so.
//
// It used to. The reasoning was that a handle believing itself connected would
// keep serving dead connections after a ClickHouse restart. Measured under 128
// concurrent readers of the message log, closing it was far worse than the
// problem: the handle is shared, so closing it killed every query already in
// flight on it, each of those reported "connection is closed", each of those
// closed the handle again. 918 failures and 149 redials in three minutes, from
// one initial error. The endpoint returned 500 to 90% of its callers on a
// healthy database.
//
// Recovery after a restart needs no help from us. The driver discards a
// connection that errors, and ConnMaxLifetime (30s, in OpenClickHouse) retires
// every pooled connection on a timer — which is what actually fixed the
// stuck-after-restart bug this was written for.
func (s *Server) clickhouseFailed(err error) error {
	return err
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// isPromotional is a template DLT registered as promotional: the only traffic
// the promotional window governs.
func isPromotional(template store.Template) bool {
	return template.DltCategory != nil && *template.DltCategory == "PROMOTIONAL"
}

// outsidePromotionalWindow is the refusal for launching promotional traffic to
// country outside its hours, naming the next opening. Empty when the window is
// open.
func outsidePromotionalWindow(country string, at time.Time) *gen.Error {
	if compliance.PromotionalAllowedAt(country, at) {
		return nil
	}
	name := country
	if country == "IN" {
		name = "India"
	}
	body := errorBody("outside_promotional_window", fmt.Sprintf(
		"Promotional messages to %s can only be sent between 10:00 and 21:00 IST. "+
			"Schedule this campaign for %s or later.",
		name, compliance.NextPromotionalOpening(country, at).In(istZone).Format("2 Jan 15:04 MST")))
	return &body
}

func NewRouter(s *Server) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, s.trustedProxyRealIP, middleware.Recoverer)
	// After trustedProxyRealIP, which is what makes RemoteAddr the caller's
	// address rather than the proxy's, and before authenticate so a session minted during this
	// request can record the device it was minted on.
	r.Use(withClientInfo)
	// Before anything reads a body: the cap has to be in place first.
	r.Use(limitBody)
	// Closed vocabularies in the contract are enforced on the query string.
	r.Use(rejectBadEnums)
	// Reads drip settings off POST /v1/campaigns until the contract declares them.
	r.Use(withDripPeek)
	r.Use(requestLogger(s.Logger, s.Metrics))
	// After the logger, so a refused flood is still visible in the logs.
	r.Use(s.abuseGuard)
	// Before authenticate, so a caller outside the allowlist cannot even attempt
	// an operator login.
	r.Use(s.restrictOperatorNetwork)
	r.Use(s.authenticate)
	// After authenticate: an operator with no second factor can only enrol one.
	r.Use(s.requireOperatorSecondFactor)
	// After authenticate, which is what says who the caller is: a viewer's
	// writes are refused here, for every route at once.
	r.Use(s.readOnlyViewers)
	// additionalProperties: false, actually enforced. It is declared on
	// ConnectionCreate and ConnectionUpdate and is documentation without this:
	// encoding/json drops unknown keys silently. Middleware rather than a check
	// in each handler, because the failure being guarded against is a handler
	// that forgot — one path enforcing it while its sibling did not.
	r.Use(rejectUnknownFields(map[string][]string{
		"POST /v1/operator/connections":       connectionBodyFields,
		"PATCH /v1/operator/connections/{id}": connectionBodyFields,
		// A throttle body carrying `status` must not quietly change the status.
		// Declaring additionalProperties: false and then spreading the body is
		// how that happens, so the contract's declaration is enforced here.
		"POST /v1/operator/tenants/{id}/throttle": {"ratePerSecond", "reason"},
		// A credit carrying "type" or anything else meant something we are not
		// doing — a refund, a debit — and must not quietly become a topup.
		"POST /v1/operator/tenants/{id}/wallet/credit": {"currency", "amountMinor",
			"reference", "note", "taxRatePercent", "dueAt"},
		// The postpaid money routes, all three declaring additionalProperties:
		// false. encoding/json drops an unknown key in silence, so a payment
		// body carrying "allocations" or a void carrying "voidedAt" would answer
		// 201 having ignored exactly the field the caller cared about.
		"POST /v1/operator/tenants/{id}/payments": {"currency", "amountMinor", "reference", "receivedAt"},
		// {id} twice, not {paymentId}: routeKey replaces EVERY uuid segment with
		// the same placeholder, so the contract's parameter name is not the key.
		// Registered under the contract's spelling it simply never matched, and
		// a void body carrying voidedAt answered 200 having ignored it.
		"POST /v1/operator/tenants/{id}/payments/{id}/void": {"reason"},
		"PUT /v1/operator/tenants/{id}/credit-limit":        {"creditLimitMinor"},
		// The contacts doors, all three declaring additionalProperties: false.
		// PATCH /v1/contacts/{id} is also registered for the SECOND thing this
		// middleware does — recording which keys the caller actually sent, so
		// "email": null (clear it) can be told from omitting email (leave it).
		"PATCH /v1/contacts/{id}":      {"msisdn", "email", "fields"},
		"PATCH /v1/contact-lists/{id}": {"name", "variableMapping"},
		"POST /v1/contacts/consent":    {"listId", "channel", "state", "onlyUnknown", "declaration"},
		"PATCH /v1/sender-ids/{id}":    {"header", "displayName", "registrationId"},
		// Also registered for the second thing this middleware does: a
		// ctaUrl or registrationId sent as null means clear it, which the
		// generated struct cannot tell from omitting the field.
		"PATCH /v1/templates/{id}": {"name", "body", "rcsContent", "ctaUrl",
			"category", "registrationId", "dltCategory"},
		// Registered for the SECOND thing this middleware does: recording which
		// keys the caller actually sent. An agent PATCH is JSON Merge Patch —
		// an omitted key leaves the value alone, an explicit null clears it —
		// and the two are the same nil pointer in the generated struct, so the
		// presence map is the only place the difference survives.
		"PATCH /v1/rcs/agents/{id}": rcsAgentBodyFields,
		// The create sibling of the route above. It used to decode straight into
		// the struct, so a primaryColor sent on create vanished while the same
		// key on PATCH was refused — one mistake caught on one path and
		// swallowed on the other.
		"POST /v1/rcs/agents": {"displayName", "country", "useCase", "description", "registrationId"},
		// The cost is the one field a route can change in place. Registered
		// here because encoding/json drops unknown keys in silence, so
		// {"carrier":"AIRTEL"} would answer 200 having changed nothing — which
		// reads to an operator as a successful edit.
		"PATCH /v1/operator/routes/{id}": {"costPerSegmentMinor"},
		// A body naming a carrier plus anything else is a body that meant
		// something we are not doing — an agent id, most likely, which this
		// route derives from the template's sender and never takes.
		"POST /v1/templates/{id}/carrier-registration": {"vendor", "carrierTemplateId"},
		"POST /v1/links/domains":                       {"domain"},
		"POST /v1/lookups":                             {"msisdn", "fields"},
		"POST /v1/lookups/batch":                       {"msisdns"},
		"POST /v1/whatsapp/embedded-signup/complete": {"code", "wabaId", "phoneNumberId",
			"businessId", "event"},
		// Recorded, not refused: the create body allows unknown keys, but its
		// quietHours object does not, and the handler needs the raw value to say so.
		"POST /v1/campaigns": {recordOnly},
	}))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed",
			"that method is not allowed on this endpoint")
	})

	r.Get("/healthz", s.healthz)
	// Liveness vs readiness are different questions: healthz says "this process
	// works", readyz says "send it traffic". A load balancer wants the second.
	r.Get("/readyz", s.readiness)
	// Live counters, timings and recent incidents. No login, and no internet:
	// see metrics for the edge rule and METRICS_TOKEN.
	r.Get("/metrics", s.metrics)

	// The generated routes go in FIRST, and every route mounted directly below
	// is registered after them. chi keeps the last handler registered for a
	// pattern, so where the contract now declares a route we serve by hand
	// (links, chatbots, drip, test send and the rest) the hand-written handler
	// wins over the generated 501 stub. Registered last, the stubs would
	// silently replace thirty-six working routes the day the contract caught up.
	handler := gen.NewStrictHandlerWithOptions(s, []gen.StrictMiddlewareFunc{withRequestHost}, gen.StrictHTTPServerOptions{
		// A request the generated binder rejects — bad JSON, a malformed
		// parameter, a field failing its format — is reported as 422
		// validation_failed rather than 400. The contract declares 400 on
		// exactly one of its 151 operations but 422 on 57, so 422 is the code
		// the frontend's error states are actually written against.
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if isBodyTooLarge(err) {
				writeTooLarge(w, bodyLimitFor(r))
				return
			}
			writeError(w, http.StatusUnprocessableEntity, codeValidation, err.Error())
		},
		ResponseErrorHandlerFunc: writeOperationError,
	})
	// ErrorHandlerFunc covers a different failure than the strict handler's
	// RequestErrorHandlerFunc above: parameter binding happens in the router
	// layer, BEFORE the strict handler runs. Without this, a missing or
	// malformed query parameter returned 400 text/plain — not the contract's
	// Error envelope — on all 151 operations, and the frontend's error states
	// read error.code, so they would see an unparseable body.
	gen.HandlerWithOptions(handler, gen.ChiServerOptions{
		BaseRouter: r,
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusUnprocessableEntity, codeValidation, err.Error())
		},
	})

	// Registered only when explicitly enabled. Mounting these unconditionally
	// and checking a flag inside each handler would leave the routes present in
	// production, where an endpoint that changes the caller's role or zeroes a
	// balance must not merely refuse — it must not exist.
	if s.EnableDevEndpoints {
		s.Logger.Warn("dev test hooks are ENABLED — never do this in production",
			"routes", "/v1/dev/*")
		s.mountDevRoutes(r)
	}

	// The live-update stream. Mounted directly rather than through the generated
	// handler because oapi-codegen models request/response pairs and this is a
	// response that never ends. It sits after authenticate, so it resolves the
	// caller's tenant exactly like every other route.
	s.mountEventRoutes(r)

	// The operator's view of every tenant's sends. Not in the contract yet;
	// see operator_sends.go.
	s.mountOperatorSendRoutes(r)

	// Per-recipient frequency caps. Not in the contract yet; see frequency_caps.go.
	s.mountFrequencyCapRoutes(r)

	// Short links, click logs, and the public redirect. See links.go.
	s.mountLinkRoutes(r)

	// Drip settings for a campaign. See campaign_drip.go.
	s.mountCampaignDripRoutes(r)

	// Test send to a few of the customer's own handsets. See test_send.go.
	s.mountTestSendRoutes(r)

	// Switching a channel on or off for a tenant. See channels.go.
	s.mountChannelRoutes(r)

	// Adding and editing failure-dictionary rules. See failures.go.
	s.mountFailureReasonRoutes(r)

	// Meta's webhook: the subscription handshake and signed updates. See whatsapp.go.
	s.mountWhatsAppWebhookRoutes(r)

	// Keyword chatbots. See chatbots.go.
	s.mountChatbotRoutes(r)

	// Report export to the customer's own S3 bucket. See report_s3.go.
	s.mountReportS3Routes(r)

	// White-label branding and its public host lookup. See branding.go.
	s.mountBrandingRoutes(r)

	// An admin operator signing in as a tenant's owner. See impersonation.go.
	s.mountImpersonationRoutes(r)

	// WebEngage, MoEngage and CleverTap webhook formats. See webhook_integrations.go.
	s.mountWebhookIntegrationRoutes(r)

	// Error and latency stats. See analytics_detail.go.
	s.mountAnalyticsDetailRoutes(r)

	// Reading an uploaded asset back. Mounted directly because the contract
	// declares the upload and documents the URL as opaque — the read is ours to
	// shape, and a signature rather than a session is what authorises it, since
	// a carrier fetching brand artwork has no Relay login.
	if s.Media.Configured() {
		s.mountMediaRoutes(r)
	}

	// Carrier callbacks, mounted only when a token is configured. Left off
	// entirely otherwise, for the same reason the dev hooks are: an endpoint
	// that settles messages and approves templates should not exist on a
	// deployment that has no carrier to receive them from.
	if s.CarrierWebhookToken != "" {
		s.mountCarrierWebhookRoutes(r)
	}

	return r
}

// healthz reports the process and each dependency it cannot serve without.
// It returns 503 when a dependency is down so a load balancer pulls this
// instance rather than sending it traffic it will fail.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{}
	healthy := true

	if s.DB != nil {
		if err := s.DB.Ping(r.Context()); err != nil {
			checks["postgres"], healthy = "down", false
		} else {
			checks["postgres"] = "up"
		}
	}
	if s.Redis != nil {
		if err := s.Redis.Ping(r.Context()).Err(); err != nil {
			checks["redis"], healthy = "down", false
		} else {
			checks["redis"] = "up"
		}
	}
	// ClickHouse is reported but does NOT fail the check. It holds message
	// logs and analytics; every other domain works without it. Failing the
	// health check would make a load balancer pull a node that can still serve
	// authentication, campaigns, billing and compliance — a worse outage than
	// the one being reported.
	// Healthy() repairs the handle as a side effect, so the health endpoint is
	// also what NOTICES recovery — no operator action, no restart.
	if !s.ClickHouse.Configured() {
		checks["clickhouse"] = "not_configured"
	} else if s.ClickHouse.Healthy(r.Context()) {
		checks["clickhouse"] = "up"
	} else {
		checks["clickhouse"] = "down"
	}
	if s.Connector != nil {
		if health := s.Connector.Health(r.Context()); health.Healthy {
			checks["carrier"] = "up"
		} else {
			checks["carrier"] = "down"
		}
	}

	status, code := "ok", http.StatusOK
	if !healthy {
		status, code = "degraded", http.StatusServiceUnavailable
	}
	body := map[string]any{"status": status, "checks": checks}
	// So "is it deployed?" is one read rather than a behavioural discriminator
	// invented per change — a fix with no API surface often has none.
	if s.Commit != "" {
		body["commit"] = s.Commit
	}
	writeJSON(w, code, body)
}

// writeOperationError renders every error leaving an operation as the
// contract's Error schema. The frontend's error states read error.code, so the
// envelope is part of the contract even for failures we consider internal.
func writeOperationError(w http.ResponseWriter, r *http.Request, err error) {
	var notImpl notImplementedError
	var dependency dependencyUnmetError
	switch {
	case errors.As(err, &dependency):
		writeError(w, http.StatusConflict, "dependency_unmet", dependency.Error())
		return
	case errors.As(err, &notImpl):
		writeError(w, http.StatusNotImplemented, "not_implemented", notImpl.Error())
		return
	// Some operations are declared with only a 200 response even though the
	// contract marks them as requiring a bearer token — the security scheme
	// implies 401/403 rather than listing them. Handlers signal those cases
	// with these sentinels so they still get the right status and the standard
	// envelope, instead of collapsing into a 500.
	case errors.Is(err, errUnauthenticated):
		writeError(w, http.StatusUnauthorized, codeUnauthenticated,
			"Missing or invalid bearer token")
		return
	case errors.Is(err, errForbidden):
		writeError(w, http.StatusForbidden, codeForbidden,
			"Your role does not have access to this.")
		return
	case errors.Is(err, errInvalidFilter):
		writeError(w, http.StatusUnprocessableEntity, codeValidation, err.Error())
		return
	case errors.As(err, &dependency):
		// 409, not 422: the request is well formed and the operator is allowed
		// to make it — the world is simply not ready yet, and it will be once
		// the records verify.
		writeError(w, http.StatusConflict, "dependency_unmet", dependency.Error())
		return
	}
	if databaseUnavailable(err) {
		// The database dropped or refused the connection (a restart, a
		// failover, a full pool at boot). That is "retry", not "bug": during
		// a Postgres restart on 22 Dec 2026, 55 sends answered 500 for
		// "terminating connection due to administrator command". Logged as a
		// warning so a real 500 still stands out.
		noteInternalError(r.Context(), err)
		slog.Warn("operation unavailable: database", "error", err,
			"request_id", middleware.GetReqID(r.Context()))
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "unavailable",
			"The service is briefly unavailable. Retry shortly.")
		return
	}
	// Deliberately not err.Error() in the body: internal failure detail belongs
	// in logs, not in a response a tenant can read. It must still reach the
	// logs though — an unexplained 500 is unactionable, and this envelope was
	// hiding the cause of every internal failure.
	noteInternalError(r.Context(), err)
	slog.Error("unhandled operation error", "error", err,
		"request_id", middleware.GetReqID(r.Context()))
	writeError(w, http.StatusInternalServerError, "internal_error",
		"an unexpected error occurred")
}

// databaseUnavailable reports an error that means Postgres could not be
// reached or cut the connection, as opposed to a query that failed on its
// merits: a connect failure, SQLSTATE class 08 (connection exception), or
// 57P01-57P03 (administrator shutdown, crash shutdown, cannot connect now).
func databaseUnavailable(err error) bool {
	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case strings.HasPrefix(pgErr.Code, "08"),
			pgErr.Code == "57P01", pgErr.Code == "57P02", pgErr.Code == "57P03":
			return true
		}
	}
	return false
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Command control-api serves the dashboard and operator-console contract —
// the 151 operations defined in ../SMS-UI/openapi.json.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/demoseed"

	"github.com/saeedafri/sms-be/internal/api"
	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/mailer"
	"github.com/saeedafri/sms-be/internal/platform/config"
	"github.com/saeedafri/sms-be/internal/platform/mediastore"
	"github.com/saeedafri/sms-be/internal/platform/resilience"
	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"github.com/saeedafri/sms-be/internal/platform/telemetry"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// commit is stamped at build time with -X main.commit=$GITHUB_SHA and reported
// by /healthz, so both teams can read which revision is serving instead of
// guessing from behaviour.
var commit string

// liveCampaignNotifier hands the background workers' campaign events to the API
// server, which owns the Redis connection. The workers start before the server
// exists; until it does they tell nobody.
type liveCampaignNotifier struct {
	server *atomic.Pointer[api.Server]
}

func (n liveCampaignNotifier) CampaignStatusChanged(ctx context.Context, tenantID, campaignID uuid.UUID) {
	if server := n.server.Load(); server != nil {
		server.CampaignStatusChanged(ctx, tenantID, campaignID)
	}
}

func (n liveCampaignNotifier) CampaignProgressed(ctx context.Context, tenantID, campaignID uuid.UUID) {
	if server := n.server.Load(); server != nil {
		server.CampaignProgressed(ctx, tenantID, campaignID)
	}
}

// ContinueCampaign makes the stuck-campaign sweep resume rather than land.
func (n liveCampaignNotifier) ContinueCampaign(ctx context.Context, tenantID, campaignID uuid.UUID) bool {
	if server := n.server.Load(); server != nil {
		return server.ContinueCampaign(ctx, tenantID, campaignID)
	}
	return false
}

func main() {
	if err := run(); err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Set before anything builds the message writer or the router: both read
	// these process-wide values once (CLICKHOUSE_WRITE_LINGER,
	// REQUEST_LOG_SUCCESS_SAMPLE).
	store.DefaultWriteLinger = cfg.ClickHouseWriteLinger
	api.RequestLogSuccessSample = cfg.RequestLogSuccessSample
	// Deferred first, so it runs after every other deferred step and their
	// lines: it writes out what the stdout buffer still holds.
	logger, flushLog := telemetry.NewLogger(cfg.LogLevel)
	defer flushLog()
	// Every line also goes to ClickHouse's server_log, kept 90 days. The
	// writer starts once ClickHouse is known and stops last.
	serverLog := store.NewServerLog()
	// Lines ClickHouse refuses wait on the data volume until it takes them.
	if err := serverLog.SpillTo(envOr("SERVER_LOG_SPILL_DIR", "/var/lib/relay/server-log")); err != nil {
		logger.Warn("server log spill unavailable; lines ClickHouse refuses are lost", "error", err)
	}
	logger = slog.New(serverLog.Handler(logger.Handler()))

	// Profiling for load tests, never on unless asked for. A separate mux on its
	// own address, so nothing of it is reachable through the public listener.
	if addr := os.Getenv("PPROF_ADDR"); addr != "" {
		// Contention shows in neither a CPU profile nor a goroutine dump: record
		// lock waits and blocking too, sampled, so the 4-core run's poor scaling
		// (2,993/s on 4 cores vs 2,487/s on 2, 22 Dec 2026) can be traced to a lock.
		// Opt-in: sampling them cost ~5% of the API's CPU in the 4-core run
		// (runs-profile-2026-12-22/ANALYSIS.md), so only PPROF_CONTENTION=1 pays it.
		if os.Getenv("PPROF_CONTENTION") == "1" {
			runtime.SetMutexProfileFraction(10)
			runtime.SetBlockProfileRate(int((50 * time.Microsecond).Nanoseconds()))
		}
		profiles := http.NewServeMux()
		profiles.HandleFunc("/debug/pprof/", pprof.Index)
		profiles.HandleFunc("/debug/pprof/profile", pprof.Profile)
		profiles.HandleFunc("/debug/pprof/trace", pprof.Trace)
		go func() { logger.Warn("pprof stopped", "error", http.ListenAndServe(addr, profiles)) }()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The multi-server switchboard (deploy/multinode/RUNBOOK.md). With the
	// defaults it opens nothing. Its stop runs after every other step below,
	// settlement included, so the shadow sees the last settled message.
	shadow, stopMultinode, err := startMultinode(ctx, cfg.Multinode, logger)
	if err != nil {
		return err
	}
	defer stopMultinode()

	// Retry the database at startup rather than exiting. On a restart the
	// process often comes up before Postgres is accepting connections, and
	// crash-looping until an orchestrator gives up is worse than waiting.
	var pool *pgxpool.Pool
	if err := resilience.Retry(ctx, 5, 500*time.Millisecond, logger, "connect postgres",
		func() error {
			var openErr error
			pool, openErr = store.Open(ctx, cfg.DatabaseURL)
			return openErr
		}); err != nil {
		return err
	}
	defer pool.Close()

	rdb, err := store.OpenRedis(ctx, cfg.RedisURL)
	if err != nil {
		// Redis backs rate limiting only. Refusing to boot without it would
		// take down messaging, billing and compliance to protect a counter.
		logger.Warn("redis unavailable; rate limiting degraded", "error", err)
	}
	if rdb != nil {
		defer rdb.Close()
	}

	// ClickHouse is a SELF-HEALING handle, not a connection made once here.
	// Dialling at startup meant a ClickHouse that was slow to become ready on a
	// server reboot left the API permanently without message logs, and a
	// ClickHouse restarted later left dead connections nobody replaced. Both
	// needed a human to fix a dependency whose absence is supposed to be a
	// degraded screen.
	clickhouse := store.NewClickHousePool(cfg.ClickHouseURL, logger)
	defer clickhouse.Close()
	if clickhouse.Configured() {
		logCtx, stopLog := context.WithCancel(context.Background())
		logDone := make(chan struct{})
		go func() { serverLog.Run(logCtx, clickhouse); close(logDone) }()
		defer func() { stopLog(); <-logDone }()
	}

	// The admin pool exists only to let the dev reset hook rebuild the demo
	// tenant, so it is opened only when those hooks are on. A production process
	// never holds a handle to the migration role.
	var adminPool *pgxpool.Pool
	if cfg.EnableDevEndpoints && cfg.DatabaseAdminURL != "" {
		adminPool, err = pgxpool.New(ctx, cfg.DatabaseAdminURL)
		if err != nil {
			return err
		}
		defer adminPool.Close()
	}

	// The operator console's pool. Separate from the tenant pool because its
	// connections carry cross-tenant visibility; keeping them apart means a
	// tenant handler cannot accidentally acquire one.
	operatorPool, err := store.OpenOperatorPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer operatorPool.Close()

	// The primary-node lease, before anything below can send, settle, bind or
	// resume a campaign: a second full node on these databases sent live
	// campaigns twice (nodelease.go, review of 22 Dec 2026). Waits up to
	// NODE_LEASE_WAIT for a draining predecessor, then stops. Released by
	// this defer, so after the whole shutdown below — sends drained, binds
	// closed, settlement stopped — and before the pools close.
	releaseNodeLease, err := holdNodeLease(ctx, cfg.Multinode, operatorPool, logger)
	if err != nil {
		return err
	}
	defer releaseNodeLease()

	sandbox := connector.NewSandbox(0)
	metrics := api.NewMetrics()

	// The workers below start before the API server exists, and settle messages
	// the server's webhooks must hear about.
	var liveServer atomic.Pointer[api.Server]
	messageSettled := func(ctx context.Context, identity store.Identity, record store.MessageRecord) {
		if server := liveServer.Load(); server != nil {
			server.MessageSettled(ctx, identity, record)
		}
	}

	notifier := liveCampaignNotifier{server: &liveServer}

	if clickhouse.Configured() {
		// Applies the sandbox carrier's delivery reports. A real carrier POSTs
		// these to an ingest endpoint; the sandbox queues them in-process, so
		// without this a message sits at "sent" forever and the delivered vs
		// undelivered distinction — the whole product — stays invisible.
		go resilience.Supervise(ctx, "delivery-drainer", 2*time.Second, logger,
			func(name string) { metrics.RecordIncident("worker_panic", name) },
			func(ctx context.Context) error {
				// Resolved per tick, so a ClickHouse restart is picked up by
				// the next tick rather than killing the worker for good.
				conn, err := clickhouse.Conn(ctx)
				if err != nil {
					return nil // nothing to drain while it is unreachable
				}
				drainer := &sending.Service{DB: pool, ClickHouse: conn, Connector: sandbox,
					Settled: messageSettled, Notifier: notifier}
				if server := liveServer.Load(); server != nil {
					drainer.Settler, drainer.Writer = server.Settler, server.Writer
				}
				applied, err := drainer.DrainSandboxReports(ctx)
				if err != nil {
					clickhouse.Drop()
				}
				if err == nil && applied > 0 {
					logger.Info("applied delivery reports", "count", applied)
				}
				return err
			})

		// One sweep for the life of the process. Its front is saved in
		// Postgres, so the next process reads on from where this one stopped.
		sweep := &sending.ReconcileSweep{Watermarks: store.ReconcilerWatermarks{Pool: operatorPool}}
		// Releases money held against messages a carrier accepted and never
		// reported on. Without it a lost report means a tenant is charged
		// forever for a message nobody can prove arrived.
		go resilience.Supervise(ctx, "reconciler", 15*time.Minute, logger,
			func(name string) { metrics.RecordIncident("worker_panic", name) },
			func(ctx context.Context) error {
				conn, err := clickhouse.Conn(ctx)
				if err != nil {
					return nil
				}
				reconciler := &sending.Service{DB: pool, ClickHouse: conn, Logger: logger,
					Settled: messageSettled, Notifier: notifier, Sweep: sweep}
				if server := liveServer.Load(); server != nil {
					reconciler.Settler, reconciler.Writer = server.Settler, server.Writer
				}
				// One call drains everything due: it walks forward from its saved
				// place in pages of 50,000, within its own time budget. It used
				// to be called up to 40 times, each re-reading a 6 h band.
				expired, err := reconciler.Reconcile(ctx, sending.DefaultValidityWindow, 50_000)
				// Only a failed ClickHouse read says anything about the handle;
				// a Postgres error while refunding used to drop it as well.
				if errors.Is(err, sending.ErrReconcileRead) {
					clickhouse.Drop()
				}
				if expired > 0 {
					logger.Info("reconciled stale messages", "expired", expired)
				}

				// Holds whose messages were never written: a page that failed
				// or a process that died between its hold and its rows.
				released, holdsErr := reconciler.ReleaseUnrecordedHolds(ctx, operatorPool,
					time.Now().Add(-sending.UnrecordedHoldAge), 1000)
				if released > 0 {
					logger.Warn("released holds for messages never recorded", "messages", released)
				}
				if holdsErr != nil {
					logger.Error("unrecorded holds not released", "error", holdsErr)
				}

				// Campaigns abandoned mid-fan-out. Same tick rather than a
				// second worker: it reads the same ClickHouse handle, runs in
				// milliseconds, and a campaign stuck at 'sending' is the
				// campaign-level version of exactly what the sweep above fixes
				// per message.
				landed, campaignErr := sending.ReconcileStuckCampaigns(ctx,
					operatorPool, pool, conn, sending.StuckCampaignWindow, 100, notifier)
				if landed > 0 {
					logger.Info("landed abandoned campaigns", "count", landed)
				}
				return errors.Join(err, campaignErr)
			})
	}

	// Parsed before the server starts: a malformed allowlist must stop the
	// process, not silently leave the console open to everyone.
	operatorAllowlist, err := api.ParseIPAllowlist(cfg.OperatorIPAllowlist)
	if err != nil {
		logger.Error("OPERATOR_IP_ALLOWLIST is not a list of addresses or CIDRs", "error", err)
		os.Exit(1)
	}
	carrierWebhookAllowlist, err := api.ParseIPAllowlist(cfg.CarrierWebhookIPAllowlist)
	if err != nil {
		logger.Error("RCS_WEBHOOK_IP_ALLOWLIST is not a list of addresses or CIDRs", "error", err)
		os.Exit(1)
	}

	// Left nil when no carrier is configured, which is the honest state for a
	// deployment without a commercial RCS agreement: capability discovery then
	// says so, rather than answering "unreachable" for every handset in India.
	// Uploads are off unless a root, a signing key and a public base URL are
	// all present. Any one missing and the endpoint refuses rather than half
	// working: a store with no signing key would serve identity documents to
	// anyone who guessed a path.
	var mediaStore *mediastore.Store
	if cfg.MediaRoot != "" && cfg.MediaSigningKey != "" && cfg.MediaBaseURL != "" {
		mediaStore = mediastore.New(cfg.MediaRoot, []byte(cfg.MediaSigningKey), cfg.MediaBaseURL)
		logger.Info("media uploads enabled", "root", cfg.MediaRoot)
	} else {
		logger.Warn("media uploads are DISABLED — set MEDIA_ROOT, MEDIA_SIGNING_KEY " +
			"and MEDIA_BASE_URL to accept agent artwork and verification documents")
	}

	// The agent identity is deliberately absent from both literals. It belongs
	// to a customer now, travels with the call, and a connector holding one
	// would make every tenant's handsets show the same brand. There is no
	// deployment-wide agent to fall back to, anywhere: an RCS_AIRTEL_AGENT_ID or
	// RCS_VI_BOT_ID left in an env file is not read.
	var rcsCarrier connector.RCSCapabilityChecker
	switch cfg.RCSCarrierName() {
	case "airtel":
		rcsCarrier = &connector.AirtelRCS{
			BaseURL:      cfg.RCSAirtelBaseURL,
			AuthToken:    cfg.RCSAirtelAuthToken,
			CustomerID:   cfg.RCSAirtelCustomerID,
			SubAccountID: cfg.RCSAirtelSubAccountID,
		}
	case "vi":
		rcsCarrier = &connector.ViRCS{
			BaseURL:      cfg.RCSViBaseURL,
			TokenURL:     cfg.RCSViTokenURL,
			ClientID:     cfg.RCSViClientID,
			ClientSecret: cfg.RCSViClientSecret,
		}
	case "google":
		// A key that cannot be read stops the process: RCS_VENDOR=google says
		// this deployment is meant to be testing RCS, and starting without it
		// would refuse every RCS message with nothing in the log to say why.
		key, err := os.ReadFile(cfg.RCSGoogleServiceAccountFile)
		if err != nil {
			logger.Error("RCS_GOOGLE_SERVICE_ACCOUNT_FILE cannot be read", "error", err)
			os.Exit(1)
		}
		google := &connector.GoogleRBM{BaseURL: cfg.RCSGoogleBaseURL, ServiceAccountJSON: key}
		if health := google.Health(ctx); !health.Healthy {
			logger.Error("Google RBM service account is not usable", "detail", health.Detail)
			os.Exit(1)
		}
		rcsCarrier = google
	}
	// The same carrier serves capability discovery, template registration and
	// sending. Registering it per channel is what keeps an SMS from being handed
	// to an RCS gateway that would 400 every message.
	// SMS goes over the operator bind its route chose; with no binds it falls
	// through to the sandbox exactly as before.
	smpp := &connector.SMPPRouter{Fallback: sandbox}
	carriers := connector.Registry{Default: smpp}
	// With no carrier in the environment, RCS operators come from the
	// rcs_connections table instead, several at once. An empty router leaves
	// RCS on the sandbox, as before.
	var rcsRouter *connector.RCSRouter
	if rcsCarrier == nil {
		rcsRouter = &connector.RCSRouter{}
		carriers.ByChannel = map[string]connector.Connector{"RCS": rcsRouter}
	}
	if rcsCarrier != nil {
		logger.Info("rcs carrier enabled", "vendor", rcsCarrier.Vendor())
		if sender, ok := rcsCarrier.(connector.Connector); ok {
			carriers.ByChannel = map[string]connector.Connector{"RCS": sender}
		}
		// Without a webhook nothing ever settles: every RCS message sits in
		// flight until the reconciler expires it and refunds a message that may
		// well have arrived. Said at boot because it is invisible otherwise —
		// sending looks perfect and the money comes back hours later.
		if cfg.CarrierWebhookToken == "" {
			logger.Warn("rcs carrier is configured but RCS_WEBHOOK_TOKEN is not: " +
				"no delivery reports or template decisions will be accepted")
		}
	}

	// A bad key is fatal rather than degraded: a deployment that meant to
	// encrypt bind passwords and silently could not is worse than one that
	// refuses to start.
	connectionSecrets, err := secrets.NewBox(cfg.ConnectionEncryptionKey)
	if err != nil {
		logger.Error("connection encryption key is not usable", "error", err)
		os.Exit(1)
	}
	if connectionSecrets == nil {
		logger.Warn("no CONNECTION_ENCRYPTION_KEY set — operator SMPP bind " +
			"passwords cannot be stored, so no connection can be enabled, " +
			"and nobody can enrol a second factor")
		// Operator MFA is required and enrolment needs the key, so every
		// operator not yet enrolled can reach nothing but /me: the console is
		// locked with no message but a 500 at enrolment (review 2026-12-20,
		// finding 6). Said as an error, with the count and the way out.
		var unenrolled int
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM operator_users WHERE NOT mfa_enabled`).Scan(&unenrolled); err == nil && unenrolled > 0 {
			logger.Error("operator console locked: operator MFA is required but cannot be "+
				"enrolled without CONNECTION_ENCRYPTION_KEY; set the key and restart",
				"operators_without_mfa", unenrolled)
		}
	} else {
		// TOTP secrets enrolled before they were sealed. Here rather than in a
		// goose migration because only this process holds the key. A failure
		// costs nothing but time: an unsealed secret still verifies, and the
		// next boot tries again.
		if sealed, err := store.SealLegacyMfaSecrets(ctx, pool, connectionSecrets); err != nil {
			logger.Error("sealing plaintext mfa secrets failed; will retry next boot",
				"error", err, "sealed", sealed)
		} else if sealed > 0 {
			logger.Info("sealed plaintext mfa secrets", "count", sealed)
		}
	}

	// ON, on the evidence — the second time of asking.
	//
	// Caching these reads measured as noise when it was first tried: 19.2
	// accepted/sec before, 18.4 after. That was correct at the time and for the
	// wrong-looking reason — ClickHouse was holding a full core on row-at-a-time
	// inserts, so nothing else in the send path could show up above it.
	//
	// With the warehouse write coalesced the ceiling moved to ~35/sec, and the
	// six Postgres round trips a send makes for the same handful of rows are now
	// a visible share of what is left rather than something hidden behind a
	// saturated warehouse.
	//
	// Two seconds is the ceiling on staleness, not the norm: suspend, reinstate,
	// throttle and sender approve/reject/edit/delete each drop their entry the
	// moment they change it, so an operator's action takes effect on the next
	// request. The wallet balance and suppression stay uncached — see hotcache.go
	// for why those two are different in kind, not in degree.
	hot := store.NewHotCache(2 * time.Second)

	apiServer := &api.Server{DB: pool, Redis: rdb, Logger: logger, Hot: hot,
		ClickHouse: clickhouse, Connector: sandbox, Metrics: metrics,
		EnableDevEndpoints: cfg.EnableDevEndpoints,
		Commit:             commit,
		DevCodeTenant:      uuid.MustParse(demoseed.TenantID),
		SignupInviteCode:   cfg.SignupInviteCode, AdminDB: adminPool,
		Secrets:               connectionSecrets,
		SMPP:                  smpp,
		DLTChain:              cfg.DLTTelemarketerChain,
		SMPPEnvironment:       cfg.SMPPEnvironment,
		RCS:                   rcsRouter,
		Media:                 mediaStore,
		AllowGreyRoutes:       cfg.AllowGreyRoutes,
		OperatorAllowlist:     operatorAllowlist,
		TrustedProxies:        cfg.TrustedProxies,
		BFFClientIPToken:      cfg.BFFClientIPToken,
		DND:                   dndRegister(cfg.DNDMode),
		DNDMode:               cfg.DNDMode,
		ApprovedLinkCountries: cfg.ApprovedLinkCountries,
		LinkDomainTarget:      cfg.LinkDomainTarget,
		Abuse: api.AbuseLimits{PerIPMinute: cfg.AbuseIPPerMinute,
			PerTokenMinute: cfg.AbuseTokenPerMinute, PerKeyMinute: cfg.AbuseKeyPerMinute,
			Ignore: cfg.AbuseIgnore},
		SendRatePerSecond: cfg.SendRatePerSecond,
		RetentionFloor:    store.LegalFloor{Days: cfg.MessageLogLegalMinDays, From: cfg.MessageLogLegalMinFrom},
		OperatorDB:        operatorPool, AppBaseURL: cfg.AppBaseURL, LinkBaseURL: cfg.LinkBaseURL,
		ConfigKeys:               presentKeys(api.ChannelConfigKeyNames()),
		EmailRegion:              strings.TrimSpace(os.Getenv("SES_REGION")),
		MetaAppID:                strings.TrimSpace(os.Getenv("META_APP_ID")),
		MetaConfigID:             strings.TrimSpace(os.Getenv("META_EMBEDDED_SIGNUP_CONFIG_ID")),
		MetaGraphVersion:         envOr("META_GRAPH_API_VERSION", "v21.0"),
		MetaAppSecret:            strings.TrimSpace(os.Getenv("META_APP_SECRET")),
		MetaVerifyToken:          strings.TrimSpace(os.Getenv("META_WEBHOOK_VERIFY_TOKEN")),
		WhatsAppOnboardingCap:    atoiOr(os.Getenv("WHATSAPP_ONBOARDING_CAP"), 10),
		RCSCarrier:               rcsCarrier,
		Carriers:                 carriers,
		CarrierWebhookToken:      cfg.CarrierWebhookToken,
		GoogleWebhookClientToken: cfg.RCSGoogleWebhookClientToken,
		CarrierWebhookAllowlist:  carrierWebhookAllowlist,
		MetricsToken:             strings.TrimSpace(os.Getenv("METRICS_TOKEN")),
		// SHADOW PUBLISH: nil unless BUS_SHADOW_PUBLISH=true with BUS_DRIVER=kafka.
		ShadowSettled: shadowSettled(shadow),
		Mail: &mailer.Mailer{
			APIKey: cfg.ResendAPIKey, From: cfg.MailFrom, Logger: logger,
		}}
	liveServer.Store(apiServer)

	// Batch the transactional send path. The sends already in flight go through
	// the pipeline together — one suppression query, one wallet movement per
	// tenant, one carrier call and one ClickHouse write between all of them,
	// instead of that many round trips each. Callers still wait for their own
	// real outcome; nothing is deferred and nothing is acknowledged early.
	apiServer.StartSendCoalescer()
	// Delivery reports are settled in batches by one goroutine, and every
	// message write goes through one writer. Started before the binds are
	// dialled, so no receipt arrives with nowhere to go.
	apiServer.StartSettlement(cfg.ReceiptLogDir)
	// Accepted sends are kept on disk until finished, so the send API answers
	// in milliseconds without anything being lost to a crash.
	apiServer.StartSendJournal(cfg.SendJournalDir)
	// Campaigns fan out in the background, side by side.
	apiServer.StartCampaignRunner(cfg.CampaignConcurrency)
	// Message webhooks go out on a fixed set of workers.
	apiServer.StartWebhookWorkers(32)

	// Said at every boot, because "rotate the seeded password" is exactly the
	// kind of task that stays open forever when nothing mentions it again.
	api.WarnOnPublishedOperatorPassword(ctx, apiServer)

	server := &http.Server{
		Addr:              cfg.ControlAPIAddr,
		Handler:           api.NewRouter(apiServer),
		ReadHeaderTimeout: 10 * time.Second,
	}

	bootCarriersThenResume(ctx, apiServer, logger)

	// Then keeps the binds in step with the console once a minute: a new
	// connection goes live within a minute and a failed dial is retried without
	// a restart.
	go resilience.Supervise(ctx, "smpp-binds", time.Minute, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.ReloadSMPPBinds)

	// RCS operator accounts, the same way: enabled in the database, live within
	// a minute.
	go resilience.Supervise(ctx, "rcs-connections", time.Minute, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.ReloadRCSConnections)

	// Launches scheduled campaigns when their time comes. Without it a campaign
	// with a send time was saved as scheduled and never sent.
	go resilience.Supervise(ctx, "campaign-scheduler", 30*time.Second, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.LaunchDueCampaigns)

	// Runs active journeys: enrols their trigger lists and moves each enrolled
	// contact through its send and wait steps. Without it a journey was stored,
	// activated and never sent anything.
	go resilience.Supervise(ctx, "journeys", 30*time.Second, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.RunJourneys)

	// Makes owed webhook retries. They live in webhook_retries, so one owed
	// across a restart is made by the next process instead of lost.
	go resilience.Supervise(ctx, "webhook-retries", 15*time.Second, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.RetryDueWebhooks)

	// Every log row older than 90 days goes. See migration 00090.
	go resilience.Supervise(ctx, "log-retention", time.Hour, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.PurgeExpiredLogs)
	// Send idempotency keys older than a day. Without it the table kept
	// every keyed send ever made (migration 00099).
	go resilience.Supervise(ctx, "send-key-retention", time.Hour, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.PurgeExpiredSendKeys)
	// Holds each tenant's message log to the retention it chose.
	// Release records older than any window in which a second refund of
	// their message is possible. Kept forever they grew 10-20 GB a day at
	// 100 crore messages.
	go resilience.Supervise(ctx, "release-retention", 10*time.Minute, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		func(ctx context.Context) error {
			deleted, err := sending.PruneMessageReleases(ctx, operatorPool, time.Now())
			if deleted > 0 {
				logger.Info("pruned message release records", "deleted", deleted)
			}
			return err
		})

	go resilience.Supervise(ctx, "message-retention", time.Hour, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.EnforceMessageRetention)

	// Emails alert recipients when a rule goes into breach, and scheduled
	// reports when they fall due. Both no-op without RESEND_API_KEY.
	go resilience.Supervise(ctx, "alerts", 5*time.Minute, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.EvaluateAlerts)
	go resilience.Supervise(ctx, "scheduled-reports", 5*time.Minute, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.SendDueReports)

	// Issues last month's GST invoices early in each new month. Before this,
	// invoices existed only in the demo seed.
	go resilience.Supervise(ctx, "invoicing", time.Hour, logger,
		func(name string) { metrics.RecordIncident("worker_panic", name) },
		apiServer.IssueMonthlyInvoices)
	// Asks carriers for the verdict on pending templates, so an approval is not
	// lost when the carrier's webhook is missing (Airtel's was never registered).
	apiServer.StartCarrierTemplatePoller(ctx)

	errs := make(chan error, 1)
	go func() {
		logger.Info("control-api listening", "addr", cfg.ControlAPIAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = server.Shutdown(shutdownCtx)
	// After the listener, so no new send can be queued behind the ones being
	// drained. A batch in flight has money held against it and messages already
	// recorded; abandoning it there is the one shutdown that loses something.
	apiServer.StopSendCoalescer()
	// Keyed sends store their outcome on their idempotency key after the
	// batch answers them. Waited for here, while Postgres is still open: a
	// claim left without one is sent again by the client's retry. A batch
	// ends inside CoalesceTimeout, so this is the longest any can need.
	if running := apiServer.WaitKeyedSends(sending.CoalesceTimeout); running > 0 {
		logger.Warn("keyed sends still storing their outcome at shutdown; journaled ones "+
			"are stored by recovery at next boot", "count", running)
	}
	// The sends already answered are finished while the binds they need are up.
	apiServer.StopSendJournal()
	// Campaigns stop between pages before anything they need goes away.
	apiServer.StopCampaignRunner(20 * time.Second)
	// Binds next: once they are closed no receipt can arrive, and the ones
	// already acknowledged are all in the settler's queue to be drained.
	if apiServer.SMPP != nil {
		apiServer.SMPP.Sync(nil, connector.SMPPEvents{}, apiServer.SMPP.Configured())
	}
	// Late submit outcomes the binds answered, while the writer they need is
	// still up. Up to 65,536 used to be dropped on every deploy; what this
	// cannot finish in time stays in the receipt log for the next process.
	lateCtx, cancelLate := context.WithTimeout(context.Background(), api.LateDrainTimeout)
	apiServer.DrainLateSubmits(lateCtx)
	cancelLate()
	apiServer.StopSettlement()
	// The node lease is released after this returns (the deferred
	// releaseNodeLease), with nothing left that sends or settles.
	return err
}

// presentKeys says which of these environment keys hold a value. Only the
// yes or no leaves here: the operator console lists keys by name and presence,
// and a value it never receives is a value it can never show.
func presentKeys(names []string) map[string]bool {
	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[name] = strings.TrimSpace(os.Getenv(name)) != ""
	}
	return present
}

// dndRegister is the register DND_MODE names. Only operator trusts anything:
// deny has none, and ncpr has no client yet, so both refuse Indian
// promotional SMS rather than send it unchecked.
func dndRegister(mode string) sending.DNDRegister {
	if mode == "operator" {
		return sending.OperatorScrubs{}
	}
	return sending.CacheDNDLookups(sending.NoDNDRegister{}, time.Now)
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func atoiOr(value string, fallback int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n > 0 {
		return n
	}
	return fallback
}

// bootSteps is what the boot sequence calls on the API server, as an interface
// so its order can be tested without a database or a carrier.
type bootSteps interface {
	BootSMPP(ctx context.Context) string
	BootRCS(ctx context.Context) string
	RecoverSends(ctx context.Context)
	ResumeOrphanedCampaigns(ctx context.Context) (int, error)
}

// bootCarriersThenResume brings every carrier up, then finishes the work the
// last process left. The order is load-bearing.
func bootCarriersThenResume(ctx context.Context, server bootSteps, logger *slog.Logger) {
	// The first reload runs here, synchronously, before the server takes any
	// traffic: until it has, the router cannot tell a deployment with operators
	// from one without, and a minute of SMS after every deploy would be handed to
	// the sandbox, marked delivered and charged.
	logger.Info(server.BootSMPP(ctx))
	// RCS operator accounts the same way, and for the same reason, before
	// anything below sends. This used to run after RecoverSends and the
	// campaign resume: with RCS configured in the database the router was
	// still empty then, so a recovered RCS batch went to the sandbox and was
	// marked delivered and charged, and a resumed RCS campaign was refused.
	logger.Info(server.BootRCS(ctx))
	// With every carrier up, whatever the last process answered and did not
	// finish.
	server.RecoverSends(ctx)
	// After the carriers: a campaign the last process left half-sent continues
	// from its cursor now, not when the stuck-campaign sweep next notices it.
	if resumed, err := server.ResumeOrphanedCampaigns(ctx); resumed > 0 || err != nil {
		logger.Info("resumed campaigns left sending", "count", resumed, "error", err)
	}
}

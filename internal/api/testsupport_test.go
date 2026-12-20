package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/saeedafri/sms-be/internal/platform/mediastore"
	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"github.com/saeedafri/sms-be/internal/api"
	"github.com/saeedafri/sms-be/internal/domain/auth"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/domain/compliance"
	gen "github.com/saeedafri/sms-be/internal/gen/api"
	"github.com/saeedafri/sms-be/internal/store"
)

// harness is a live server backed by the real test database. These are
// integration tests on purpose: the thing most worth proving about identity is
// that RLS, the SECURITY DEFINER resolution functions, and the handlers agree
// with each other, and a mocked store would prove none of that.
// syncBuffer is a bytes.Buffer that several goroutines may use at once.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

type harness struct {
	t      *testing.T
	router http.Handler
	pool   *pgxpool.Pool
	admin  *pgxpool.Pool
	// logs captures the server's structured output so tests can read tokens
	// the API deliberately never returns in a response. Locked, because the
	// server writes to it from its own goroutines — a delivery receipt, an
	// inbound reply — while a test is reading it.
	logs *syncBuffer
	// clock is the time tests that pin Server.Now move by hand.
	clock time.Time
	// operatorPool carries app.operator=on, for rebuilding the router in
	// variants like newHarnessWithInviteCode.
	operatorPool *pgxpool.Pool
	// senderSeq numbers seeded sender headers so they stay unique within one
	// harness.
	senderSeq int
	// tenants is every tenant this harness seeded, so a variant that also
	// writes to ClickHouse can clean up there — the warehouse has no foreign
	// keys and would otherwise keep rows for tenants Postgres has dropped.
	tenants []uuid.UUID
	// sampleCampaign, sampleWebhook and sampleVerifyService are ids seeded on
	// demand for tests that walk templated paths, cached so a walk of every
	// route seeds one of each rather than one per route.
	sampleCampaign      string
	sampleWebhook       string
	sampleVerifyService string
	// server is the same value the router dispatches to. Handlers are methods
	// on the pointer, so a test can swap a dependency in place — a carrier
	// stub, say — without rebuilding the router or copying this literal again.
	server *api.Server
}

// newHarnessWithInviteCode builds a server that gates self-registration, which
// is what a public deployment looks like.
// From a laptop the datastores are behind an SSH tunnel, so a query costs
// ~50ms and opening a pool costs a TCP handshake, a Postgres startup and a
// ping on top of it. Opening three of them PER TEST cost about a second before
// any test did anything, which across this package's 400-odd tests was roughly
// seven minutes of the run spent connecting.
//
// So they are opened once for the package and shared. pgxpool is safe for
// concurrent use and every test already isolates itself by tenant, so sharing
// the handle changes nothing a test can observe — only how often we pay for it.
var (
	sharedPool         *pgxpool.Pool
	sharedAdminPool    *pgxpool.Pool
	sharedOperatorPool *pgxpool.Pool
	sharedPoolsOpen    bool
)

// openSized opens a pool with room for the parallel run.
func openSized(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func TestMain(m *testing.M) {
	code := func() int {
		url, adminURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_ADMIN_URL")
		if url != "" && adminURL != "" {
			ctx := context.Background()
			var err error
			// Sized for the parallel run. pgxpool defaults to max(4, NumCPU)
			// connections; ten tests each holding a transaction open past that
			// ceiling do not fail, they queue — and the queue shows up as
			// "context deadline exceeded" in whichever test happened to be
			// waiting, which reads as a slow query rather than as contention.
			if sharedPool, err = openSized(ctx, url, 12); err != nil {
				fmt.Fprintf(os.Stderr, "open app pool: %v\n", err)
				return 1
			}
			defer sharedPool.Close()
			if sharedAdminPool, err = openSized(ctx, adminURL, 12); err != nil {
				fmt.Fprintf(os.Stderr, "open admin pool: %v\n", err)
				return 1
			}
			defer sharedAdminPool.Close()
			// Carries app.operator=on, which is what lets an operator handler
			// read across tenants at all.
			if sharedOperatorPool, err = store.OpenOperatorPool(ctx, url); err != nil {
				fmt.Fprintf(os.Stderr, "open operator pool: %v\n", err)
				return 1
			}
			defer sharedOperatorPool.Close()
			sharedPoolsOpen = true
		}
		return m.Run()
	}()
	os.Exit(code)
}

func newHarnessWithInviteCode(t *testing.T, code string) *harness {
	t.Helper()
	h := newHarness(t)
	h.router = api.NewRouter(&api.Server{
		DB: h.pool, OperatorDB: h.operatorPool, AdminDB: h.admin,
		EnableDevEndpoints: true, Gateway: billing.ManualGateway{},
		SignupInviteCode: code, ChannelModes: testChannelModes,
		Logger: slog.New(slog.NewJSONHandler(h.logs,
			&slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return h
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	if !sharedPoolsOpen {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_ADMIN_URL not set")
	}
	// Opened once in TestMain. Not closed here: the pools outlive every test.
	//
	// The operator pool carries app.operator=on. Without it every /v1/operator
	// route in these tests reads through the plain tenant pool, where row-level
	// security correctly refuses cross-tenant rows — so an operator handler that
	// works in production returns an empty queue or a 404 here, and looks like a
	// bug in the handler rather than a missing pool.
	pool, admin, operator := sharedPool, sharedAdminPool, sharedOperatorPool

	logs := &syncBuffer{}
	h := &harness{t: t, pool: pool, admin: admin, logs: logs, operatorPool: operator}
	h.server = &api.Server{
		DB:                 pool,
		EnableDevEndpoints: true,
		// A capture gateway, because production now refuses a tenant top-up when
		// none is configured — fail closed, since the manual gateway hands out
		// money for free. Tests that exercise a successful capture have to say
		// which processor took it, exactly as a real deployment does.
		Gateway:    billing.ManualGateway{},
		OperatorDB: operator,
		AdminDB:    admin,
		// A fixed key, so the connection specs exercise the real encrypt path
		// rather than the no-key refusal.
		Secrets: testSecretsBox(t),
		// Uploads write to a directory the test owns, so the dimension and
		// signing paths are exercised against real bytes on a real disk rather
		// than a stub that would agree with whatever the handler did.
		Media:  mediastore.New(t.TempDir(), []byte("test-signing-key"), "https://api.test"),
		Logger: slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		// The harness's only carrier is the sandbox. Counted as live for SMS
		// and RCS, the two channels that send for real; WhatsApp and Email
		// stay in sandbox and Voice disabled, as on a deployment with no
		// connector for them.
		ChannelModes: testChannelModes,
	}
	h.router = api.NewRouter(h.server)
	return h
}

// rebuildRouter re-mounts the routes from the CURRENT server. Needed only for
// dependencies read at router-build time — the carrier webhook token decides
// whether those routes exist at all — since everything else is read per request
// off the same Server pointer.
func (h *harness) rebuildRouter() {
	h.router = api.NewRouter(h.server)
}

type account struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Email    string
	Token    string
	Role     string
}

// newAccount seeds a tenant, a user and an active session directly, so tests of
// (say) GET /v1/me do not depend on signup working yet.
func (h *harness) newAccount(role string) account {
	h.t.Helper()
	ctx := context.Background()

	tenantID, userID := uuid.New(), uuid.New()
	email := "user-" + userID.String() + "@example.test"

	hash, err := auth.HashPassword("test-password-123")
	if err != nil {
		h.t.Fatalf("HashPassword: %v", err)
	}
	if _, err := h.admin.Exec(ctx,
		`INSERT INTO tenants (id, name, country) VALUES ($1, $2, 'IN')`,
		tenantID, "Org "+tenantID.String()[:8]); err != nil {
		h.t.Fatalf("seed tenant: %v", err)
	}
	if _, err := h.admin.Exec(ctx,
		`INSERT INTO users (id, email, name, password_hash, email_verified)
		 VALUES ($1, $2, $3, $4, true)`,
		userID, email, "Test User", hash); err != nil {
		h.t.Fatalf("seed user: %v", err)
	}
	if _, err := h.admin.Exec(ctx,
		`INSERT INTO tenant_users (tenant_id, user_id, role) VALUES ($1, $2, $3)`,
		tenantID, userID, role); err != nil {
		h.t.Fatalf("seed membership: %v", err)
	}

	raw, tokenHash, err := auth.NewToken()
	if err != nil {
		h.t.Fatalf("NewToken: %v", err)
	}
	if _, err := h.admin.Exec(ctx,
		`INSERT INTO sessions (tenant_id, user_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, now() + interval '24 hours')`,
		tenantID, userID, tokenHash); err != nil {
		h.t.Fatalf("seed session: %v", err)
	}

	h.tenants = append(h.tenants, tenantID)

	h.tenants = append(h.tenants, tenantID)

	h.t.Cleanup(func() {
		ctx := context.Background()
		// The wallet ledger is append-only, and its trigger fires on the
		// CASCADE from tenants — so any tenant that ever funded a wallet could
		// not be deleted, and the delete failed silently because the error was
		// discarded. Tenants and their messages accumulated across every run:
		// enough of them that a reconciler test asserting on a global count
		// started failing after a day of use, and long enough for a fixed test
		// id to collide with its own previous run.
		//
		// Disabled, deleted and re-enabled inside ONE transaction.
		//
		// ALTER TABLE ... DISABLE TRIGGER is DDL and takes an ACCESS EXCLUSIVE
		// lock, so doing it in a transaction means every other session blocks
		// until the commit rather than observing the trigger switched off.
		// Doing it in three separate statements switched it off for the whole
		// database for a few milliseconds, and `go test ./...` runs packages in
		// parallel — which is how the store package's append-only test failed
		// while this fixture was cleaning up a tenant in another package.
		if err := deleteTenantWithLedger(ctx, h.admin, tenantID); err != nil {
			h.t.Logf("tenant %s was not cleaned up: %v", tenantID, err)
		}
		_, _ = h.admin.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	return account{TenantID: tenantID, UserID: userID, Email: email, Token: raw, Role: role}
}

// trackTenant registers a tenant created by the code under test (e.g. signup)
// for cleanup.
func (h *harness) trackTenant(email string) {
	h.t.Cleanup(func() {
		ctx := context.Background()
		_, _ = h.admin.Exec(ctx,
			`DELETE FROM tenants WHERE id IN (
			   SELECT tu.tenant_id FROM tenant_users tu
			   JOIN users u ON u.id = tu.user_id WHERE u.email = $1)`, email)
		_, _ = h.admin.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})
}

type response struct {
	Code   int
	Body   []byte
	Header http.Header
}

func (r response) decode(t *testing.T, into any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, into); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
}

func (r response) errorCode(t *testing.T) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	r.decode(t, &body)
	if body.Error.Message == "" {
		t.Errorf("error body has no message: %s", r.Body)
	}
	return body.Error.Code
}

func (h *harness) do(method, path, token string, body any) response {
	h.t.Helper()

	var reader *bytesReader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("marshal request: %v", err)
		}
		reader = newBytesReader(encoded)
	}

	var req *http.Request
	if reader != nil {
		req = httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return response{Code: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}
	return parsed
}

// bytesReader adapts a byte slice to the io.Reader httptest.NewRequest wants,
// without pulling bytes.Reader's Seek/ReadAt surface into the test API.
type bytesReader struct {
	data []byte
	pos  int
}

func newBytesReader(data []byte) *bytesReader { return &bytesReader{data: data} }

func (r *bytesReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

// setEmailVerified flips the flag directly, so a test can start from an
// unverified account without going through signup.
// doRaw posts a body the harness does not encode — a multipart upload, where
// the point of the test is what the bytes are.
func (h *harness) doRaw(method, path, token, contentType string, body []byte) response {
	h.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return response{Code: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

func (h *harness) setEmailVerified(userID uuid.UUID, verified bool) {
	h.t.Helper()
	if _, err := h.admin.Exec(context.Background(),
		`UPDATE users SET email_verified = $1 WHERE id = $2`, verified, userID); err != nil {
		h.t.Fatalf("set email_verified: %v", err)
	}
}

// lastIssuedToken pulls a token out of the server's own log. Email delivery is
// not wired up yet, and the token is deliberately never returned in a response
// — so reading the log is how a test completes the flow, and it exercises the
// real code path rather than a test-only escape hatch.
func (h *harness) lastIssuedToken(t *testing.T, kind string) string {
	t.Helper()

	var found string
	for _, line := range strings.Split(h.logs.String(), "\n") {
		if line == "" {
			continue
		}
		var entry struct {
			Msg   string `json:"msg"`
			Kind  string `json:"kind"`
			Token string `json:"mail_fallback_token"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.Msg == "account token issued" && entry.Kind == kind {
			found = entry.Token
		}
	}
	if found == "" {
		t.Fatalf("no %s token found in the server log:\n%s", kind, h.logs.String())
	}
	return found
}

// enableMfa takes an account all the way through enrolment and returns the
// secret, for tests that need MFA already on.
func (h *harness) enableMfa(t *testing.T, acct account) string {
	t.Helper()

	res := h.do(http.MethodPost, "/v1/auth/mfa/enroll", acct.Token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("enroll: status = %d; body = %s", res.Code, res.Body)
	}
	var enrollment struct {
		Secret string `json:"secret"`
	}
	res.decode(t, &enrollment)

	code, err := totp.GenerateCodeCustom(enrollment.Secret, time.Now().UTC(), totp.ValidateOpts{
		Period: 30, Skew: 1, Digits: 6,
	})
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	confirm := h.do(http.MethodPost, "/v1/auth/mfa/enroll/confirm", acct.Token,
		map[string]string{"code": code})
	if confirm.Code != http.StatusOK {
		t.Fatalf("confirm enrolment: status = %d; body = %s", confirm.Code, confirm.Body)
	}
	return enrollment.Secret
}

// doWithHeaders is do() plus extra request headers, for operations whose
// contract puts meaning in a header — Idempotency-Key, notably.
func (h *harness) doWithHeaders(method, path, token string, body any,
	headers map[string]string) response {
	h.t.Helper()

	var reader *bytesReader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("marshal request: %v", err)
		}
		reader = newBytesReader(encoded)
	}
	var req *http.Request
	if reader != nil {
		req = httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return response{Code: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

// operatorToken signs in as platform staff.
//
// Operators are a separate identity system with their own table and endpoint, so
// there is no way to derive one from newAccount — a tenant token is refused on
// every /v1/operator route, which is the property those routes exist to have.
// The harness's own operator. Exported as constants because the MFA specs sign
// this account in more than once and must present the same credentials.
const (
	harnessOperatorEmail    = "harness-ops@relay.internal"
	harnessOperatorPassword = "harness-ops-password"
)

func (h *harness) operatorToken() string {
	h.t.Helper()
	return h.operatorTokenAs(harnessOperatorEmail, "admin")
}

// operatorTokenAs signs in as a console operator holding this role. The
// harness's own operator is an admin; a test of what a plain operator may not
// do needs one that is not.
func (h *harness) operatorTokenAs(email, role string) string {
	h.t.Helper()
	password := harnessOperatorPassword
	hash, err := auth.HashPassword(password)
	if err != nil {
		h.t.Fatalf("hash operator password: %v", err)
	}
	if _, err := h.admin.Exec(context.Background(), `
		INSERT INTO operator_users (email, name, password_hash, role)
		VALUES ($1, 'Harness Ops', $2, $3)
		ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash,
		                                  role = EXCLUDED.role,
		                                  mfa_enabled = false, mfa_secret = NULL`,
		email, hash, role); err != nil {
		h.t.Fatalf("seed operator: %v", err)
	}
	res := h.do(http.MethodPost, "/v1/operator/login", "",
		map[string]any{"email": email, "password": password})
	if res.Code != http.StatusOK {
		h.t.Fatalf("operator login = %d\n%s", res.Code, res.Body)
	}
	// Operator login answers a discriminated union, exactly like tenant login:
	// a session, or a second-factor challenge when the operator has MFA
	// enrolled. Reading `token` off the top level silently returned "" the day
	// that landed, and every operator spec failed with a 401 that looked like an
	// authorisation bug.
	var out struct {
		Session struct {
			Token string `json:"token"`
		} `json:"session"`
	}
	res.decode(h.t, &out)
	if out.Session.Token == "" {
		h.t.Fatalf("operator login returned no session: %s", res.Body)
	}
	return out.Session.Token
}

// createRegistration submits one compliance registration and returns its id.
func (h *harness) createRegistration(token string) string {
	h.t.Helper()
	res := h.do(http.MethodPost, "/v1/registrations", token, map[string]any{
		"country": "IN", "objectKey": "pe_rtm_entity", "fields": indiaEntityFields(),
	})
	if res.Code != http.StatusCreated && res.Code != http.StatusOK {
		h.t.Fatalf("create registration = %d\n%s", res.Code, res.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	res.decode(h.t, &out)
	return out.ID
}

// testSecretsBox builds the encryption box the connection routes need.
func testSecretsBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, err := secrets.NewBox(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	if err != nil {
		t.Fatalf("test secrets box: %v", err)
	}
	return box
}

// deleteTenantWithLedger removes a fixture tenant, including the append-only
// wallet ledger that cascades from it.
//
// The append-only trigger fires on the CASCADE, so a tenant that funded a
// wallet — which every send fixture does — cannot be deleted at all while it is
// enabled. Switching it off is therefore necessary and switching it off
// GLOBALLY is not: the whole thing runs in one transaction so the DDL lock
// serialises it against every other session.
func deleteTenantWithLedger(ctx context.Context, admin *pgxpool.Pool, tenantID uuid.UUID) error {
	tx, err := admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`ALTER TABLE wallet_ledger DISABLE TRIGGER wallet_ledger_append_only`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`ALTER TABLE wallet_ledger ENABLE TRIGGER wallet_ledger_append_only`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// registerEntity approves every entity-tier registration the country's regime
// declares — India's principal entity and TM mapping, the US brand and campaign
// — which the send gate requires before any message leaves. Fixtures that seed
// an approved sender call it; a test about the entity rule itself does not.
func (h *harness) registerEntity(tenantID uuid.UUID, country string) {
	h.t.Helper()
	regime, known := compliance.For(country)
	if !known {
		return
	}
	for _, object := range regime.RegistrationObjects() {
		if object.Tier != compliance.TierEntity {
			continue
		}
		if _, err := h.admin.Exec(context.Background(), `
			INSERT INTO registrations (tenant_id, country, object_key, status)
			VALUES ($1, $2, $3, 'approved')
			ON CONFLICT (tenant_id, country, object_key) WHERE object_key <> 'cta_whitelist'
			DO UPDATE SET status = 'approved'`,
			tenantID, country, object.Key); err != nil {
			h.t.Fatalf("register entity %s/%s: %v", country, object.Key, err)
		}
	}
}

func testChannelModes(channel string) gen.CapabilityMode {
	switch channel {
	case "SMS", "RCS":
		return gen.CapabilityModeLive
	case "WHATSAPP", "EMAIL":
		return gen.CapabilityModeSandbox
	}
	return gen.CapabilityModeDisabled
}

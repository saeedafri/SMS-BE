package sending_test

import (
	"context"
	"errors"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/compliance"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

type fixture struct {
	t        *testing.T
	service  *sending.Service
	sandbox  *connector.Sandbox
	identity store.Identity
	senderID uuid.UUID
	// templateID is an approved template whose whole body is one variable, so
	// it is a legal template for any text of up to 30 characters, the most DLT
	// takes in one variable. A test sending longer text registers its own with
	// registerTemplate.
	//
	// India's regime now requires every send to carry a registered template and
	// to be an instantiation of it, which is correct and is tested properly in
	// the messaging package and in the binding tests. These tests are about
	// money, settlement and batching; making each of them also construct a
	// matching body would make them worse at the thing they exist to check.
	templateID uuid.UUID
}

// One set of handles for the package, opened once.
//
// From a laptop the datastores are behind an SSH tunnel, so opening a pool
// costs a handshake and a ping at ~50ms a round trip. newFixture opened three
// of them per test; with forty-odd tests that was most of a minute spent
// connecting before any test did anything.
var (
	sendPools     sync.Once
	sendPG        *pgxpool.Pool
	sendAdmin     *pgxpool.Pool
	sendCH        driver.Conn
	sendPoolsErr  error
	sendPoolsOpen bool
)

// openSizedPool opens a pool with room for the parallel run.
func openSizedPool(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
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

func openSendPools(pgURL, adminURL, chURL string) error {
	sendPools.Do(func() {
		ctx := context.Background()
		// Sized for the parallel run, like the api package's. pgxpool defaults
		// to max(4, NumCPU); parallel tests holding transactions past that
		// ceiling do not fail, they QUEUE — and the queue surfaces as
		// "context deadline exceeded" in whichever test was waiting, which
		// reads as a slow query rather than as contention. That is exactly how
		// TestEveryMessageInABatchIsChargedExactlyOnce failed.
		if sendPG, sendPoolsErr = openSizedPool(ctx, pgURL, 12); sendPoolsErr != nil {
			return
		}
		if sendAdmin, sendPoolsErr = openSizedPool(ctx, adminURL, 12); sendPoolsErr != nil {
			return
		}
		if sendCH, sendPoolsErr = store.OpenClickHouse(ctx, chURL); sendPoolsErr != nil {
			return
		}
		sendPoolsOpen = true
	})
	return sendPoolsErr
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pgURL, adminURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_ADMIN_URL")
	chURL := os.Getenv("TEST_CLICKHOUSE_URL")
	if pgURL == "" || adminURL == "" || chURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_ADMIN_URL / TEST_CLICKHOUSE_URL not set")
	}
	ctx := context.Background()

	// Shared for the package and never closed here: they outlive every test.
	if err := openSendPools(pgURL, adminURL, chURL); err != nil {
		t.Fatalf("open datastores: %v", err)
	}
	pool, admin, ch := sendPG, sendAdmin, sendCH

	tenantID, senderID := uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx,
		`INSERT INTO tenants (id, name, country) VALUES ($1, 'Send Co', 'IN')`, tenantID); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	// The sender is approved: the gate's job is tested separately, and these
	// tests are about what happens once it passes.
	if _, err := admin.Exec(ctx,
		`INSERT INTO sender_ids (id, tenant_id, header, channel, country, status)
		 VALUES ($1, $2, 'SENDCO', 'SMS', 'IN', 'approved')`, senderID, tenantID); err != nil {
		t.Fatalf("seed sender: %v", err)
	}
	// And so is the tenant's India entity, which the gate checks before the
	// sender: every entity-tier object the regime declares, approved.
	india, _ := compliance.For("IN")
	for _, object := range india.RegistrationObjects() {
		if object.Tier != compliance.TierEntity {
			continue
		}
		if _, err := admin.Exec(ctx,
			`INSERT INTO registrations (tenant_id, country, object_key, status)
			 VALUES ($1, 'IN', $2, 'approved')`, tenantID, object.Key); err != nil {
			t.Fatalf("seed registration %s: %v", object.Key, err)
		}
	}
	t.Cleanup(func() {
		// The wallet ledger is append-only and its trigger fires on the CASCADE
		// from tenants, so a tenant that funded a wallet — which this fixture
		// always does — could not be deleted at all, and the error was
		// discarded. Disabled for this statement only, exactly as the demo
		// reseed does.
		// Disabled, deleted and re-enabled inside ONE transaction.
		//
		// ALTER TABLE ... DISABLE TRIGGER is DDL and takes an ACCESS EXCLUSIVE
		// lock, so doing it in a transaction means every other session blocks
		// until the commit rather than observing the trigger switched off.
		// Doing it in three separate statements switched it off for the whole
		// database for a few milliseconds, and `go test ./...` runs packages in
		// parallel — which is how the store package's append-only test failed
		// while this fixture was cleaning up a tenant in another package.
		if err := deleteTenantWithLedger(context.Background(), admin, tenantID); err != nil {
			t.Logf("tenant %s was not cleaned up: %v", tenantID, err)
		}
		// ClickHouse rows must go too. The reconciler sweeps every tenant, so a
		// test tenant left behind in ClickHouse but deleted from Postgres is an
		// orphan that fails to settle forever and pollutes every later run.
		// mutations_sync so the delete has actually happened when this returns.
		// ClickHouse mutations are asynchronous by default, so the rows outlived
		// the test that made them and piled up across a day of runs — 363 across
		// 59 tenants — until they aged past a validity window and broke a sweep
		// test that had nothing to do with them.
		_ = ch.Exec(context.Background(),
			"ALTER TABLE messages DELETE WHERE tenant_id = ? SETTINGS mutations_sync = 1",
			tenantID)
	})

	identity := store.Identity{TenantID: tenantID}
	// Fund the wallet so the gate's balance check passes.
	if _, err := store.AppendLedgerEntry(ctx, pool, identity, store.LedgerEntry{
		Currency: "INR", Type: "topup", AmountMinor: 1_000_000,
	}); err != nil {
		t.Fatalf("fund wallet: %v", err)
	}

	templateID := uuid.New()
	if _, err := admin.Exec(ctx, `
		INSERT INTO templates (id, tenant_id, sender_id, name, channel, country, body, status)
		VALUES ($1, $2, $3, 'Send fixture', 'SMS', 'IN', '{{message}}', 'approved')`,
		templateID, tenantID, senderID); err != nil {
		t.Fatalf("seed template: %v", err)
	}

	sandbox := connector.NewSandbox(0)
	return &fixture{
		t: t, sandbox: sandbox, identity: identity, senderID: senderID,
		templateID: templateID,
		service:    &sending.Service{DB: pool, ClickHouse: ch, Connector: sandbox},
	}
}

func (f *fixture) balance() int64 {
	f.t.Helper()
	balances, err := store.ListWalletBalances(context.Background(), f.service.DB, f.identity)
	if err != nil {
		f.t.Fatalf("balance: %v", err)
	}
	for _, entry := range balances {
		if entry.Currency == "INR" {
			return entry.BalanceMinor
		}
	}
	return 0
}

// registerTemplate adds an approved template to the fixture's sender and
// returns its id.
func (f *fixture) registerTemplate(body string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	if _, err := sendAdmin.Exec(context.Background(), `
		INSERT INTO templates (id, tenant_id, sender_id, name, channel, country, body, status)
		VALUES ($1, $2, $3, $4, 'SMS', 'IN', $5, 'approved')`,
		id, f.identity.TenantID, f.senderID, "Registered "+id.String()[:8], body); err != nil {
		f.t.Fatalf("seed template: %v", err)
	}
	return id
}

func (f *fixture) send(msisdn, body string) (sending.SendResult, error) {
	f.t.Helper()
	return f.service.Send(context.Background(), f.identity, sending.SendRequest{
		SenderID: f.senderID, TemplateID: &f.templateID, Msisdn: msisdn, Body: body,
	})
}

// The whole pipeline: gate, hold, submit, delivery report, settlement.
func TestDeliveredMessageIsChargedOnce(t *testing.T) {
	f := newFixture(t)
	before := f.balance()

	result, err := f.send("9876543210", "Your order has shipped.")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	// Carrier-accepted is reported as sent, never delivered.
	if result.Status != "sent" {
		t.Fatalf("status = %q immediately after submit, want sent", result.Status)
	}
	if result.CostMinor != 12 {
		t.Fatalf("cost = %d, want 12 (1 segment at the IN SMS rate)", result.CostMinor)
	}

	// The hold has already left the wallet.
	if held := f.balance(); held != before-12 {
		t.Fatalf("balance = %d after the hold, want %d", held, before-12)
	}

	for _, report := range f.sandbox.DrainReports() {
		if err := f.service.ApplyDeliveryReport(context.Background(), f.identity, report); err != nil {
			t.Fatalf("apply report: %v", err)
		}
	}

	// Delivery converts the hold to a real charge — the money stays spent.
	if after := f.balance(); after != before-12 {
		t.Fatalf("balance = %d after delivery, want %d", after, before-12)
	}
}

// The product's headline promise. An undelivered message must cost nothing,
// and the refund must be automatic rather than a support ticket.
func TestUndeliveredMessageIsNotCharged(t *testing.T) {
	f := newFixture(t)
	before := f.balance()

	// The sandbox fails any number ending 001 with ABSENT_SUBSCRIBER.
	if _, err := f.send("9876543001", "Hello"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if held := f.balance(); held != before-12 {
		t.Fatalf("balance = %d after the hold, want %d", held, before-12)
	}

	for _, report := range f.sandbox.DrainReports() {
		if err := f.service.ApplyDeliveryReport(context.Background(), f.identity, report); err != nil {
			t.Fatalf("apply report: %v", err)
		}
	}

	if after := f.balance(); after != before {
		t.Fatalf("balance = %d after an undelivered message, want the original %d — "+
			"we must never charge for a message that did not arrive", after, before)
	}
}

// A carrier refusing at submit releases the hold immediately: nothing was
// delivered, so nothing is owed, and the customer should not wait for a
// receipt that will never come.
func TestCarrierRejectionReleasesTheHoldImmediately(t *testing.T) {
	f := newFixture(t)
	before := f.balance()

	// The sandbox rejects any number ending 000 at submit time.
	result, err := f.send("9876543000", "Hello")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	// A carrier refusing at submit is a FAILURE, not a refusal. We accepted the
	// message and dispatched it; the operator is who said no. `rejected` now
	// means only that we would not take it in the first place — the two lead to
	// different fixes and the log used to describe them the same way.
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed — a carrier rejection is not our refusal", result.Status)
	}
	if after := f.balance(); after != before {
		t.Fatalf("balance = %d after a carrier rejection, want %d", after, before)
	}
}

// Carriers retry receipts. Applying the same one twice must not refund twice —
// which would let a customer manufacture credit by replaying a webhook.
func TestReplayedDeliveryReportIsIgnored(t *testing.T) {
	f := newFixture(t)
	before := f.balance()

	if _, err := f.send("9876543001", "Hello"); err != nil {
		t.Fatalf("send: %v", err)
	}
	reports := f.sandbox.DrainReports()
	for range 3 {
		for _, report := range reports {
			if err := f.service.ApplyDeliveryReport(context.Background(), f.identity, report); err != nil {
				t.Fatalf("apply report: %v", err)
			}
		}
		time.Sleep(20 * time.Millisecond)
	}

	if after := f.balance(); after != before {
		t.Fatalf("balance = %d after replaying a failure receipt three times, want %d — "+
			"a replayed receipt refunded more than once", after, before)
	}
}

// The gate must refuse before any money moves.
func TestGateRefusalCostsNothing(t *testing.T) {
	f := newFixture(t)
	before := f.balance()

	suppressed := "+919876543210"
	if _, err := store.AddSuppression(context.Background(), f.service.DB, f.identity,
		store.Suppression{Identity: suppressed, Msisdn: &suppressed, Reason: "manual"}); err != nil {
		t.Fatalf("suppress: %v", err)
	}

	result, err := f.send("9876543210", "Hello")
	if !errors.Is(err, messaging.ErrSuppressed) {
		t.Fatalf("err = %v, want ErrSuppressed", err)
	}
	if result.FailureCode != "recipient_suppressed" {
		t.Fatalf("failureCode = %q, want recipient_suppressed", result.FailureCode)
	}
	if after := f.balance(); after != before {
		t.Fatalf("balance = %d after a gate refusal, want %d — nothing should have moved",
			after, before)
	}
}

// A report for a message we never sent must be dropped, not trusted. Otherwise
// anyone who can reach the ingest endpoint can move our state.
func TestReportForAnUnknownMessageIsDropped(t *testing.T) {
	f := newFixture(t)
	before := f.balance()

	err := f.service.ApplyDeliveryReport(context.Background(), f.identity,
		connector.DeliveryReport{MessageID: uuid.New().String(), Delivered: false})
	if err != nil {
		t.Fatalf("apply unknown report: %v", err)
	}
	if after := f.balance(); after != before {
		t.Fatalf("balance moved on a report for an unknown message")
	}
}

// Longer bodies cost more, using the same segment arithmetic the estimate
// endpoint quotes — so the quote and the charge cannot disagree.
func TestMultiSegmentMessageCostsProportionally(t *testing.T) {
	f := newFixture(t)
	body := ""
	for range 161 {
		body += "a"
	}
	f.templateID = f.registerTemplate(body)
	result, err := f.send("9876543210", body)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if result.Segments != 2 {
		t.Fatalf("segments = %d, want 2", result.Segments)
	}
	if result.CostMinor != 24 {
		t.Fatalf("cost = %d, want 24 (2 segments at 12)", result.CostMinor)
	}
}

// deleteTenantWithLedger removes a fixture tenant and the append-only wallet
// ledger that cascades from it, in one transaction so the DDL lock serialises
// the trigger switch against every other session. See the api harness for the
// full reasoning; the two packages run in parallel and this is what stops one
// from breaking the other's assertions.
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

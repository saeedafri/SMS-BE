package store

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInsufficientFunds is returned when a charge would overdraw a wallet.
var ErrInsufficientFunds = errors.New("store: insufficient funds")

type WalletBalance struct {
	Currency     string
	BalanceMinor int64
}

// LedgerEntry mirrors the contract: AmountMinor is always positive and the
// direction comes from Type.
type LedgerEntry struct {
	ID                uuid.UUID
	Currency          string
	Type              string
	AmountMinor       int64
	BalanceAfterMinor int64
	Description       string
	CampaignID        *uuid.UUID
	CampaignName      *string
	JourneyID         *uuid.UUID
	JourneyName       *string
	CreatedAt         time.Time
}

// creditTypes move money into a wallet. Everything else moves it out. Keeping
// this in one place means a new entry type cannot accidentally get the wrong
// sign in one code path and the right one in another.
var creditTypes = map[string]bool{
	"topup": true, "auto_recharge": true, "refund": true,
}

func IsCredit(entryType string) bool { return creditTypes[entryType] }

func ListWalletBalances(ctx context.Context, pool *pgxpool.Pool, id Identity) ([]WalletBalance, error) {
	var out []WalletBalance
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT currency, balance_minor FROM wallet_balances ORDER BY currency`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var balance WalletBalance
			if err := rows.Scan(&balance.Currency, &balance.BalanceMinor); err != nil {
				return err
			}
			out = append(out, balance)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: list balances: %w", err)
	}
	return out, nil
}

// AppendLedgerEntry writes one entry and moves the balance in the SAME
// transaction, taking a row lock on the balance first.
//
// The lock is the whole point. Without SELECT ... FOR UPDATE, two concurrent
// charges both read the same starting balance and the second write overwrites
// the first — money silently invented, and no error anywhere to notice it by.
func AppendLedgerEntry(ctx context.Context, pool *pgxpool.Pool, id Identity,
	entry LedgerEntry) (LedgerEntry, error) {

	var created LedgerEntry
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		created, err = appendLedgerInTx(ctx, tx, id, entry)
		return err
	})
	if errors.Is(err, ErrInsufficientFunds) {
		return LedgerEntry{}, ErrInsufficientFunds
	}
	if err != nil {
		return LedgerEntry{}, fmt.Errorf("store: append ledger entry: %w", err)
	}
	return created, nil
}

// appendLedgerInTx is AppendLedgerEntry inside a transaction the caller
// holds, for a ledger movement that must land together with another write.
func appendLedgerInTx(ctx context.Context, tx pgx.Tx, id Identity, entry LedgerEntry) (LedgerEntry, error) {
	var created LedgerEntry
	err := func() error {
		// Create the wallet on first use, then lock it. ON CONFLICT DO NOTHING
		// keeps two simultaneous first top-ups from racing on the insert.
		if _, err := tx.Exec(ctx,
			`INSERT INTO wallet_balances (tenant_id, currency) VALUES ($1, $2)
			 ON CONFLICT (tenant_id, currency) DO NOTHING`,
			id.TenantID, entry.Currency); err != nil {
			return err
		}

		var balance int64
		if err := tx.QueryRow(ctx,
			`SELECT balance_minor FROM wallet_balances
			 WHERE tenant_id = $1 AND currency = $2 FOR UPDATE`,
			id.TenantID, entry.Currency).Scan(&balance); err != nil {
			return err
		}

		// An entry that names its own id is applied once: asked again — a send
		// journal replayed after a crash — it is the entry already there. Checked
		// under the wallet's lock, so two attempts at once cannot both miss it.
		if entry.ID != uuid.Nil {
			err := tx.QueryRow(ctx, `
				SELECT id, currency, entry_type, amount_minor, balance_after_minor,
				    description, campaign_id, campaign_name, journey_id, journey_name, created_at
				FROM wallet_ledger WHERE id = $1`, entry.ID).Scan(&created.ID, &created.Currency,
				&created.Type, &created.AmountMinor, &created.BalanceAfterMinor, &created.Description,
				&created.CampaignID, &created.CampaignName, &created.JourneyID, &created.JourneyName,
				&created.CreatedAt)
			if err == nil {
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}

		if IsCredit(entry.Type) {
			balance += entry.AmountMinor
		} else {
			if balance < entry.AmountMinor {
				return ErrInsufficientFunds
			}
			balance -= entry.AmountMinor
		}

		if _, err := tx.Exec(ctx,
			`UPDATE wallet_balances SET balance_minor = $1, updated_at = now()
			 WHERE tenant_id = $2 AND currency = $3`,
			balance, id.TenantID, entry.Currency); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO wallet_ledger (id, tenant_id, currency, entry_type, amount_minor,
			    balance_after_minor, description, campaign_id, campaign_name,
			    journey_id, journey_name)
			VALUES (COALESCE($11, gen_random_uuid()), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id, currency, entry_type, amount_minor, balance_after_minor,
			    description, campaign_id, campaign_name, journey_id, journey_name, created_at`,
			id.TenantID, entry.Currency, entry.Type, entry.AmountMinor, balance,
			entry.Description, entry.CampaignID, entry.CampaignName,
			entry.JourneyID, entry.JourneyName, nullableID(entry.ID),
		).Scan(&created.ID, &created.Currency, &created.Type, &created.AmountMinor,
			&created.BalanceAfterMinor, &created.Description, &created.CampaignID,
			&created.CampaignName, &created.JourneyID, &created.JourneyName,
			&created.CreatedAt); err != nil {
			return err
		}

		// A charge that drops the balance under the tenant's threshold triggers
		// their auto-recharge, in this same transaction.
		//
		// Auto-recharge was configurable and never fired. A customer could set
		// "top me up when I fall below ₹1,000", watch the balance go under it,
		// and have sending stop anyway — the setting existed, was saved, was
		// displayed back to them, and did nothing.
		//
		// It lives here rather than in the send path because EVERY charge must
		// arm it: campaigns, journeys, verify codes and inbox replies all debit
		// the same wallet, and putting the check in one caller would leave the
		// others able to run a tenant dry past their own threshold.
		if !IsCredit(entry.Type) {
			if err := applyAutoRecharge(ctx, tx, id.TenantID, entry.Currency, balance); err != nil {
				return err
			}
		}
		return nil
	}()
	return created, err
}

// LedgerPage returns one page of entries, newest first, using keyset
// pagination over (created_at, id). OFFSET would degrade as the ledger grows,
// and the contract already models cursors as opaque strings.
//
// The total is the count matching the FILTER, not the page — it is what lets a
// footer say "showing 50 of N", and for a ledger N is the number a customer
// actually wants: how many transactions they have, not how many fit on screen.
func LedgerPage(ctx context.Context, pool *pgxpool.Pool, id Identity,
	currency string, page, limit int) ([]LedgerEntry, int, error) {

	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := pageOffset(page, limit)

	var entries []LedgerEntry
	var total int
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		// Counted inside the same transaction as the page, so the total and the
		// rows describe one consistent state of the ledger rather than two
		// moments either side of a concurrent charge.
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM wallet_ledger
			WHERE ($1 = '' OR currency = $1)`, currency).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT id, currency, entry_type, amount_minor, balance_after_minor,
			       description, campaign_id, campaign_name, journey_id, journey_name, created_at
			FROM wallet_ledger
			WHERE ($1 = '' OR currency = $1)
			ORDER BY created_at DESC, id DESC
			LIMIT $2 OFFSET $3`, currency, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var entry LedgerEntry
			if err := rows.Scan(&entry.ID, &entry.Currency, &entry.Type, &entry.AmountMinor,
				&entry.BalanceAfterMinor, &entry.Description, &entry.CampaignID,
				&entry.CampaignName, &entry.JourneyID, &entry.JourneyName,
				&entry.CreatedAt); err != nil {
				return err
			}
			entries = append(entries, entry)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("store: ledger page: %w", err)
	}
	return entries, total, nil
}

// encodeDispatchCursor / decodeDispatchCursor are what is left of the keyset
// cursor after the lists moved to page numbers.
//
// They are NOT an API concern any more — no endpoint accepts or returns one.
// The campaign fan-out still uses them, and deliberately: it pages a contact
// list while sending, and OFFSET paging shifts rows when the list changes
// underneath it. On a UI list that means a repeated row; on a fan-out it means
// a contact skipped or messaged twice, which costs money and annoys a real
// person. The cursor is also persisted in campaigns.dispatch_cursor so a
// paused campaign resumes from the contact it actually reached.
func encodeDispatchCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(
		[]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeDispatchCursor(cursor string) (*time.Time, *uuid.UUID, error) {
	if cursor == "" {
		return nil, nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, nil, errors.New("store: malformed dispatch cursor")
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return nil, nil, errors.New("store: malformed dispatch cursor")
	}
	at, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, nil, errors.New("store: malformed dispatch cursor")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return nil, nil, errors.New("store: malformed dispatch cursor")
	}
	return &at, &id, nil
}

// pageOffset turns a 1-based page number into a SQL OFFSET.
//
// This replaced a keyset cursor. Keyset paging is the better algorithm — it is
// stable while rows are being written, and it does not get slower the deeper
// you go — but it can only answer "the page after this row", and the console
// needs to answer "page 7 of 12". A cursor cannot jump.
//
// The costs are real and accepted rather than unnoticed. Rows shift between
// pages when new data arrives, so a message sent while someone reads page 1
// pushes a row onto page 2 and they see it twice; and OFFSET n makes the
// database walk n rows before returning any. At current volumes neither is
// measurable. If a list ever grows to where it is, the fix is a filter, not a
// deeper page.
//
// The caller has already clamped limit, because the cap differs per list.
// pageWindow is the LIMIT and OFFSET for a 1-based page number, with the
// default and cap every paged list in this package shares. Page numbers below 1
// are refused at the API edge, so anything reaching here is already valid.
func pageWindow(page, limit int) (int, int) {
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	return limit, pageOffset(page, limit)
}

func pageOffset(page, limit int) int {
	if page < 2 {
		return 0
	}
	return (page - 1) * limit
}

// LedgerSum totals a wallet straight from the entries. It exists so the
// balance can be checked against its own history rather than trusted.
func LedgerSum(ctx context.Context, pool *pgxpool.Pool, id Identity, currency string) (int64, error) {
	var total int64
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT coalesce(sum(
			    CASE WHEN entry_type IN ('topup','auto_recharge','refund')
			         THEN amount_minor ELSE -amount_minor END), 0)
			FROM wallet_ledger WHERE currency = $1`, currency).Scan(&total)
	})
	if err != nil {
		return 0, fmt.Errorf("store: ledger sum: %w", err)
	}
	return total, nil
}

// PaymentMethod is a stored card. Only the brand and last four digits are
// kept — full card data never touches this system, which is the entire point
// of delegating capture to a gateway.
type PaymentMethod struct {
	ID        uuid.UUID
	Brand     string
	Last4     string
	IsDefault bool
}

func ListPaymentMethods(ctx context.Context, pool *pgxpool.Pool, id Identity) ([]PaymentMethod, error) {
	var out []PaymentMethod
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT id, brand, last4, is_default FROM payment_methods
			 ORDER BY is_default DESC, created_at`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var method PaymentMethod
			if err := rows.Scan(&method.ID, &method.Brand, &method.Last4,
				&method.IsDefault); err != nil {
				return err
			}
			out = append(out, method)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: list payment methods: %w", err)
	}
	return out, nil
}

// AddPaymentMethod makes the first card the default automatically — a tenant
// with cards but no default would break auto-recharge in a way nobody notices
// until a wallet runs dry.
func AddPaymentMethod(ctx context.Context, pool *pgxpool.Pool, id Identity,
	brand, last4 string) (PaymentMethod, error) {

	var created PaymentMethod
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var existing int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM payment_methods`).Scan(&existing); err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO payment_methods (tenant_id, brand, last4, is_default)
			 VALUES ($1, $2, $3, $4)
			 RETURNING id, brand, last4, is_default`,
			id.TenantID, brand, last4, existing == 0,
		).Scan(&created.ID, &created.Brand, &created.Last4, &created.IsDefault)
	})
	if err != nil {
		return PaymentMethod{}, fmt.Errorf("store: add payment method: %w", err)
	}
	return created, nil
}

// SetDefaultPaymentMethod clears the previous default first: a partial unique
// index enforces at most one, so setting a second without clearing would fail.
func SetDefaultPaymentMethod(ctx context.Context, pool *pgxpool.Pool, id Identity,
	methodID uuid.UUID) (PaymentMethod, error) {

	var updated PaymentMethod
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`UPDATE payment_methods SET is_default = false WHERE is_default`); err != nil {
			return err
		}
		err := tx.QueryRow(ctx,
			`UPDATE payment_methods SET is_default = true WHERE id = $1
			 RETURNING id, brand, last4, is_default`, methodID,
		).Scan(&updated.ID, &updated.Brand, &updated.Last4, &updated.IsDefault)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return PaymentMethod{}, ErrNotFound
	}
	if err != nil {
		return PaymentMethod{}, fmt.Errorf("store: set default payment method: %w", err)
	}
	return updated, nil
}

// RemovePaymentMethod deletes a card and promotes another to default if the
// one removed held that role, so "has cards but no default" never occurs.
func RemovePaymentMethod(ctx context.Context, pool *pgxpool.Pool, id Identity, methodID uuid.UUID) error {
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var wasDefault bool
		err := tx.QueryRow(ctx,
			`DELETE FROM payment_methods WHERE id = $1 RETURNING is_default`,
			methodID).Scan(&wasDefault)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !wasDefault {
			return nil
		}
		_, err = tx.Exec(ctx, `
			UPDATE payment_methods SET is_default = true
			WHERE id = (SELECT id FROM payment_methods ORDER BY created_at LIMIT 1)`)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: remove payment method: %w", err)
	}
	return nil
}

// GetPaymentMethod returns one saved card. Used by the top-up path so the
// ledger line can name the card that was actually charged — someone
// reconciling a bank statement needs to match a line here against a line there,
// and "Wallet top-up (razorpay)" names the gateway rather than the card.
func GetPaymentMethod(ctx context.Context, pool *pgxpool.Pool, id Identity,
	methodID uuid.UUID) (PaymentMethod, error) {

	var method PaymentMethod
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT id, brand, last4, is_default FROM payment_methods WHERE id = $1`,
			methodID).Scan(&method.ID, &method.Brand, &method.Last4, &method.IsDefault)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentMethod{}, ErrNotFound
	}
	if err != nil {
		return PaymentMethod{}, fmt.Errorf("store: get payment method: %w", err)
	}
	return method, nil
}

func PaymentMethodExists(ctx context.Context, pool *pgxpool.Pool, id Identity, methodID uuid.UUID) (bool, error) {
	var exists bool
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT exists(SELECT 1 FROM payment_methods WHERE id = $1)`, methodID).Scan(&exists)
	})
	if err != nil {
		return false, fmt.Errorf("store: payment method exists: %w", err)
	}
	return exists, nil
}

// AutoRecharge tops a wallet up automatically when it falls below a threshold.
type AutoRecharge struct {
	Currency          string
	Enabled           bool
	ThresholdMinor    int64
	TopUpMinor        int64
	PaymentMethodID   *uuid.UUID
	LastFailureAt     *time.Time
	LastFailureReason *string
}

func ListAutoRecharge(ctx context.Context, pool *pgxpool.Pool, id Identity) ([]AutoRecharge, error) {
	var out []AutoRecharge
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT currency, enabled, threshold_minor, topup_minor, payment_method_id,
			       last_failure_at, last_failure_reason
			FROM auto_recharge_configs ORDER BY currency`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var config AutoRecharge
			if err := rows.Scan(&config.Currency, &config.Enabled, &config.ThresholdMinor,
				&config.TopUpMinor, &config.PaymentMethodID,
				&config.LastFailureAt, &config.LastFailureReason); err != nil {
				return err
			}
			out = append(out, config)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: list auto-recharge: %w", err)
	}
	return out, nil
}

func UpsertAutoRecharge(ctx context.Context, pool *pgxpool.Pool, id Identity,
	config AutoRecharge) (AutoRecharge, error) {

	var saved AutoRecharge
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO auto_recharge_configs
			    (tenant_id, currency, enabled, threshold_minor, topup_minor, payment_method_id)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (tenant_id, currency) DO UPDATE SET
			    enabled = excluded.enabled,
			    threshold_minor = excluded.threshold_minor,
			    topup_minor = excluded.topup_minor,
			    payment_method_id = excluded.payment_method_id
			RETURNING currency, enabled, threshold_minor, topup_minor, payment_method_id,
			          last_failure_at, last_failure_reason`,
			id.TenantID, config.Currency, config.Enabled, config.ThresholdMinor,
			config.TopUpMinor, config.PaymentMethodID,
		).Scan(&saved.Currency, &saved.Enabled, &saved.ThresholdMinor, &saved.TopUpMinor,
			&saved.PaymentMethodID, &saved.LastFailureAt, &saved.LastFailureReason)
	})
	if err != nil {
		return AutoRecharge{}, fmt.Errorf("store: upsert auto-recharge: %w", err)
	}
	return saved, nil
}

// PricingRate is one rate-card line. Rates are platform-wide, not tenant-owned,
// so this needs no tenant scope. Per-tenant overrides arrive with the operator
// console in Stage 9.
type PricingRate struct {
	Country         string
	Channel         string
	Category        string
	PerSegmentMinor int64
	Currency        string
}

func ListPricingRates(ctx context.Context, pool *pgxpool.Pool) ([]PricingRate, error) {
	rows, err := pool.Query(ctx, `
		SELECT country, channel, coalesce(category, ''), per_segment_minor, currency
		FROM pricing_rates ORDER BY country, channel, category`)
	if err != nil {
		return nil, fmt.Errorf("store: list pricing: %w", err)
	}
	defer rows.Close()

	var out []PricingRate
	for rows.Next() {
		var rate PricingRate
		if err := rows.Scan(&rate.Country, &rate.Channel, &rate.Category,
			&rate.PerSegmentMinor, &rate.Currency); err != nil {
			return nil, fmt.Errorf("store: scan pricing: %w", err)
		}
		out = append(out, rate)
	}
	return out, rows.Err()
}

// FindPricingRate resolves the rate for a tenant on a country/channel: the
// tenant's negotiated override if one exists, otherwise the default rate card.
// Within each, a category-specific line is preferred over the catch-all.
func FindPricingRate(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID,
	country, channel, category string) (PricingRate, error) {

	// A NEGOTIATED RATE WINS. This function used to read pricing_rates and
	// nothing else, so rate_overrides was a table the operator console wrote to
	// and no pricing code ever read.
	//
	// The effect: an operator agreed a rate with a customer, entered it, saw it
	// listed against that customer — and every estimate and every charge still
	// used the default. Not a display bug. The customer was QUOTED and BILLED
	// the wrong price, silently, with the correct price on screen in the admin
	// console the whole time.
	//
	// It belongs here rather than in each caller because every path that prices
	// anything comes through this one function — the estimator, campaign
	// pricing, single sends and inbox replies. Fixing it per-caller would have
	// left whichever one was forgotten quietly billing the old rate.
	//
	// rate_overrides carries no row-level security, so this is safe on the
	// tenant pool; the tenant_id predicate is the scope.
	// An override applies ONLY to what it was agreed for: the exact category, or
	// every category on the channel when it was set without one. It is never a
	// fallback for a sibling category — a price somebody signed off for
	// WhatsApp UTILITY is not a price for WhatsApp MARKETING, and billing one at
	// the other charges a rate nobody agreed. Without this predicate the ORDER
	// BY below could reach rank 2, "any other category", which gets more likely
	// the sparser the override table is — and one or two rows per tenant is its
	// normal state.
	//
	// pricing_rates keeps its three-step fallback, for the reason below: those
	// are published defaults, not agreements, and the cheapest is an honest
	// lower bound.
	override, err := scanPricingRate(pool.QueryRow(ctx, `
		SELECT country, channel, coalesce(category, ''), per_segment_minor, currency
		FROM rate_overrides
		WHERE tenant_id = $1 AND country = $2 AND channel = $3
		  AND (coalesce(category, '') = $4 OR coalesce(category, '') = '')
		ORDER BY CASE
		             WHEN coalesce(category, '') = $4 THEN 0
		             WHEN coalesce(category, '') = ''  THEN 1
		             ELSE 2
		         END,
		         per_segment_minor
		LIMIT 1`, tenantID, country, channel, category))
	if err == nil {
		return override, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return PricingRate{}, fmt.Errorf("store: find rate override: %w", err)
	}

	// Preference order: the exact category, then the channel-level rate, then
	// the cheapest category on that channel.
	//
	// That last step is what this was missing. SMS and RCS carry a channel-level
	// row (category ''), but Email, Voice and WhatsApp price PER CATEGORY and
	// some corridors have no channel-level row at all. A caller that did not
	// know the category — the campaign estimator, which is handed a channel and
	// a country and nothing else — asked for '' and got no rows, which surfaced
	// as a 500 and made the whole campaign wizard unusable for Email and Voice.
	//
	// Falling back to the CHEAPEST category rather than an arbitrary one keeps
	// the estimate's meaning honest: an estimate given without a category is a
	// lower bound, and quoting the dearest rate would over-quote a customer who
	// then picks a cheaper category. The estimate is a range for exactly this
	// reason, and the returned rate carries the category it actually used.
	rate, err := scanPricingRate(pool.QueryRow(ctx, `
		SELECT country, channel, coalesce(category, ''), per_segment_minor, currency
		FROM pricing_rates
		WHERE country = $1 AND channel = $2
		ORDER BY CASE
		             WHEN coalesce(category, '') = $3 THEN 0
		             WHEN coalesce(category, '') = ''  THEN 1
		             ELSE 2
		         END,
		         per_segment_minor
		LIMIT 1`, country, channel, category))
	if errors.Is(err, pgx.ErrNoRows) {
		return PricingRate{}, ErrNotFound
	}
	if err != nil {
		return PricingRate{}, fmt.Errorf("store: find pricing rate: %w", err)
	}
	return rate, nil
}

// scanPricingRate reads the five columns both lookups above select, in the same
// order. Shared so the override query and the default query cannot drift apart
// in what they read — which would show up as a rate silently attached to the
// wrong currency.
func scanPricingRate(row pgx.Row) (PricingRate, error) {
	var rate PricingRate
	err := row.Scan(&rate.Country, &rate.Channel, &rate.Category,
		&rate.PerSegmentMinor, &rate.Currency)
	return rate, err
}

// Invoice is a billing period's statement.
type Invoice struct {
	ID             uuid.UUID
	Currency       string
	PeriodStart    time.Time
	PeriodEnd      time.Time
	Status         string
	SubtotalMinor  int64
	TaxRatePercent int
	TaxMinor       int64
	TotalMinor     int64
	LineItems      []InvoiceLineItem
}

type InvoiceLineItem struct {
	Description string
	// Channel and Country are nil for a line that is not a message channel.
	Channel     *string
	Country     *string
	Quantity    int64
	UnitMinor   int64
	AmountMinor int64
}

// TaxRatePercentFor returns the tax applied to an invoice in a currency.
// India charges 18% GST on INR; the contract states plainly that no other
// country's tax rules are modelled, so everything else is zero rather than
// guessed.
func TaxRatePercentFor(currency string) int {
	if currency == "INR" {
		return 18
	}
	return 0
}

const invoiceColumns = `id, currency, period_start, period_end, status,
	subtotal_minor, tax_rate_percent, tax_minor, total_minor, created_at`

func ListInvoices(ctx context.Context, pool *pgxpool.Pool, id Identity,
	page, limit int) ([]Invoice, int, error) {

	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := pageOffset(page, limit)

	var invoices []Invoice
	var total int
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM invoices`).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT `+invoiceColumns+` FROM invoices
			ORDER BY created_at DESC, id DESC
			LIMIT $1 OFFSET $2`, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var invoice Invoice
			var createdAt time.Time
			if err := rows.Scan(&invoice.ID, &invoice.Currency, &invoice.PeriodStart,
				&invoice.PeriodEnd, &invoice.Status, &invoice.SubtotalMinor,
				&invoice.TaxRatePercent, &invoice.TaxMinor, &invoice.TotalMinor,
				&createdAt); err != nil {
				return err
			}
			invoice.LineItems = []InvoiceLineItem{}
			invoices = append(invoices, invoice)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("store: list invoices: %w", err)
	}
	return invoices, total, nil
}

func GetInvoice(ctx context.Context, pool *pgxpool.Pool, id Identity, invoiceID uuid.UUID) (Invoice, error) {
	var invoice Invoice
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var createdAt time.Time
		if err := tx.QueryRow(ctx,
			`SELECT `+invoiceColumns+` FROM invoices WHERE id = $1`, invoiceID,
		).Scan(&invoice.ID, &invoice.Currency, &invoice.PeriodStart, &invoice.PeriodEnd,
			&invoice.Status, &invoice.SubtotalMinor, &invoice.TaxRatePercent,
			&invoice.TaxMinor, &invoice.TotalMinor, &createdAt); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT description, channel, country, quantity, unit_minor, amount_minor
			FROM invoice_line_items
			WHERE invoice_id = $1 ORDER BY id`, invoiceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		invoice.LineItems = []InvoiceLineItem{}
		for rows.Next() {
			var item InvoiceLineItem
			if err := rows.Scan(&item.Description, &item.Channel, &item.Country,
				&item.Quantity, &item.UnitMinor, &item.AmountMinor); err != nil {
				return err
			}
			invoice.LineItems = append(invoice.LineItems, item)
		}
		return rows.Err()
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, fmt.Errorf("store: get invoice: %w", err)
	}
	return invoice, nil
}

// applyAutoRecharge tops a wallet back up when a charge has taken it under the
// tenant's configured threshold.
//
// Called with the balance AFTER the charge, inside the charge's own
// transaction, so the credit and the debit either both land or neither does. A
// separate transaction could leave a charge recorded and its recharge lost.
//
// It appends the ledger row directly rather than calling AppendLedgerEntry,
// which would re-enter this function and, with a threshold above the top-up
// amount, recharge forever.
func applyAutoRecharge(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID,
	currency string, balance int64) error {

	var threshold, topup int64
	err := tx.QueryRow(ctx, `
		SELECT threshold_minor, topup_minor FROM auto_recharge_configs
		WHERE tenant_id = $1 AND currency = $2 AND enabled
		  -- A zero top-up is a configuration that would loop without ever
		  -- lifting the balance, so it is treated as "not configured".
		  AND topup_minor > 0`, tenantID, currency).Scan(&threshold, &topup)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if balance >= threshold {
		return nil
	}

	topped := balance + topup
	if _, err := tx.Exec(ctx,
		`UPDATE wallet_balances SET balance_minor = $1, updated_at = now()
		 WHERE tenant_id = $2 AND currency = $3`, topped, tenantID, currency); err != nil {
		return err
	}
	// The description states the threshold that fired it, because the first
	// question anyone asks of an unexpected charge on their card is "why did
	// this happen now".
	_, err = tx.Exec(ctx, `
		INSERT INTO wallet_ledger (tenant_id, currency, entry_type, amount_minor,
		    balance_after_minor, description)
		VALUES ($1, $2, 'auto_recharge', $3, $4, $5)`,
		tenantID, currency, topup, topped,
		fmt.Sprintf("Auto-recharge triggered (balance fell below %d minor units)", threshold))
	return err
}

// IssueInvoice records a tenant's invoice for one currency and period with its
// lines, unless one already exists for that period, in which case it reports
// false and writes nothing. That check is what makes the monthly run safe to
// repeat: a restart or a second tick never bills a month twice.
func IssueInvoice(ctx context.Context, pool *pgxpool.Pool, id Identity,
	invoice Invoice, lines []InvoiceLine) (bool, error) {

	issued := false
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		// Serialises two runs for the same tenant, so the existence check and
		// the insert cannot interleave.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('invoice:' || $1::text))`,
			id.TenantID); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoices
			WHERE currency = $1 AND period_start = $2)`,
			invoice.Currency, invoice.PeriodStart).Scan(&exists); err != nil || exists {
			return err
		}
		var invoiceID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO invoices (tenant_id, currency, period_start, period_end, status,
			    subtotal_minor, tax_rate_percent, tax_minor, total_minor)
			VALUES ($1,$2,$3,$4,'issued',$5,$6,$7,$8) RETURNING id`,
			id.TenantID, invoice.Currency, invoice.PeriodStart, invoice.PeriodEnd,
			invoice.SubtotalMinor, invoice.TaxRatePercent, invoice.TaxMinor,
			invoice.TotalMinor).Scan(&invoiceID); err != nil {
			return err
		}
		for _, line := range lines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO invoice_line_items (invoice_id, tenant_id, description,
				    channel, country, quantity, unit_minor, amount_minor)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				invoiceID, id.TenantID, line.Description, line.Channel, line.Country,
				line.Quantity, line.UnitMinor, line.AmountMinor); err != nil {
				return err
			}
		}
		issued = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("store: issue invoice: %w", err)
	}
	return issued, nil
}

// InvoiceLine is one row written to an invoice.
type InvoiceLine struct {
	Description string
	Channel     *string
	Country     *string
	Quantity    int64
	UnitMinor   int64
	AmountMinor int64
}

// TenantLedgerEntry is a ledger entry and the tenant whose wallet it moves.
type TenantLedgerEntry struct {
	TenantID uuid.UUID
	Entry    LedgerEntry
}

// AppendLedgerEntries writes entries for many tenants in ONE transaction: all
// of them or none. A batch of receipts releases holds on several wallets, and
// a retry after a partial write would release the ones that landed twice.
// Wallets are locked in tenant order, so two batches cannot deadlock.
func AppendLedgerEntries(ctx context.Context, pool *pgxpool.Pool, entries []TenantLedgerEntry) error {
	if len(entries) == 0 {
		return nil
	}
	sorted := append([]TenantLedgerEntry{}, entries...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].TenantID.String() < sorted[j].TenantID.String()
	})
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, e := range sorted {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, e.TenantID.String()); err != nil {
			return fmt.Errorf("store: set tenant scope: %w", err)
		}
		// A tenant deleted since it sent has no wallet to credit: its entry is
		// skipped rather than allowed to fail every other tenant's in the batch.
		// ClickHouse keeps a deleted tenant's messages for months, so this is a
		// standing case, not a race.
		if _, err := tx.Exec(ctx, `SAVEPOINT entry`); err != nil {
			return err
		}
		if _, err := appendLedgerInTx(ctx, tx, Identity{TenantID: e.TenantID}, e.Entry); err != nil {
			if !TenantGone(err) {
				return err
			}
			if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT entry`); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

// TenantGone reports a write refused because its tenant no longer exists.
func TenantGone(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// nullableID is id, or NULL for the zero id.
func nullableID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// LedgerEntryExists reports whether the tenant's ledger holds an entry with
// this id: how a replayed send journal tells whether a batch's hold was taken.
func LedgerEntryExists(ctx context.Context, pool *pgxpool.Pool, tenantID, id uuid.UUID) (bool, error) {
	var found bool
	err := WithTenant(ctx, pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM wallet_ledger WHERE id = $1)`, id).Scan(&found)
	})
	if err != nil {
		return false, fmt.Errorf("store: ledger entry exists: %w", err)
	}
	return found, nil
}

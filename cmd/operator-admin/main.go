// Command operator-admin creates, lists, disables and re-passwords the platform
// staff who sign in at /operator/login.
//
// A CLI run on the server, deliberately, rather than an HTTP endpoint.
//
// An operator is not scoped to a tenant — the whole point of the role is that it
// sees every customer. So "create an operator" is the single most valuable
// request an attacker could make, and an endpoint offering it would have to be
// defended forever. There is no such endpoint, and this exists so that there
// never needs to be one: creating staff requires a shell on the box, which is
// already the strongest boundary in the deployment.
//
// Before this, operator_users was written in exactly ONE place in the entire
// backend — the demo fixture in internal/demoseed. That meant production had a
// single shared account whose password was a constant in the repository, with
// no way to add a colleague, rotate the password, or revoke anyone.
//
//	operator-admin list
//	operator-admin create ops@company.com "Ops Team" [--role admin]
//	operator-admin set-password ops@company.com
//	operator-admin disable ops@company.com
//	operator-admin mfa-reset ops@company.com
//	operator-admin credit-wallet owner@customer.com INR 500000.00 UTR123456789
//	operator-admin rcs-launch <agent-uuid> GOOGLE relay-test_abc_agent@rbm.goog
//	operator-admin rcs-connection add jio "Jio JBM"
//
// The password is never taken as an argument. It is read from the terminal
// without echo, because an argument is visible in `ps`, in shell history, and
// in the audit log of whatever ran it.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"github.com/saeedafri/sms-be/internal/api"
	"github.com/saeedafri/sms-be/internal/domain/auth"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/platform/config"
	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"github.com/saeedafri/sms-be/internal/store"
	"time"
)

const minOperatorPassword = 12

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() error {
	fmt.Fprint(os.Stderr, `operator-admin — manage platform staff accounts

  operator-admin list
  operator-admin create <email> <name> [--role admin|operator]
  operator-admin set-password <email>
  operator-admin disable <email>
  operator-admin enable <email>
  operator-admin mfa-reset <email>      remove a lost second factor; they enrol again
  operator-admin credit-wallet <account-owner-email> <currency> <amount> <bank-reference>
  operator-admin send-cap <tenant-uuid> <messages-per-day|none>
  operator-admin send-cap <tenant-uuid>          show the ceiling and today's usage
  operator-admin send-share <tenant-uuid> <percent|none>   share of each send this tenant may have
  operator-admin always-send <tenant-uuid> <msisdn> <on|off>   exempt one contact from the cap
  operator-admin withheld <campaign-uuid>       who this send did NOT reach
  operator-admin rcs-launch <agent-uuid> <AIRTEL|VI|JIO|GOOGLE|TRUSTSIGNAL> <carrier-agent-id>
  operator-admin rcs-connection ...  RCS operator accounts; run it for its own help
  operator-admin bans                 list addresses the abuse guard has banned
  operator-admin unban <ip>           lift a ban at once and forget its history

The password is prompted for, never passed as an argument.
`)
	return errors.New("no command given")
}

func run() error {
	if len(os.Args) < 2 {
		return usage()
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// The admin role, for the same reason seed-demo uses it: operator_users is
	// not tenant-scoped, so the application role has no path to it.
	url := os.Getenv("DATABASE_ADMIN_URL")
	if url == "" {
		url = cfg.DatabaseURL
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	switch os.Args[1] {
	case "bans", "unban":
		rdb, err := store.OpenRedis(ctx, cfg.RedisURL)
		if err != nil {
			return err
		}
		defer rdb.Close()
		if os.Args[1] == "unban" {
			if len(os.Args) < 3 {
				return usage()
			}
			if err := api.Unban(ctx, rdb, os.Args[2]); err != nil {
				return err
			}
			fmt.Println("unbanned", os.Args[2])
			return nil
		}
		bans, err := api.Bans(ctx, rdb)
		if err != nil {
			return err
		}
		if len(bans) == 0 {
			fmt.Println("no addresses are banned")
		}
		for ip, left := range bans {
			fmt.Printf("%-40s %s left\n", ip, left.Round(time.Second))
		}
		return nil
	case "list":
		return list(ctx, pool)
	case "create":
		if len(os.Args) < 4 {
			return usage()
		}
		return create(ctx, pool, os.Args[2], os.Args[3], roleFlag(os.Args[4:]))
	case "set-password":
		if len(os.Args) < 3 {
			return usage()
		}
		return setPassword(ctx, pool, os.Args[2])
	case "disable":
		if len(os.Args) < 3 {
			return usage()
		}
		return setEnabled(ctx, pool, os.Args[2], false)
	case "enable":
		if len(os.Args) < 3 {
			return usage()
		}
		return setEnabled(ctx, pool, os.Args[2], true)
	case "mfa-reset":
		if len(os.Args) < 3 {
			return usage()
		}
		return mfaReset(ctx, pool, os.Args[2])
	case "rcs-launch":
		if len(os.Args) < 5 {
			return usage()
		}
		return launchRCSAgent(ctx, pool, os.Args[2], os.Args[3], os.Args[4])
	case "rcs-connection":
		box, err := secrets.NewBox(cfg.ConnectionEncryptionKey)
		if err != nil {
			return err
		}
		return runRCSConnection(ctx, pool, box, os.Args[2:])
	case "credit-wallet":
		if len(os.Args) < 6 {
			return usage()
		}
		return creditWallet(ctx, pool, os.Args[2], os.Args[3], os.Args[4], os.Args[5])
	case "send-cap":
		if len(os.Args) < 3 {
			return usage()
		}
		limit := ""
		if len(os.Args) > 3 {
			limit = os.Args[3]
		}
		return sendCap(ctx, pool, os.Args[2], limit)
	case "send-share":
		if len(os.Args) < 4 {
			return usage()
		}
		return sendShare(ctx, pool, os.Args[2], os.Args[3])
	case "always-send":
		if len(os.Args) < 5 {
			return usage()
		}
		return alwaysSend(ctx, pool, os.Args[2], os.Args[3], os.Args[4])
	case "withheld":
		if len(os.Args) < 3 {
			return usage()
		}
		return withheldFor(ctx, pool, os.Args[2])
	default:
		return usage()
	}
}

// creditWallet books a bank transfer into a customer's wallet.
//
// The only way money enters a wallet until a payment provider is configured.
// The bank reference is written into the ledger entry and a reference already
// booked is refused, so a transfer run twice by mistake cannot be credited
// twice. The operator confirms the tenant and amount on a terminal first.
func creditWallet(ctx context.Context, pool *pgxpool.Pool,
	email, currency, amount, reference string) error {

	currency = strings.ToUpper(strings.TrimSpace(currency))
	reference = strings.TrimSpace(reference)
	minor, err := parseAmount(amount)
	if err != nil {
		return err
	}
	if len(reference) < 6 {
		return errors.New("give your own reference for this credit, at least 6 characters")
	}

	var tenantID uuid.UUID
	var tenantName, country string
	if err := pool.QueryRow(ctx, `
		SELECT t.id, t.name, t.country FROM users u
		JOIN tenant_users tu ON tu.user_id = u.id AND tu.role = 'owner'
		JOIN tenants t ON t.id = tu.tenant_id
		WHERE u.email = $1`, strings.TrimSpace(email)).Scan(&tenantID, &tenantName, &country); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%s owns no account", email)
		}
		return err
	}

	// Credit on account is one act, and this is the second door into it. The
	// console and this command must raise the SAME invoice: a credit booked
	// here without one would load the wallet with nothing owed for it, which is
	// money given away that no screen and no export would ever show.
	rate, _ := billing.TaxRateFor(country)
	taxMinor := billing.TaxOn(minor, rate)
	dueAt := billing.MonthEnd(time.Now(), billing.BillingLocationFor(country))

	if !confirm(fmt.Sprintf("Credit %s %s to %q (%s), reference %s? They will owe %s %d.%02d "+
		"including %d%% tax, due %s.",
		currency, amount, tenantName, tenantID, reference,
		currency, (minor+taxMinor)/100, (minor+taxMinor)%100, rate,
		dueAt.Format("2 January 2006"))) {
		return errors.New("not confirmed; nothing credited")
	}
	// The same function the operator console's Credit button uses, so the two
	// ways in cannot disagree about what a credit is, what it costs, or book
	// one twice. The duplicate guard is the unique index on the invoice's
	// reference, not a read-then-write here: two operators crediting at the
	// same moment would both pass a check and both insert.
	entry, invoice, err := store.IssueCreditOnAccount(ctx, pool, store.Identity{TenantID: tenantID},
		store.IssueCredit{
			Currency: currency, AmountMinor: minor, TaxRatePercent: rate,
			TaxMinor: taxMinor, TotalMinor: minor + taxMinor, DueAt: dueAt,
			Reference: reference, IssuedBy: "operator-admin",
		})
	if errors.Is(err, store.ErrConflict) {
		return fmt.Errorf("reference %s is already credited to %s", reference, tenantName)
	}
	if err != nil {
		return err
	}
	fmt.Printf("invoice %s raised for %s %d.%02d, due %s\n", invoice.Number,
		currency, invoice.TotalMinor/100, invoice.TotalMinor%100,
		dueAt.Format("2006-01-02"))
	fmt.Printf("credited; %s balance is now %d minor units (entry %s)\n",
		currency, entry.BalanceAfterMinor, entry.ID)
	return nil
}

// launchRCSAgent records that a carrier admitted a customer's agent, with the
// id that carrier issued for it — what every RCS send on that carrier goes out
// under. Nothing else writes an approved launch: a carrier's approval arrives
// by email or in its portal, and for a Google RBM test agent the id is shown
// in Google's console.
func launchRCSAgent(ctx context.Context, pool *pgxpool.Pool,
	agent, carrier, carrierAgentID string) error {

	agentID, err := uuid.Parse(strings.TrimSpace(agent))
	if err != nil {
		return errors.New("agent must be the Relay agent's uuid")
	}
	carrier = strings.ToUpper(strings.TrimSpace(carrier))
	if !slices.Contains(rcsLaunchCarriers(), carrier) {
		return errors.New("carrier must be one of " + strings.Join(rcsLaunchCarriers(), ", "))
	}
	carrierAgentID = strings.TrimSpace(carrierAgentID)
	if carrierAgentID == "" {
		return errors.New("give the id the carrier issued for this agent")
	}

	var tenantID uuid.UUID
	var name, status, verification string
	if err := pool.QueryRow(ctx, `SELECT tenant_id, display_name, status, verification_status
		FROM rcs_agents WHERE id = $1`, agentID).Scan(&tenantID, &name, &status, &verification); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no agent %s", agentID)
		}
		return err
	}
	if verification != "approved" || status == "suspended" || status == "archived" {
		return fmt.Errorf("%q cannot launch: verification is %s and status is %s", name, verification, status)
	}
	if !confirm(fmt.Sprintf("Mark %q (%s) live on %s as %s?", name, agentID, carrier, carrierAgentID)) {
		return errors.New("not confirmed; nothing changed")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO rcs_agent_carrier_launches
		    (agent_id, tenant_id, carrier, status, carrier_agent_id, submitted_at, updated_at)
		VALUES ($1, $2, $3, 'approved', $4, now(), now())
		ON CONFLICT (agent_id, carrier) DO UPDATE
		    SET status = 'approved', carrier_agent_id = EXCLUDED.carrier_agent_id,
		        rejection_reason = NULL, updated_at = now()`,
		agentID, tenantID, carrier, carrierAgentID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE rcs_agents SET status = 'live', updated_at = now()
		WHERE id = $1`, agentID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("%q is live on %s as %s (sends pick it up within seconds)\n", name, carrier, carrierAgentID)
	// With several accounts on one operator, a send goes out on an account
	// that lists the agent (migration 00105); an Airtel agent works only
	// under the customer id it was linked to.
	fmt.Printf("if %s has several accounts, list %s on the one it was launched under: "+
		"operator-admin rcs-connection agents <connection-uuid> %s\n", carrier, carrierAgentID, carrierAgentID)
	return nil
}

// parseAmount reads "5000" or "5000.50" into minor units, refusing anything
// that would round.
func parseAmount(amount string) (int64, error) {
	whole, fraction, _ := strings.Cut(strings.TrimSpace(amount), ".")
	if len(fraction) > 2 {
		return 0, errors.New("amount has more than two decimal places")
	}
	fraction += strings.Repeat("0", 2-len(fraction))
	var minor int64
	for _, r := range whole + fraction {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("amount %q is not a number", amount)
		}
		minor = minor*10 + int64(r-'0')
		if minor > 1_000_000_000_00 {
			return 0, errors.New("amount is implausibly large")
		}
	}
	if minor <= 0 {
		return 0, errors.New("amount must be positive")
	}
	return minor, nil
}

func confirm(question string) bool {
	if !term.IsTerminal(int(syscall.Stdin)) {
		return false
	}
	fmt.Fprint(os.Stderr, question+" Type yes: ")
	var answer string
	_, _ = fmt.Scanln(&answer)
	return answer == "yes"
}

func roleFlag(args []string) string {
	for i, a := range args {
		if a == "--role" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return "admin"
}

func list(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx,
		`SELECT email, name, role, created_at FROM operator_users ORDER BY created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	fmt.Printf("%-34s %-22s %-10s %s\n", "EMAIL", "NAME", "ROLE", "CREATED")
	for rows.Next() {
		var email, name, role string
		var created any
		if err := rows.Scan(&email, &name, &role, &created); err != nil {
			return err
		}
		fmt.Printf("%-34s %-22s %-10s %v\n", email, name, role, created)
	}
	return rows.Err()
}

func create(ctx context.Context, pool *pgxpool.Pool, email, name, role string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") {
		return errors.New("that does not look like an email address")
	}
	// The values the operator_users CHECK constraint actually allows. Read from
	// the migration rather than assumed — the first draft of this file guessed
	// "readonly", which the constraint would have rejected at runtime.
	if role != "admin" && role != "operator" {
		return errors.New("role must be admin or operator")
	}

	// Refuse rather than silently reset. "create" quietly changing an existing
	// colleague's password is how someone loses access without being told.
	var exists bool
	if err := pool.QueryRow(ctx,
		`SELECT true FROM operator_users WHERE email = $1`, email).Scan(&exists); err == nil {
		return fmt.Errorf("%s already exists — use set-password to change it", email)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	password, err := readPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO operator_users (id, email, name, password_hash, role)
		VALUES ($1, $2, $3, $4, $5)`,
		uuid.New(), email, name, hash, role); err != nil {
		return err
	}
	fmt.Printf("created operator %s (%s)\n", email, role)
	return nil
}

func setPassword(ctx context.Context, pool *pgxpool.Pool, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	password, err := readPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx,
		`UPDATE operator_users SET password_hash = $2 WHERE email = $1`, email, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("no operator with email %s", email)
	}
	// Every existing session is revoked. Someone changing a password because
	// they think it leaked expects whoever had it to be signed out.
	if _, err := pool.Exec(ctx, `
		DELETE FROM operator_sessions
		 WHERE operator_id = (SELECT id FROM operator_users WHERE email = $1)`, email); err != nil {
		return err
	}
	fmt.Printf("password changed for %s; existing sessions revoked\n", email)
	return nil
}

func setEnabled(ctx context.Context, pool *pgxpool.Pool, email string, enabled bool) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if enabled {
		return errors.New("re-enable by running set-password, which sets a new credential")
	}
	// Disabling scrambles the hash rather than deleting the row: the audit log
	// references the operator, and a deleted row would orphan the record of what
	// they did. A hash of random bytes matches no password.
	random := uuid.New().String() + uuid.New().String()
	hash, err := auth.HashPassword(random)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx,
		`UPDATE operator_users SET password_hash = $2 WHERE email = $1`, email, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("no operator with email %s", email)
	}
	if _, err := pool.Exec(ctx, `
		DELETE FROM operator_sessions
		 WHERE operator_id = (SELECT id FROM operator_users WHERE email = $1)`, email); err != nil {
		return err
	}
	fmt.Printf("disabled %s; sessions revoked, audit history kept\n", email)
	return nil
}

// readPassword prompts twice without echoing.
func readPassword() (string, error) {
	fd := int(syscall.Stdin)
	if !term.IsTerminal(fd) {
		return "", errors.New("refusing to read a password from a pipe — run this on a terminal")
	}
	fmt.Fprint(os.Stderr, "password: ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "again: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(first) != string(second) {
		return "", errors.New("those did not match")
	}
	if len(first) < minOperatorPassword {
		return "", fmt.Errorf("an operator password must be at least %d characters — this account sees every tenant",
			minOperatorPassword)
	}
	return string(first), nil
}

// sendCap sets, lifts or reports a tenant's daily send ceiling.
//
// Operator-only and deliberately not on the customer's API at all: the ceiling
// is a commercial decision of ours, and nothing on a tenant's own routes reads
// it or hints that it exists. With no limit argument it reports rather than
// changes, because the usual reason to run this is to find out what somebody
// already set.
func sendCap(ctx context.Context, pool *pgxpool.Pool, tenant, limit string) error {
	tenantID, err := uuid.Parse(strings.TrimSpace(tenant))
	if err != nil {
		return fmt.Errorf("%q is not a tenant uuid", tenant)
	}

	var name, country string
	if err := pool.QueryRow(ctx,
		`SELECT name, coalesce(country, '') FROM tenants WHERE id = $1`,
		tenantID).Scan(&name, &country); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no tenant %s", tenantID)
		}
		return err
	}

	if limit != "" {
		// nil lifts it. Lifting a ceiling is the same act as never having had
		// one, so the column goes back to NULL rather than to a very large
		// number, which would leave a ceiling nobody meant to keep.
		var perDay *int
		if !strings.EqualFold(limit, "none") {
			value, err := strconv.Atoi(limit)
			if err != nil || value < 0 {
				return errors.New("give a whole number of messages per day, or 'none' to lift the ceiling")
			}
			perDay = &value
		}
		what := "lift the daily send ceiling on"
		if perDay != nil {
			what = fmt.Sprintf("cap %d messages/day on", *perDay)
		}
		if !confirm(fmt.Sprintf("%s %q (%s)?", what, name, tenantID)) {
			return errors.New("cancelled")
		}
		if err := store.SetSendCap(ctx, pool, tenantID, perDay); err != nil {
			return err
		}
	}

	var cap *int
	if err := pool.QueryRow(ctx,
		`SELECT send_cap_per_day FROM tenants WHERE id = $1`, tenantID).Scan(&cap); err != nil {
		return err
	}
	day := store.SendDay(country, time.Now())
	accepted, withheld, err := store.ReadSendUsage(ctx, pool, tenantID, day)
	if err != nil {
		return err
	}
	ceiling := "none"
	if cap != nil {
		ceiling = strconv.Itoa(*cap)
	}
	fmt.Printf("%s (%s)\n  ceiling  %s/day\n  %s  %d sent, %d withheld\n",
		name, tenantID, ceiling, day.Format("2006-01-02"), accepted, withheld)
	return nil
}

// sendShare sets or lifts the share of each send a tenant may have.
//
// A share rather than a daily number, because "send 70% of this campaign"
// scales with the list: one setting covers a send of a hundred and a send of a
// lakh, and nobody has to re-derive a ceiling when a customer's list grows.
func sendShare(ctx context.Context, pool *pgxpool.Pool, tenant, share string) error {
	tenantID, err := uuid.Parse(strings.TrimSpace(tenant))
	if err != nil {
		return fmt.Errorf("%q is not a tenant uuid", tenant)
	}
	var name string
	if err := pool.QueryRow(ctx,
		`SELECT name FROM tenants WHERE id = $1`, tenantID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no tenant %s", tenantID)
		}
		return err
	}

	// nil lifts it, the same way send-cap does: back to NULL rather than to
	// 100, so an operator can tell "never capped" from "capped at everything".
	var percent *int
	if !strings.EqualFold(share, "none") {
		value, err := strconv.Atoi(share)
		if err != nil || value < 0 || value > 100 {
			return errors.New("give a percentage from 0 to 100, or 'none' to lift the cap")
		}
		percent = &value
	}
	what := "lift the send share cap on"
	if percent != nil {
		what = fmt.Sprintf("cap %d%% of each send for", *percent)
	}
	if !confirm(fmt.Sprintf("%s %q (%s)?", what, name, tenantID)) {
		return errors.New("cancelled")
	}
	if err := store.SetSendCapPercent(ctx, pool, tenantID, percent); err != nil {
		return err
	}

	var exempt int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM contacts WHERE tenant_id = $1 AND always_send`,
		tenantID).Scan(&exempt); err != nil {
		return err
	}
	fmt.Printf("%s (%s)\n  share    %s\n  exempt   %d contacts no cap may withhold\n",
		name, tenantID, share, exempt)
	return nil
}

// alwaysSend exempts one contact from the tenant's cap, or removes the
// exemption. Keyed on the msisdn because that is what an operator has in front
// of them when a customer asks for a number to never be cut.
func alwaysSend(ctx context.Context, pool *pgxpool.Pool, tenant, msisdn, state string) error {
	tenantID, err := uuid.Parse(strings.TrimSpace(tenant))
	if err != nil {
		return fmt.Errorf("%q is not a tenant uuid", tenant)
	}
	var on bool
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "on", "true", "yes":
		on = true
	case "off", "false", "no":
		on = false
	default:
		return errors.New("say 'on' to exempt the contact or 'off' to remove the exemption")
	}

	tag, err := pool.Exec(ctx,
		`UPDATE contacts SET always_send = $3 WHERE tenant_id = $1 AND msisdn = $2`,
		tenantID, strings.TrimSpace(msisdn), on)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("tenant %s has no contact %s", tenantID, msisdn)
	}
	fmt.Printf("%s is %s\n", msisdn,
		map[bool]string{true: "exempt from the cap", false: "subject to the cap"}[on])
	return nil
}

// withheldFor lists the contacts a capped send did not reach.
//
// The question a count cannot answer. A withheld contact has no message row by
// design, so this table is the only place "did this particular number get it"
// can be answered from — and it is the answer an operator needs in front of
// them when a customer asks about one specific person.
func withheldFor(ctx context.Context, pool *pgxpool.Pool, campaign string) error {
	campaignID, err := uuid.Parse(strings.TrimSpace(campaign))
	if err != nil {
		return fmt.Errorf("%q is not a campaign uuid", campaign)
	}
	var name string
	if err := pool.QueryRow(ctx,
		`SELECT name FROM campaigns WHERE id = $1`, campaignID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no campaign %s", campaignID)
		}
		return err
	}

	rows, total, err := store.ListWithheldForCampaign(ctx, pool, campaignID, 1, 500)
	if err != nil {
		return err
	}
	fmt.Printf("%s (%s)\n  %d contacts withheld\n", name, campaignID, total)
	for _, one := range rows {
		fmt.Printf("  %-18s  withheld %s\n", one.Msisdn,
			one.WithheldAt.Format("2006-01-02 15:04"))
	}
	if total > len(rows) {
		fmt.Printf("  ... and %d more\n", total-len(rows))
	}
	return nil
}
